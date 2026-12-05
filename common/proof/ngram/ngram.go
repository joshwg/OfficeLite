// Package ngram predicts the words a writer is about to type from the
// words just typed: the rest of the word under the caret, and the next
// word or few when they are likely enough.
//
// It counts, it does not understand. A Model holds how often each run of
// one to four words turned up in a few million words of prose (see
// data/README.md for the texts), pruned to the runs that are useful for
// prediction: for each run of words, the handful of words that most often
// came next. Predict looks up the longest run it knows that ends at the
// caret, takes the commonest next word, and offers it only when its share
// of what followed that run is above a gate. So it speaks seldom, and is
// usually right when it does; cmd/proofeval -predict measures both.
//
// The English model is embedded (data/en.ngram.gz, built by cmd/proofdata
// -ngram) and decoded on first use.
package ngram

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"officelite/common/limits"
)

// Header is the first line of a model file. After it come, each as an
// unsigned varint unless said otherwise:
//
//	the number of words, then the words, each ending in a newline, most
//	frequent first: a word's place is its id. The first four are fixed
//	(Unknown, Start, Number, Comma).
//
//	for each order from 1 to MaxOrder, the number of runs of that many
//	words, and then
//	  order 1: one count code (a byte) per word, in id order (Unknown's
//	  is the count of all the words the model does not have);
//	  higher orders: for every run of the order below, in order, how
//	  many runs extend it by one word; then for all those extensions in
//	  order, the last word's id (the first of each parent as it is, the
//	  others as the difference from the one before); then a count code
//	  (a byte) each.
//
// A count code c stands for the count Counts[c], the largest table entry
// not above the true count.
const Header = "OfficeLite ngram 1"

// MaxOrder is the longest run of words a model counts.
const MaxOrder = 4

// The ids of the tokens that are not words.
const (
	Unknown = iota // a word the model does not have; never in a run
	Start          // the start of a sentence or a paragraph
	Number         // any number
	Comma          // a comma, semicolon, colon, dash or bracket
	firstWord
)

// special are the fixed tokens' names in a model file.
var special = [firstWord]string{"<unk>", "<s>", "<num>", ","}

// Counts are the counts a count code stands for: every count up to 16,
// then steps of about six percent.
var Counts = func() (t [256]uint32) {
	v := 1.0
	for i := range t {
		t[i] = uint32(v)
		v = max(v+1, float64(uint32(v*1.062)))
	}
	return
}()

// Code returns the count code for n: the largest whose count is not
// above n (0 for n below 1).
func Code(n uint32) uint8 {
	i := sort.Search(len(Counts), func(i int) bool { return Counts[i] > n })
	return uint8(max(i-1, 0))
}

// level holds the runs of one length. Run j's last word is id[j] (at the
// first level the id is j itself and id is nil), its count Counts[code[j]],
// and the runs that extend it are next[j] to next[j+1] of the level
// above, sorted by id.
type level struct {
	id   []uint16
	code []uint8
	next []uint32
}

// Model is a set of counted runs of words. It is not changed after it is
// read, and may be used from several goroutines.
type Model struct {
	words  []string
	sorted []uint16 // the word ids, in the words' byte order
	levels [MaxOrder]level
	total  float64 // the sum of the words' counts
	all    float64 // the sum of all tokens' counts: words, unknown words and the fixed tokens
	// The sums of the counts of the words that start with a capital
	// letter, and of the others.
	capital, small float64
}

//go:embed data/en.ngram.gz
var englishData []byte

var english struct {
	once  sync.Once
	model *Model
	err   error
}

// English returns the embedded English model, decoding it on the first
// call.
func English() (*Model, error) {
	english.once.Do(func() {
		zr, err := gzip.NewReader(bytes.NewReader(englishData))
		if err != nil {
			english.err = err
			return
		}
		english.model, english.err = Read(io.LimitReader(zr, limits.ProofNgramMaxBytes))
	})
	return english.model, english.err
}

