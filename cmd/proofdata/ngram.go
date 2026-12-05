// Building the prediction model (common/proof/ngram/data/en.ngram.gz):
//
//	go run ./cmd/proofdata -ngram            # fetch the texts, write the model
//	go run ./cmd/proofdata -ngram -heldout F # also write the texts kept out of it to F
//
// The texts are news articles from Wikinews and books from Project
// Gutenberg (ngram-books.txt lists them; they are fetched from one of its
// mirrors, as it asks of programs), each download checked against a
// recorded SHA-256; their licences are in common/proof/ngram/data/
// README.md. Every twentieth article and book is kept out of the model, to
// measure it on (cmd/proofeval -predict).
//
// The model keeps the words that are in the spelling dictionary, the most
// frequent first up to a limit, and for each run of one to three of them
// the words that most often came next. What is kept is set by the
// constants below; they were chosen by building models of several sizes
// and measuring each.
//
// A word with a capital, and a run of words that ends in one, is kept
// only if both the news and the books have it. That leaves the names
// every kind of text shares (London, Monday, the United States) and
// drops those of one time or one story: the politicians of the news
// years and the characters of the novels, which a writer should not be
// offered.

package main

import (
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	_ "embed"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"log"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"officelite/common/proof/ngram"
	"officelite/common/proof/spell"
)

// ngramShape says what a model keeps.
type ngramShape struct {
	words    int                    // the most words
	minWord  uint32                 // a word seen less often is unknown
	minCount [ngram.MaxOrder]uint32 // a run of each order seen less often is dropped
	children [ngram.MaxOrder]int    // the most next words kept after a run of each order (index: the longer run's order - 1)
}

var defaultShape = ngramShape{
	words:    30000,
	minWord:  8,
	minCount: [ngram.MaxOrder]uint32{0, 4, 3, 3},
	children: [ngram.MaxOrder]int{0, 24, 6, 3},
}

var wikinews = source{"enwikinews-20261201-pages-articles.xml.bz2",
	"https://dumps.wikimedia.org/enwikinews/20261201/enwikinews-20261201-pages-articles.xml.bz2",
	"244b51017405cfab4433b8ddb68d7a20be837d219f2569a7b27224ab11a14a1b"}

// gutenbergMirror is where the books are fetched from: Project
// Gutenberg's own site is for human readers, and it asks programs to use
// a mirror.
const gutenbergMirror = "https://gutenberg.pglaf.org/"

// minBoth is how often each of the two kinds of text must have a word
// with a capital for it to be kept.
const minBoth = 3

// books lists the Project Gutenberg books: an id, the name of its
// plain-text file on the mirrors, the file's SHA-256, and after a # its
// title.
//
//go:embed ngram-books.txt
var books string

// heldOutEvery: one text in so many is kept out of the model.
const heldOutEvery = 20

// The token stream: an index into the words seen, or one of these.
const (
	tokStart = ^uint32(0) - iota
	tokNumber
	tokBreak
	tokOther
)

// corpus gathers the texts as tokens.
type corpus struct {
	index  map[string]uint32
	words  []string
	tokens []uint32
	books  int // where the books' tokens start: before them are the news
	texts  int
	held   *bytes.Buffer // the texts kept out, if wanted
}

// add takes one text, its paragraphs separated by newlines.
func (c *corpus) add(text string) {
	c.texts++
	if c.texts%heldOutEvery == 0 {
		if c.held != nil {
			c.held.WriteString(text)
			c.held.WriteString("\n\n")
		}
		return
	}
	for _, para := range strings.Split(text, "\n") {
		toks, _ := ngram.Tokens(para)
		if len(toks) < 4 {
			continue
		}
		c.tokens = append(c.tokens, tokStart)
		for _, t := range toks {
			switch t.Kind {
			case ngram.Stop:
				if c.tokens[len(c.tokens)-1] != tokStart {
					c.tokens = append(c.tokens, tokStart)
				}
			case ngram.Break:
				c.tokens = append(c.tokens, tokBreak)
			case ngram.Num:
				c.tokens = append(c.tokens, tokNumber)
			case ngram.Other:
				c.tokens = append(c.tokens, tokOther)
			case ngram.Word:
				i, ok := c.index[t.Text]
				if !ok {
					i = uint32(len(c.words))
					c.index[t.Text] = i
					c.words = append(c.words, t.Text)
				}
				c.tokens = append(c.tokens, i)
			}
		}
	}
}

