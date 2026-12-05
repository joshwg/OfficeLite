// Predicting from a model.

package ngram

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Options say how freely Predict speaks.
type Options struct {
	// Gate is the least share of the cases, from 0 to 1, in which a
	// prediction must have been right in the model's texts for it to be
	// offered. 0 means DefaultGate.
	Gate float64
	// MaxWords is the most words a prediction runs to. 0 means
	// DefaultMaxWords.
	MaxWords int
	// MinChars is the least number of characters worth offering, spaces
	// aside: taking a prediction costs a key. 0 means DefaultMinChars.
	MinChars int
	// Others, if set, returns how many words there are that start with
	// typed, in the model or not (the spelling dictionary's count). The
	// model has only the commoner words: when one of its words is the
	// only one of them that starts as typed, the rarer words that do so
	// too are still what the writer may mean.
	Others func(typed string) int
	// Allowed, if set, says which words the writer may mean, by id (see
	// Model.Allowed): those of the writer's spelling variant. The others
	// are neither offered nor counted as what might have been meant, so
	// that "organi" is "organization" to one writer and "organisation" to
	// another, though the model's texts had both.
	Allowed []bool
}

// The defaults, chosen with cmd/proofeval -predict (see
// Documentation/PROOFING.md for the measures).
const (
	DefaultGate     = 0.8
	DefaultMaxWords = 3
	DefaultMinChars = 3
)

const (
	// tailBytes is how much text before the caret Predict reads: more
	// than MaxOrder words need.
	tailBytes = 240
	// otherCount is the count each word that the model lacks is taken
	// to have: the builder leaves out words seen less often than this.
	otherCount = 8
	// doubt is added to the count of a run of words before the shares
	// of what followed it are taken, so that a run seen a few times does
	// not speak with certainty.
	doubt = 2
)

// Predict returns the text that most likely follows before, the text of
// a paragraph up to the caret: the rest of the word being typed, perhaps
// with a word or two more, or a space and the next word. It returns ""
// when nothing is likely enough, which is most of the time.
func (m *Model) Predict(before string, opt Options) string {
	gate := opt.Gate
	if gate <= 0 {
		gate = DefaultGate
	}
	maxWords := opt.MaxWords
	if maxWords <= 0 {
		maxWords = DefaultMaxWords
	}

	// The last few tokens are enough. If the text is cut, its first
	// token may be half a word, and is dropped.
	tail, whole := before, true
	if len(tail) > tailBytes {
		tail, whole = tail[len(tail)-tailBytes:], false
		for len(tail) > 0 && !utf8.RuneStart(tail[0]) {
			tail = tail[1:]
		}
	}
	tokens, open := Tokens(tail)
	if !whole && len(tokens) > 0 {
		tokens = tokens[1:]
	}
	typed := ""
	if open {
		if len(tokens) == 0 {
			return "" // one word longer than the text read: no word at all
		}
		last := tokens[len(tokens)-1]
		if last.Kind != Word {
			return ""
		}
		typed, tokens = last.Text, tokens[:len(tokens)-1]
		// The typed part as it stands in the text: an apostrophe may be
		// typographic, and a trailing one or a hyphen is not in the token.
		if !strings.HasSuffix(strings.ReplaceAll(before, "’", "'"), typed) {
			return ""
		}
		// Capitals beyond the first letter: an abbreviation or a name.
		if _, changed := Lower(typed); !changed && unicode.IsUpper(firstRune(typed)) && utf8.RuneCountInString(typed) > 1 {
			return ""
		}
	}

	// The tokens as ids, the paragraph's start being a sentence's.
	ids := make([]uint16, 0, len(tokens)+1)
	if whole {
		ids = append(ids, Start)
	}
	for _, t := range tokens {
		id := uint16(Unknown)
		switch t.Kind {
		case Stop:
			id = Start
		case Break:
			id = Comma
		case Num:
			id = Number
		case Word:
			id = m.wordID(t.Text, len(ids) > 0 && ids[len(ids)-1] == Start)
		}
		if id == Start && len(ids) > 0 && ids[len(ids)-1] == Start {
			continue
		}
		ids = append(ids, id)
	}
	// What is known of the context: up to three ids, none unknown.
	ctx := ids
	for i := len(ctx) - 1; i >= 0; i-- {
		if ctx[i] == Unknown {
			ctx = ctx[i+1:]
			break
		}
	}
	if len(ctx) > MaxOrder-1 {
		ctx = ctx[len(ctx)-(MaxOrder-1):]
	}
	// Nothing from before the sentence: the builder counts no run that
	// crosses a sentence's start.
	for i := len(ctx) - 1; i > 0; i-- {
		if ctx[i] == Start {
			ctx = ctx[i:]
			break
		}
	}
	ctx = append([]uint16(nil), ctx...)
	starts := len(ids) > 0 && ids[len(ids)-1] == Start // the next word starts a sentence

	var out strings.Builder
	share := 1.0
	words := 0
	if typed != "" {
		// A word that starts a sentence is looked for in small letters
		// too: "Th" may be "The".
		alt := ""
		if l, changed := Lower(typed + "x"); changed && starts {
			alt = l[:len(l)-1]
		}
		id, p, ok := m.best(ctx, typed, alt, opt)
		if !ok {
			return ""
		}
		share = p
		word := m.words[id]
		// What is typed of it: as typed, or in small letters, which may
		// be shorter in bytes (İs for is).
		n := len(typed)
		if !strings.HasPrefix(word, typed) {
			n = len(alt)
		}
		if len(word) == n {
			// The word is complete as typed: what comes after it?
		} else {
			if share < gate {
				return ""
			}
			out.WriteString(word[n:])
			words++
		}
		ctx = push(ctx, id)
	}
	for words < maxWords {
		id, p, ok := m.best(ctx, "", "", opt)
		if share *= p; !ok || share < gate {
			break
		}
		word := m.words[id]
		if out.Len() == 0 {
			// The first thing offered: after a space, unless one is
			// there or none belongs (after an opening bracket or
			// quotation mark).
			if needsSpace(before) {
				out.WriteByte(' ')
			}
			if starts && typed == "" {
				r, size := utf8.DecodeRuneInString(word)
				word = string(unicode.ToUpper(r)) + word[size:]
			}
		} else {
			out.WriteByte(' ')
		}
		out.WriteString(word)
		words++
		ctx = push(ctx, id)
	}
	minChars := opt.MinChars
	if minChars <= 0 {
		minChars = DefaultMinChars
	}
	if utf8.RuneCountInString(strings.ReplaceAll(out.String(), " ", "")) < minChars {
		return ""
	}
	return out.String()
}