// Read reads a model file (see Header).
func Read(r io.Reader) (*Model, error) {
	br := bufio.NewReader(r)
	bad := func(what string) (*Model, error) { return nil, fmt.Errorf("ngram: bad model file: %s", what) }
	if line, err := br.ReadString('\n'); err != nil || strings.TrimSuffix(line, "\n") != Header {
		return nil, fmt.Errorf("ngram: not a model file")
	}
	num := func(limit uint64) (int, bool) {
		v, err := binary.ReadUvarint(br)
		return int(v), err == nil && v <= limit
	}
	nWords, ok := num(1 << 16)
	if !ok || nWords < firstWord {
		return bad("word count")
	}
	m := &Model{words: make([]string, nWords)}
	for i := range m.words {
		w, err := br.ReadString('\n')
		if err != nil || len(w) < 2 || len(w) > limits.ProofMaxWordLen*4+1 {
			return bad("word list")
		}
		m.words[i] = w[:len(w)-1]
	}
	for i, name := range special {
		if m.words[i] != name {
			return bad("fixed tokens")
		}
	}
	m.sorted = make([]uint16, 0, nWords-firstWord)
	for i := firstWord; i < nWords; i++ {
		m.sorted = append(m.sorted, uint16(i))
	}
	sort.Slice(m.sorted, func(i, j int) bool { return m.words[m.sorted[i]] < m.words[m.sorted[j]] })
	for i := 1; i < len(m.sorted); i++ {
		if m.words[m.sorted[i]] == m.words[m.sorted[i-1]] {
			return bad("a word twice")
		}
	}

	parents := 0
	for order := 1; order <= MaxOrder; order++ {
		n, ok := num(limits.ProofNgramMaxBytes)
		if !ok {
			return bad("run count")
		}
		lv := &m.levels[order-1]
		if order == 1 {
			if n != nWords {
				return bad("single words")
			}
		} else {
			// How many extensions each parent has, then their ids.
			prev := &m.levels[order-2]
			prev.next = make([]uint32, parents+1)
			sum := 0
			for j := range parents {
				k, ok := num(uint64(nWords))
				if sum += k; !ok || sum > n {
					return bad("extension counts")
				}
				prev.next[j+1] = uint32(sum)
			}
			if sum != n {
				return bad("extension counts")
			}
			lv.id = make([]uint16, n)
			for j := range parents {
				last := -1
				for k := prev.next[j]; k < prev.next[j+1]; k++ {
					d, ok := num(uint64(nWords))
					if last < 0 {
						last = d
					} else {
						last += d
					}
					// Ids rise within a parent, and no run holds Unknown.
					if !ok || last >= nWords || last == Unknown || d == 0 && k > prev.next[j] {
						return bad("extension ids")
					}
					lv.id[k] = uint16(last)
				}
			}
		}
		lv.code = make([]uint8, n)
		if _, err := io.ReadFull(br, lv.code); err != nil {
			return bad("counts")
		}
		parents = n
	}
	m.levels[MaxOrder-1].next = make([]uint32, parents+1) // the longest runs have no extensions
	if _, err := br.ReadByte(); err != io.EOF {
		return bad("data after the end")
	}
	for i, c := range m.levels[0].code {
		if i >= firstWord {
			m.total += float64(Counts[c])
			if r, _ := utf8.DecodeRuneInString(m.words[i]); unicode.IsUpper(r) {
				m.capital += float64(Counts[c])
			} else {
				m.small += float64(Counts[c])
			}
		}
		m.all += float64(Counts[c])
	}
	if m.total == 0 {
		return bad("no counts")
	}
	m.capital, m.small = max(m.capital, 1), max(m.small, 1)
	return m, nil
}

// Gram is one counted run of words for Write: its ids, as many as its
// order, and its count.
type Gram struct {
	IDs   [MaxOrder]uint16
	Count uint32
}