// buildNgram writes the model to out.
func buildNgram(cache, out, heldOut string, shape ngramShape) {
	dict, err := spell.English()
	if err != nil {
		log.Fatal(err)
	}
	c := &corpus{index: map[string]uint32{}}
	if heldOut != "" {
		c.held = &bytes.Buffer{}
	}

	data, err := fetch(cache, wikinews)
	if err != nil {
		log.Fatal(err)
	}
	articles := 0
	if err := wikinewsArticles(bzip2.NewReader(bytes.NewReader(data)), func(text string) {
		articles++
		c.add(text)
	}); err != nil {
		log.Fatalf("%s: %v", wikinews.name, err)
	}
	log.Printf("%s: %d articles, %d tokens", wikinews.name, articles, len(c.tokens))

	c.books = len(c.tokens)
	nBooks := 0
	for _, line := range strings.Split(books, "\n") {
		line, _, _ = strings.Cut(line, "#")
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		// A book's place on a mirror: its id's digits but the last as
		// directories, then the id (1342 is 1/3/4/1342/).
		id := f[0]
		dir := "0/"
		if len(id) > 1 {
			dir = strings.Join(strings.Split(id[:len(id)-1], ""), "/") + "/"
		}
		src := source{"gutenberg-" + f[1], gutenbergMirror + dir + id + "/" + f[1], f[2]}
		_, cached := os.Stat(cache + "/" + src.name)
		data, err := fetch(cache, src)
		if err != nil {
			log.Fatal(err)
		}
		if cached != nil {
			time.Sleep(2 * time.Second) // a download: go easy on the mirror
		}
		text := string(data)
		if !utf8.ValidString(text) {
			// An older file, in Latin-1.
			r := make([]rune, len(data))
			for i, b := range data {
				r[i] = rune(b)
			}
			text = string(r)
		}
		c.add(gutenbergText(text))
		nBooks++
	}
	log.Printf("Project Gutenberg: %d books, %d tokens in all, %d different words", nBooks, len(c.tokens), len(c.words))
	if c.held != nil {
		if err := os.WriteFile(heldOut, c.held.Bytes(), 0o644); err != nil {
			log.Fatal(err)
		}
		log.Printf("%s: %d bytes of text kept out of the model", heldOut, c.held.Len())
	}

	// A word that starts a sentence is counted in small letters if that
	// is how it is more often written elsewhere (The, but not London).
	inside := make([]uint32, len(c.words))
	for i, t := range c.tokens {
		if t < tokOther && i > 0 && c.tokens[i-1] != tokStart {
			inside[t]++
		}
	}
	for i, t := range c.tokens {
		if t >= tokOther || i == 0 || c.tokens[i-1] != tokStart {
			continue
		}
		if l, changed := ngram.Lower(c.words[t]); changed {
			if li, ok := c.index[l]; ok && inside[li] > inside[t] {
				c.tokens[i] = li
			}
		}
	}

	// The words: in the dictionary, often enough, the most frequent;
	// one with a capital only if the news and the books both have it.
	count := make([]uint32, len(c.words))
	inNews := make([]uint32, len(c.words))
	for i, t := range c.tokens {
		if t < tokOther {
			count[t]++
			if i < c.books {
				inNews[t]++
			}
		}
	}
	capital := func(w string) bool {
		r, _ := utf8.DecodeRuneInString(w)
		return unicode.IsUpper(r)
	}
	// With a capital too: Street and Court are words of their own after
	// Wall and Supreme.
	inDict := func(w string) bool {
		if dict.Has(w) {
			return true
		}
		l, changed := ngram.Lower(w)
		return changed && dict.Has(l)
	}
	var vocab []uint32
	for i, w := range c.words {
		if count[i] < shape.minWord || !inDict(w) || unsuitable(w) {
			continue
		}
		if capital(w) && (inNews[i] < minBoth || count[i]-inNews[i] < minBoth) {
			continue
		}
		vocab = append(vocab, uint32(i))
	}
	sort.Slice(vocab, func(a, b int) bool {
		if count[vocab[a]] != count[vocab[b]] {
			return count[vocab[a]] > count[vocab[b]]
		}
		return c.words[vocab[a]] < c.words[vocab[b]]
	})
	if len(vocab) > shape.words {
		vocab = vocab[:shape.words]
	}
	const first = ngram.Comma + 1
	id := make([]uint16, len(c.words)) // 0: unknown
	words := make([]string, len(vocab))
	named := make([]bool, first+len(vocab)) // by id: the word has a capital
	for k, i := range vocab {
		id[i] = uint16(first + k)
		words[k] = c.words[i]
		named[first+k] = capital(c.words[i])
	}
	stream := make([]uint16, len(c.tokens))
	known := 0
	for i, t := range c.tokens {
		switch t {
		case tokStart:
			stream[i] = ngram.Start
		case tokNumber:
			stream[i] = ngram.Number
		case tokBreak:
			stream[i] = ngram.Comma
		case tokOther:
			stream[i] = ngram.Unknown
		default:
			stream[i] = id[t]
		}
		if stream[i] != ngram.Unknown {
			known++
		}
	}
	log.Printf("%d words kept; %.1f%% of the tokens are known", len(words), 100*float64(known)/float64(len(stream)))

	// Count the runs of each order by sorting them: a run is its ids
	// packed into one number, first id highest. No run holds an unknown
	// word, and none has a sentence's start but as its first token.
	var grams [ngram.MaxOrder][]ngram.Gram
	keep := map[uint64]bool{} // the runs kept at the order below
	for order := 1; order <= ngram.MaxOrder; order++ {
		keys := make([]uint64, 0, len(stream))
		nNews := 0 // how many of keys are the news's
	window:
		for i := 0; i+order <= len(stream); i++ {
			if i == c.books {
				nNews = len(keys)
			}
			var key uint64
			for k := 0; k < order; k++ {
				t := stream[i+k]
				if t == ngram.Unknown || t == ngram.Start && k > 0 {
					continue window
				}
				key = key<<16 | uint64(t)
			}
			keys = append(keys, key)
		}
		// Each kind's runs, sorted, to ask whether both have one.
		news, rest := slices.Clone(keys[:nNews]), slices.Clone(keys[nNews:])
		slices.Sort(news)
		slices.Sort(rest)
		both := func(key uint64) bool {
			_, a := slices.BinarySearch(news, key)
			_, b := slices.BinarySearch(rest, key)
			return a && b
		}
		slices.Sort(keys)
		type run struct {
			key   uint64
			count uint32
		}
		var runs []run
		for i := 0; i < len(keys); {
			j := i
			for j < len(keys) && keys[j] == keys[i] {
				j++
			}
			runs = append(runs, run{keys[i], uint32(j - i)})
			i = j
		}
		kept := map[uint64]bool{}
		add := func(r run) {
			var g ngram.Gram
			for k := 0; k < order; k++ {
				g.IDs[k] = uint16(r.key >> (16 * (order - 1 - k)))
			}
			g.Count = r.count
			grams[order-1] = append(grams[order-1], g)
			kept[r.key] = true
		}
		if order == 1 {
			// Every id has a single-word run, seen or not.
			byID := map[uint64]uint32{}
			for _, r := range runs {
				byID[r.key] = r.count
			}
			byID[ngram.Unknown] = uint32(len(stream) - known)
			for i := 0; i < first+len(words); i++ {
				add(run{uint64(i), byID[uint64(i)]})
			}
		} else {
			// Among the runs that extend one kept run, the most
			// frequent few.
			for i := 0; i < len(runs); {
				j := i
				for j < len(runs) && runs[j].key>>16 == runs[i].key>>16 {
					j++
				}
				if keep[runs[i].key>>16] {
					group := slices.Clone(runs[i:j])
					// A run that ends in a name: only if the news and
					// the books both have it.
					group = slices.DeleteFunc(group, func(r run) bool { return named[uint16(r.key)] && !both(r.key) })
					sort.SliceStable(group, func(a, b int) bool { return group[a].count > group[b].count })
					if len(group) > shape.children[order-1] {
						group = group[:shape.children[order-1]]
					}
					for len(group) > 0 && group[len(group)-1].count < shape.minCount[order-1] {
						group = group[:len(group)-1]
					}
					sort.Slice(group, func(a, b int) bool { return group[a].key < group[b].key })
					for _, r := range group {
						add(r)
					}
				}
				i = j
			}
		}
		keep = kept
		log.Printf("order %d: %d runs seen, %d kept", order, len(runs), len(grams[order-1]))
	}

	var raw bytes.Buffer
	if err := ngram.Write(&raw, words, grams); err != nil {
		log.Fatal(err)
	}
	var gz bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	zw.ModTime = time.Time{}
	zw.Write(raw.Bytes())
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(out, gz.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("%s: %d bytes, %d compressed", out, raw.Len(), gz.Len())
}

// unsuitable reports whether a prediction should never offer w: a writer
// may type it, but should not have it put in their mouth. Such words are
// unknown to the model, so no run of words holds one either.
func unsuitable(w string) bool {
	w = strings.ToLower(w)
	for _, s := range strings.Fields(unsuitableWords) {
		if w == s {
			return true
		}
	}
	for _, s := range strings.Fields(unsuitableStems) {
		if strings.HasPrefix(w, s) {
			return true
		}
	}
	return false
}

// gutenbergText returns a Project Gutenberg file's book: what is between
// the lines that mark its start and end, each paragraph on one line.
func gutenbergText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if i := strings.Index(s, "*** START OF"); i >= 0 {
		s = s[i:]
		if j := strings.Index(s, "\n"); j >= 0 {
			s = s[j+1:]
		}
	}
	for _, end := range []string{"*** END OF", "End of Project Gutenberg", "End of the Project Gutenberg", "END OF THE PROJECT GUTENBERG", "End of this Project Gutenberg"} {
		if i := strings.Index(s, end); i >= 0 {
			s = s[:i]
		}
	}
	var out strings.Builder
	for _, para := range strings.Split(s, "\n\n") {
		para = strings.Join(strings.Fields(para), " ")
		// Headings, tables of contents and the like: no sentence in them.
		if len(para) < 60 || !strings.ContainsAny(para, ".?!") || para == strings.ToUpper(para) {
			continue
		}
		// What is about the edition and not of the book: credits and
		// transcribers' notes, picture captions, footnotes; and what is
		// not prose: lines of dots or rules (a table of contents), and
		// paragraphs thick with figures (tables, indexes).
		if gutenbergNote.MatchString(para) || strings.Contains(para, "....") || strings.Contains(para, ". . . .") ||
			strings.Contains(para, "____") || strings.Contains(para, "----") {
			continue
		}
		digits := 0
		for _, r := range para {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits*12 > len(para) {
			continue
		}
		out.WriteString(para)
		out.WriteByte('\n')
	}
	return out.String()
}

// wikinewsArticles calls f with the text of every published article of a
// Wikinews dump, each paragraph on one line.
func wikinewsArticles(r io.Reader, f func(string)) error {
	type page struct {
		NS       int       `xml:"ns"`
		Redirect *struct{} `xml:"redirect"`
		Text     string    `xml:"revision>text"`
	}
	dec := xml.NewDecoder(r)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "page" {
			var p page
			if err := dec.DecodeElement(&p, &se); err != nil {
				return err
			}
			if p.NS != 0 || p.Redirect != nil || !published.MatchString(p.Text) {
				continue
			}
			if text := wikiText(p.Text); len(text) > 400 {
				f(text)
			}
		}
	}
}

