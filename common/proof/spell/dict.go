// Package spell checks the spelling of single words and suggests
// corrections. It knows nothing of documents or user interfaces: the
// caller (package proof) splits text into words and decides which to
// check.
//
// The English dictionary is embedded (data/en.dict.gz, built by
// cmd/proofdata from the SCOWL word lists): about 113,000 words, each
// marked with the spelling variants it belongs to (American, British with
// -ise, British with -ize) and with a frequency rank used to order
// suggestions. It is decoded once, on first use, into one block of bytes
// that is searched by bisection; nothing is indexed ahead of time, so it
// costs about 2 MB of memory in the desktop and browser builds alike.
// People's names the dictionary lacks are in a second list (names.go),
// decoded the first time a word with a capital is not in the dictionary.
package spell

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"officelite/common/limits"
)

// Variant is a set of spelling variants of English.
type Variant uint8

const (
	US    Variant = 1 << iota // American: color, organize
	GBIse                     // British: colour, organise
	GBIze                     // British, Oxford spelling: colour, organize
)

const (
	// FlagNoSuggest marks a word that is accepted but never offered as a
	// suggestion (SCOWL's list of taboo words). It shares the flag byte
	// with the Variant bits.
	FlagNoSuggest = 1 << 3

	// MaxRank is the highest frequency rank. Rank 0 is a word the
	// frequency list lacks; each step above 1 is a doubling of how often
	// the word is used.
	MaxRank = 31

	// DictHeader is the first line of a dictionary file. The lines after
	// it are sorted by byte order, each a word, a tab, a flag character,
	// a rank character (EncodeFlags, EncodeRank) and the word's Forms as
	// two hexadecimal digits.
	DictHeader = "#officelite-dict 2"
)

// Forms says what a word can be, as far as the word lists' affix rules
// tell: a set of the bits below. It is a hint for the part-of-speech
// tagger, not a grammar: irregular forms (went, children) have none, and
// a noun that is also a verb (book) has the verb's.
type Forms uint8

const (
	FormVerb   Forms = 1 << iota // takes -ed or -ing: walk
	FormVerbS                    // the -s form of such a word: walks
	FormS                        // an -s form of any word: walks, dogs
	FormEd                       // an -ed form: walked
	FormIng                      // an -ing form: walking
	FormAdj                      // takes -er, -est, -ness or -ly: quick
	FormLy                       // an -ly form: quickly
	FormDegree                   // an -er or -est form: quicker, quickest
)

// EncodeFlags is the character a dictionary file stores for a flag byte.
func EncodeFlags(f byte) byte { return 'a' + f }

// EncodeRank is the character a dictionary file stores for a rank.
func EncodeRank(r int) byte { return 'A' + byte(r) }

//go:embed data/en.dict.gz
var englishData []byte

// Dict is a word list in memory. It is read-only after loading, so any
// number of goroutines may use it.
type Dict struct {
	text  []byte   // the words, one after another
	start []uint32 // word i is text[start[i]:start[i+1]]
	flags []byte   // Variant bits and FlagNoSuggest
	rank  []byte   // 0..MaxRank
	forms []Forms

	lenOnce sync.Once
	byLen   [][]uint32 // word indexes by length in bytes, for Suggest

	mixedOnce sync.Once
	mixed     map[string]byte // CAPITALS form → variants, for words like iPhone

	keyOnce  sync.Once
	keyText  []byte   // every word's phonetic key, one after another
	keyStart []uint32 // word i's key is keyText[keyStart[i]:keyStart[i+1]]
}

var english struct {
	once sync.Once
	dict *Dict
	err  error
}

// English returns the embedded English dictionary, decoding it on the
// first call (about 20 ms).
func English() (*Dict, error) {
	english.once.Do(func() {
		zr, err := gzip.NewReader(bytes.NewReader(englishData))
		if err != nil {
			english.err = err
			return
		}
		english.dict, english.err = ReadDict(io.LimitReader(zr, limits.ProofDictMaxBytes))
	})
	return english.dict, english.err
}

// ReadDict reads a dictionary file (see DictHeader).
func ReadDict(r io.Reader) (*Dict, error) {
	sc := bufio.NewScanner(r)
	if !sc.Scan() || sc.Text() != DictHeader {
		return nil, fmt.Errorf("spell: not a dictionary file")
	}
	d := &Dict{}
	var prev []byte
	for sc.Scan() {
		line := sc.Bytes()
		tab := bytes.IndexByte(line, '\t')
		if tab <= 0 || len(line) != tab+5 {
			return nil, fmt.Errorf("spell: bad dictionary line %q", line)
		}
		forms, err := strconv.ParseUint(string(line[tab+3:]), 16, 8)
		if err != nil {
			return nil, fmt.Errorf("spell: bad dictionary line %q", line)
		}
		word := line[:tab]
		if bytes.Compare(word, prev) <= 0 {
			return nil, fmt.Errorf("spell: dictionary not sorted at %q", word)
		}
		d.start = append(d.start, uint32(len(d.text)))
		d.text = append(d.text, word...)
		prev = d.text[len(d.text)-len(word):]
		d.flags = append(d.flags, line[tab+1]-'a')
		d.rank = append(d.rank, line[tab+2]-'A')
		d.forms = append(d.forms, Forms(forms))
	}
	d.start = append(d.start, uint32(len(d.text)))
	return d, sc.Err()
}