// Write writes a model file: the words, most frequent first after the
// four fixed tokens (Write puts those in), and for each order its runs.
// Every run's beginning, one word shorter, must be a run of the order
// below, and the single words must be all the words, in id order.
func Write(w io.Writer, words []string, grams [MaxOrder][]Gram) error {
	var b bytes.Buffer
	b.WriteString(Header + "\n")
	put := func(v int) { b.Write(binary.AppendUvarint(nil, uint64(v))) }
	n := firstWord + len(words)
	if n > 1<<16 {
		return fmt.Errorf("ngram: %d words, more than ids can number", n)
	}
	put(n)
	for _, name := range special {
		b.WriteString(name + "\n")
	}
	for _, word := range words {
		if word == "" || strings.ContainsAny(word, "\n") {
			return fmt.Errorf("ngram: bad word %q", word)
		}
		b.WriteString(word + "\n")
	}
	if len(grams[0]) != n {
		return fmt.Errorf("ngram: %d single words for %d ids", len(grams[0]), n)
	}
	for order := 1; order <= MaxOrder; order++ {
		list := grams[order-1]
		less := func(a, c *Gram) int {
			for k := range order {
				if a.IDs[k] != c.IDs[k] {
					return int(a.IDs[k]) - int(c.IDs[k])
				}
			}
			return 0
		}
		for i := 1; i < len(list); i++ {
			if less(&list[i-1], &list[i]) >= 0 {
				return fmt.Errorf("ngram: order %d is not sorted, or has a run twice", order)
			}
		}
		put(len(list))
		if order == 1 {
			for i, g := range list {
				if int(g.IDs[0]) != i {
					return fmt.Errorf("ngram: single word %d has id %d", i, g.IDs[0])
				}
			}
		} else {
			// Walk the parents and their extensions together.
			parents := grams[order-2]
			k := 0
			var ids bytes.Buffer
			for p := range parents {
				start := k
				for k < len(list) && [MaxOrder]uint16(prefix(list[k].IDs, order-1)) == parents[p].IDs {
					d := int(list[k].IDs[order-1])
					if k > start {
						d -= int(list[k-1].IDs[order-1])
					}
					ids.Write(binary.AppendUvarint(nil, uint64(d)))
					k++
				}
				put(k - start)
			}
			if k != len(list) {
				return fmt.Errorf("ngram: an order %d run extends no run of order %d", order, order-1)
			}
			b.Write(ids.Bytes())
		}
		for _, g := range list {
			b.WriteByte(Code(g.Count))
		}
	}
	_, err := w.Write(b.Bytes())
	return err
}

// prefix returns ids with all but the first n set to zero.
func prefix(ids [MaxOrder]uint16, n int) [MaxOrder]uint16 {
	for k := n; k < MaxOrder; k++ {
		ids[k] = 0
	}
	return ids
}

// Words returns how many words the model has.
func (m *Model) Words() int { return len(m.words) - firstWord }

// Runs returns how many runs of each order the model counts.
func (m *Model) Runs() (n [MaxOrder]int) {
	for i := range m.levels {
		n[i] = len(m.levels[i].code)
	}
	return
}

// ID returns a word's id, or Unknown.
func (m *Model) ID(word string) uint16 {
	i := sort.Search(len(m.sorted), func(i int) bool { return m.words[m.sorted[i]] >= word })
	if i < len(m.sorted) && m.words[m.sorted[i]] == word {
		return m.sorted[i]
	}
	return Unknown
}

// Word returns the word with an id ("" for one that is not a word).
func (m *Model) Word(id uint16) string {
	if int(id) < firstWord || int(id) >= len(m.words) {
		return ""
	}
	return m.words[id]
}

// find returns the place of the run ids at its level, and whether the
// model has it.
func (m *Model) find(ids []uint16) (int, bool) {
	if len(ids) == 0 || len(ids) > MaxOrder || int(ids[0]) >= len(m.words) {
		return 0, false
	}
	j := int(ids[0])
	for k := 1; k < len(ids); k++ {
		lo, hi := int(m.levels[k-1].next[j]), int(m.levels[k-1].next[j+1])
		id := m.levels[k].id
		i := lo + sort.Search(hi-lo, func(i int) bool { return id[lo+i] >= ids[k] })
		if i >= hi || id[i] != ids[k] {
			return 0, false
		}
		j = i
	}
	return j, true
}

// Count returns how often the run of words with these ids was seen, to
// the precision of a count code; 0 for a run the model does not have.
func (m *Model) Count(ids ...uint16) uint32 {
	j, ok := m.find(ids)
	if !ok {
		return 0
	}
	return Counts[m.levels[len(ids)-1].code[j]]
}
