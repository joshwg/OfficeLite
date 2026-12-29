// People's names the dictionary lacks (data/en.names.gz, built by
// cmd/proofdata -names from the US Census Bureau's tables): surnames such
// as Damron, Peeples and Trantham, and given names. A name is correct
// only with its capital, as the dictionary's own names are (Damron,
// DAMRON, not damron), and is never offered as a suggestion.

package spell

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// NamesHeader is the first line of a names file. Each line after it is a
// name in lower case, a tab, its kind ('g' a given name, 's' a surname,
// 'b' both) and the band of how many people have the surname ('A' for
// 100 to 199, one letter more per doubling; '0' for a given name only).
const NamesHeader = "officelite-names 1"

//go:embed data/en.names.gz
var namesGz []byte

// MinSurnameBand is the fewest people a surname must have to count, as a
// band (0 for every surname in the list, 1 for 200 or more, 2 for 400...).
// The list is built with its own minimum; this is for measuring a higher
// one (cmd/proofeval -name-band) without a rebuild.
var MinSurnameBand = 0

type nameList struct {
	text  string   // the names, each followed by its kind and band
	start []uint32 // where each name starts in text
}

var names = sync.OnceValues(func() (*nameList, error) {
	zr, err := gzip.NewReader(bytes.NewReader(namesGz))
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(zr)
	if !sc.Scan() || sc.Text() != NamesHeader {
		return nil, fmt.Errorf("names: not a %q file", NamesHeader)
	}
	var b strings.Builder
	l := &nameList{}
	for sc.Scan() {
		line := sc.Text()
		if len(line) < 4 || line[len(line)-3] != '\t' {
			return nil, fmt.Errorf("names: bad line %q", line)
		}
		l.start = append(l.start, uint32(b.Len()))
		b.WriteString(line[:len(line)-3])
		b.WriteString(line[len(line)-2:])
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	l.text = b.String()
	l.start = append(l.start, uint32(len(l.text)))
	return l, nil
})

// lookup returns the kind and band of a lower-case name, or 0.
func (l *nameList) lookup(key string) (kind, band byte) {
	n := len(l.start) - 1
	i := sort.Search(n, func(i int) bool { return l.text[l.start[i]:l.start[i+1]-2] >= key })
	if i < n && l.text[l.start[i]:l.start[i+1]-2] == key {
		e := l.start[i+1]
		return l.text[e-2], l.text[e-1]
	}
	return 0, 0
}

// nameKey is the list's spelling of a word: lower case, without
// apostrophes and accents (O'Neill and O’Neill are oneill).
func nameKey(word string) (string, bool) {
	first, _ := utf8.DecodeRuneInString(word)
	if !unicode.IsUpper(first) {
		return "", false // a name only with its capital
	}
	key := strings.ToLower(stripAccents(strings.NewReplacer("'", "", "’", "").Replace(word)))
	for _, c := range key {
		if c < 'a' || c > 'z' {
			return "", false
		}
	}
	return key, true
}

// isName reports whether word, with its capital, is a name in the list:
// a surname had by enough people, or a given name. A family's plural
// (the Bennets) counts as the surname.
func isName(word string) bool {
	key, ok := nameKey(word)
	if !ok {
		return false
	}
	l, err := names()
	if err != nil {
		return false
	}
	known := func(key string) bool {
		kind, band := l.lookup(key)
		return kind == 'g' || kind == 'b' || kind == 's' && int(band-'A') >= MinSurnameBand
	}
	if known(key) {
		return true
	}
	base, plural := strings.CutSuffix(key, "s")
	return plural && len(base) > 1 && known(base)
}

// GivenName reports whether word, with its capital, is a given name
// (John, Kris, Michelle): one after which a capitalised word the checker
// does not know is taken for a surname.
func GivenName(word string) bool {
	key, ok := nameKey(word)
	if !ok {
		return false
	}
	l, err := names()
	if err != nil {
		return false
	}
	kind, _ := l.lookup(key)
	return kind == 'g' || kind == 'b'
}