// Len is the number of words.
func (d *Dict) Len() int { return len(d.flags) }

// word returns word i without copying it.
func (d *Dict) word(i int) []byte { return d.text[d.start[i]:d.start[i+1]] }

// CountPrefix returns how many words start with prefix, spelled exactly
// so, in any variant.
func (d *Dict) CountPrefix(prefix string) int {
	if prefix == "" {
		return d.Len()
	}
	at := func(w string) int {
		lo, hi := 0, d.Len()
		for lo < hi {
			mid := int(uint(lo+hi) >> 1)
			if string(d.word(mid)) < w {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		return lo
	}
	// The first word past every word with the prefix: the prefix with
	// its last byte raised, carrying over a 0xFF.
	end := []byte(prefix)
	for len(end) > 0 && end[len(end)-1] == 0xFF {
		end = end[:len(end)-1]
	}
	if len(end) == 0 {
		return d.Len() - at(prefix)
	}
	end[len(end)-1]++
	return at(string(end)) - at(prefix)
}

// find returns the index of w, or -1.
func (d *Dict) find(w string) int {
	lo, hi := 0, d.Len()
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if string(d.word(mid)) < w {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < d.Len() && string(d.word(lo)) == w {
		return lo
	}
	return -1
}

// has reports whether w, spelled exactly so, is a word of variant v.
func (d *Dict) has(w string, v Variant) bool {
	i := d.find(w)
	return i >= 0 && d.flags[i]&byte(v) != 0
}

// Rank returns the frequency rank of word, spelled exactly so (0 if the
// word is not in the dictionary or has no count): one step per doubling
// of its count in a large corpus of books, up to MaxRank.
func (d *Dict) Rank(word string) int {
	if i := d.find(word); i >= 0 {
		return int(d.rank[i])
	}
	return 0
}

// Has reports whether the dictionary has word, spelled exactly so, in any
// variant.
func (d *Dict) Has(word string) bool { return d.find(word) >= 0 }

// Forms returns what word can be (see Forms), looking it up as written
// and then in lower case, and whether the dictionary has it at all.
func (d *Dict) Forms(word string) (Forms, bool) {
	i := d.find(word)
	if i < 0 {
		i = d.find(strings.ToLower(word))
	}
	if i < 0 {
		return 0, false
	}
	return d.forms[i], true
}

// lengths returns the word indexes grouped by length, built on the first
// call: Suggest only compares words about as long as the misspelling.
func (d *Dict) lengths() [][]uint32 {
	d.lenOnce.Do(func() {
		for i := 0; i < d.Len(); i++ {
			n := len(d.word(i))
			for len(d.byLen) <= n {
				d.byLen = append(d.byLen, nil)
			}
			d.byLen[n] = append(d.byLen[n], uint32(i))
		}
	})
	return d.byLen
}

// mixedCase returns, for every word with a capital after its first letter
// (iPhone, McDonald, PhD), its spelling in capitals and the variants that
// have it, so that Correct can accept IPHONE. There are a few thousand;
// the map is built on the first call.
func (d *Dict) mixedCase() map[string]byte {
	d.mixedOnce.Do(func() {
		d.mixed = map[string]byte{}
		for i := 0; i < d.Len(); i++ {
			w := d.word(i)
			for _, c := range w[1:] {
				if 'A' <= c && c <= 'Z' {
					d.mixed[strings.ToUpper(string(w))] |= d.flags[i] & byte(US|GBIse|GBIze)
					break
				}
			}
		}
	})
	return d.mixed
}

// key returns word i's phonetic key (phonetic.go). The keys of all the
// words are worked out on the first call, about 1 MB and 30 ms.
func (d *Dict) key(i int) []byte {
	d.keyOnce.Do(func() {
		d.keyStart = make([]uint32, 0, d.Len()+1)
		for j := 0; j < d.Len(); j++ {
			d.keyStart = append(d.keyStart, uint32(len(d.keyText)))
			d.keyText = append(d.keyText, phoneticKey(string(d.word(j)))...)
		}
		d.keyStart = append(d.keyStart, uint32(len(d.keyText)))
	})
	return d.keyText[d.keyStart[i]:d.keyStart[i+1]]
}