// gutenbergNote matches a paragraph that is about the edition.
var gutenbergNote = regexp.MustCompile(`(?i)project gutenberg|proofread|transcrib|produced by|e-?text|^\[(illustration|footnote|sidenote|note)|^footnotes?\b|\binternet archive\b|\bdigiti[sz]ed\b`)

var (
	published   = regexp.MustCompile(`(?i)\{\{\s*publish`)
	wikiEnd     = regexp.MustCompile(`(?im)^==+\s*(sources?|related|external|sister|references|see also)|\{\{\s*haveyoursay`)
	wikiComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	wikiRef     = regexp.MustCompile(`(?is)<ref[^>]*/>|<ref[^>]*>.*?</ref>`)
	wikiTable   = regexp.MustCompile(`(?s)\{\|.*?\|\}`)
	wikiW       = regexp.MustCompile(`(?i)\{\{\s*w\s*\|([^{}|]*)(?:\|([^{}|]*))?[^{}]*\}\}`)
	wikiTmpl    = regexp.MustCompile(`\{\{[^{}]*\}\}`)
	wikiFile    = regexp.MustCompile(`(?i)\[\[\s*(file|image|category)\s*:[^\[\]]*(\[\[[^\[\]]*\]\][^\[\]]*)*\]\]`)
	wikiLink    = regexp.MustCompile(`\[\[(?:[^\[\]|]*\|)?([^\[\]|]*)\]\]`)
	wikiExt     = regexp.MustCompile(`\[https?://[^\s\]]*\s*([^\]]*)\]`)
	wikiURL     = regexp.MustCompile(`https?://\S+`)
	wikiTag     = regexp.MustCompile(`<[^<>]*>`)
)