// needsSpace reports whether a word put after before wants a space in
// front of it.
func needsSpace(before string) bool {
	r, size := utf8.DecodeLastRuneInString(before)
	switch {
	case before == "", unicode.IsSpace(r), strings.ContainsRune("([{“‘", r):
		return false
	case r == '"' || r == '\'':
		// A straight quotation mark opens after a space, a bracket or
		// nothing, and closes after anything else.
		p, _ := utf8.DecodeLastRuneInString(before[:len(before)-size])
		return !(len(before) == size || unicode.IsSpace(p) || strings.ContainsRune("([{", p))
	}
	return true
}

func firstRune(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

// push returns ctx with id after it, cut to the longest context a model
// has.
func push(ctx []uint16, id uint16) []uint16 {
	ctx = append(ctx, id)
	if len(ctx) > MaxOrder-1 {
		ctx = ctx[len(ctx)-(MaxOrder-1):]
	}
	return ctx
}

// wordID returns the id of a word of the text. One that starts a
// sentence with a capital is taken in small letters if the model has seen
// it so more often (The, but not London).
func (m *Model) wordID(word string, starts bool) uint16 {
	id := m.ID(word)
	if !starts {
		return id
	}
	if l, changed := Lower(word); changed {
		if lid := m.ID(l); lid != Unknown && (id == Unknown || m.levels[0].code[lid] >= m.levels[0].code[id]) {
			return lid
		}
	}
	return id
}

// best returns the word most likely to follow the context ctx, among the
// words that start with typed (or with alt, if it is not empty), and its
// share of such cases.
//
// The chance of a word after a context is its share of what followed the
// longest run of the context, as far as the model kept that; the part it
// did not keep (the rarer next words, pruned away) is shared out as the
// next shorter run of the context says, and so on down to how common
// each word is by itself. With some of the word typed, the chance is
// taken among the words that start so.
func (m *Model) best(ctx []uint16, typed, alt string, opt Options) (id uint16, share float64, ok bool) {
	allowed := opt.Allowed
	// The word before, if nothing is typed: the same word again is not
	// offered (very, very), likely as it sometimes is.
	again := uint16(Unknown)
	for i := len(ctx) - 1; i >= 0 && typed == ""; i-- {
		if ctx[i] >= firstWord {
			again = ctx[i]
			break
		}
		if ctx[i] != Comma {
			break
		}
	}
	fits := func(w uint16) bool {
		if w < firstWord || w == again || allowed != nil && !allowed[w] {
			return false
		}
		word := m.words[w]
		return typed == "" || strings.HasPrefix(word, typed) || alt != "" && strings.HasPrefix(word, alt)
	}
	// The runs of the context the model knows, shortest first, with what
	// was kept of each.
	type run struct {
		lo, hi     uint32
		total      float64 // how often the run was seen, and a little: a run seen seldom says little
		kept, fits float64 // the counts of the next words kept, and of those that fit
	}
	var runs [MaxOrder - 1]run
	var cands []uint16
	for k := 1; k <= len(ctx); k++ {
		j, found := m.find(ctx[len(ctx)-k:])
		if !found {
			break // a longer run cannot be known either
		}
		lv, up := &m.levels[k-1], &m.levels[k]
		r := &runs[k-1]
		r.lo, r.hi, r.total = lv.next[j], lv.next[j+1], float64(Counts[lv.code[j]])+doubt
		for i := r.lo; i < r.hi; i++ {
			c := float64(Counts[up.code[i]])
			r.kept += c
			if fits(up.id[i]) {
				r.fits += c
				cands = append(cands, up.id[i])
			}
		}
		r.total = max(r.total, r.kept)
	}
	// With no context at all, or none that has a fitting word, the
	// commonest fitting word is the only candidate; without anything
	// typed there is then nothing to say.
	one := &m.levels[0]
	fitting := 0.0 // the share of all tokens that fit
	// With something typed, a word's chance by itself is taken among the
	// words that start with a capital, or with a small letter, as it
	// does: after "the Medical" nearly every word has a capital, and the
	// few such words the model kept there are not all there were.
	base := m.all
	if typed != "" {
		base = m.small
		if unicode.IsUpper(firstRune(typed)) && alt == "" {
			base = m.capital
		}
		var top uint16
		sum, most := 0.0, -1.0
		have := 0 // the model's words that start so, allowed or not
		m.each(typed, alt, func(w uint16) {
			have++
			c := float64(Counts[one.code[w]])
			if allowed != nil && !allowed[w] {
				return
			}
			if sum += c; c > most {
				top, most = w, c
			}
		})
		if most >= 0 {
			cands = append(cands, top)
		}
		// Words the model does not have may start so too: those the
		// caller knows of, each seen a few times, and for the rest a
		// part of all the unknown words as large as such words' part of
		// the known ones.
		others := 0.0
		if opt.Others != nil {
			n := opt.Others(typed)
			if alt != "" && alt != typed {
				n += opt.Others(alt)
			}
			others = otherCount * float64(max(n-have, 0))
		}
		fitting = min((sum+others+float64(Counts[one.code[Unknown]])*sum/m.total)/base, 1)
	} else {
		fitting = 1
	}
	if len(cands) == 0 {
		return 0, 0, false
	}
	// chance returns the chance of a word after the context, given its
	// chance by itself: count gives its count after each run.
	chance := func(alone float64, count func(k int, r *run) float64) float64 {
		p := alone
		for k := range runs {
			r := &runs[k]
			if r.total == 0 {
				break
			}
			p = count(k, r)/r.total + (1-r.kept/r.total)*p
		}
		return p
	}
	among := chance(fitting, func(k int, r *run) float64 { return r.fits })
	bestP := -1.0
	for _, w := range cands {
		p := chance(min(float64(Counts[one.code[w]])/base, 1), func(k int, r *run) float64 {
			up := &m.levels[k+1]
			lo, hi := int(r.lo), int(r.hi)
			i := lo + sort.Search(hi-lo, func(i int) bool { return up.id[lo+i] >= w })
			if i < hi && up.id[i] == w {
				return float64(Counts[up.code[i]])
			}
			return 0
		})
		if p > bestP {
			id, bestP = w, p
		}
	}
	if bestP < 0 || among <= 0 {
		return 0, 0, false
	}
	return id, min(bestP/among, 1), true
}

// Allowed returns, for Options.Allowed, which of the model's words allow
// accepts.
func (m *Model) Allowed(allow func(word string) bool) []bool {
	out := make([]bool, len(m.words))
	for i := firstWord; i < len(m.words); i++ {
		out[i] = allow(m.words[i])
	}
	return out
}

// each calls f with every word that starts with typed, or with alt if it
// is not empty.
func (m *Model) each(typed, alt string, f func(uint16)) {
	for _, p := range []string{typed, alt} {
		if p == "" || p == alt && alt == typed {
			continue
		}
		i := sort.Search(len(m.sorted), func(i int) bool { return m.words[m.sorted[i]] >= p })
		for ; i < len(m.sorted) && strings.HasPrefix(m.words[m.sorted[i]], p); i++ {
			f(m.sorted[i])
		}
	}
}