// wikiText returns an article's prose from its wiki markup: the
// paragraphs before the sources, without templates, links' targets,
// pictures, tables, lists and headings.
func wikiText(s string) string {
	if loc := wikiEnd.FindStringIndex(s); loc != nil {
		s = s[:loc[0]]
	}
	s = wikiComment.ReplaceAllString(s, "")
	s = wikiRef.ReplaceAllString(s, "")
	s = wikiTable.ReplaceAllString(s, "")
	s = wikiW.ReplaceAllStringFunc(s, func(m string) string {
		g := wikiW.FindStringSubmatch(m)
		if g[2] != "" {
			return g[2]
		}
		return g[1]
	})
	for range 5 {
		t := wikiTmpl.ReplaceAllString(s, "")
		if t == s {
			break
		}
		s = t
	}
	s = wikiFile.ReplaceAllString(s, "")
	s = wikiLink.ReplaceAllString(s, "$1")
	s = wikiExt.ReplaceAllString(s, "$1")
	s = wikiURL.ReplaceAllString(s, "")
	s = wikiTag.ReplaceAllString(s, "")
	s = html.UnescapeString(strings.NewReplacer("'''", "", "''", "").Replace(s))
	var out strings.Builder
	for _, line := range strings.Split(s, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		// Lists, headings, what is left of a table or a template, and
		// lines too short to be a paragraph.
		if len(line) < 60 || strings.ContainsAny(line[:1], "*#:=|!{}[;") || strings.ContainsAny(line, "{}[]|") {
			continue
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.String()
}

// parseShape reads "words,minWord;min2,min3,min4;kept2,kept3,kept4", the
// -shape flag, for trying out sizes.
func parseShape(s string) (ngramShape, error) {
	sh := defaultShape
	if s == "" {
		return sh, nil
	}
	_, err := fmt.Sscanf(s, "%d,%d;%d,%d,%d;%d,%d,%d", &sh.words, &sh.minWord,
		&sh.minCount[1], &sh.minCount[2], &sh.minCount[3], &sh.children[1], &sh.children[2], &sh.children[3])
	return sh, err
}

// unsuitableWords are the words not offered, and unsuitableStems the
// beginnings of such words, so that their other forms go with them.
const (
	unsuitableWords = "arse dick cock cocks pussy damn damned goddamn piss pissed coon coons chink chinks squaw squaws " +
		"rape raped rapes raping rapist rapists incest porn tit tits ass asses fag fags dyke dykes spic spics kike kikes"
	unsuitableStems = "fuck shit bullshit bitch bastard asshole cunt whore slut nigg negro faggot retard molest " +
		"redskin mulatto pornograph incestu"
)
