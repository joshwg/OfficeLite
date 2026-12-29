// Command proofdata builds the data files that common/proof embeds. It is
// run by hand when a source list changes, never by the build, and its
// output is committed:
//
//	go run ./cmd/proofdata            # fetch the sources, write the dictionary
//	go run ./cmd/proofdata -cache DIR # keep the downloads in DIR
//
// The English dictionary (common/proof/spell/data/en.dict.gz) is made from
// the SCOWL Hunspell dictionaries for American English and for British
// English with -ise and with -ize spellings, expanded to plain words by
// applying their affix rules (hunspell.go), and from a word-frequency list
// used to rank suggestions. Each download is checked against a SHA-256
// recorded here, so the same sources always give the same file. The
// sources' licences are in common/proof/spell/data/README.md. Two lists
// of our own add words SCOWL lacks: words-extra.txt, recent everyday
// words, and words-technical.txt, the words of engineering, computing,
// machine learning, physics, mathematics, business and finance.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"officelite/common/proof/spell"
)

// source is one pinned download.
type source struct {
	name   string // file name in the cache
	url    string
	sha256 string
}

const scowlRelease = "https://github.com/en-wl/wordlist/releases/download/rel-2026.02.25/"

var (
	scowlUS  = source{"hunspell-en_US-2026.02.25.zip", scowlRelease + "hunspell-en_US-2026.02.25.zip", "ac8e73310e951d88c52c2cf2ba54ceaca34f8486a81630ac8a75dc5f931179f9"}
	scowlIse = source{"hunspell-en_GB-ise-2026.02.25.zip", scowlRelease + "hunspell-en_GB-ise-2026.02.25.zip", "d6fbb91ae7824c52fb02f74d7bc2cd9092f130faec60f42326a59437fa7247a3"}
	scowlIze = source{"hunspell-en_GB-ize-2026.02.25.zip", scowlRelease + "hunspell-en_GB-ize-2026.02.25.zip", "c5bdd92fc1e21da7503939fe4139f36f28f01c18ac35e2fc90b526a1b7bfb099"}
	// The SymSpell frequency list: Google Books Ngram counts for the
	// words that are also in SCOWL.
	frequency = source{"frequency_dictionary_en_82_765.txt",
		"https://raw.githubusercontent.com/wolfgarbe/SymSpell/91fe939e9c1259813ee817e95239629c5badf8ec/SymSpell/frequency_dictionary_en_82_765.txt",
		"c604e1121e398ae7c7fbf777f11e0a0f2fa66eda932cb9fba1321466cf3acd7b"}
)

// extraWords is our own short list of words SCOWL lacks.
//
//go:embed words-extra.txt
var extraWords string

// technicalWords is our own list of technical words SCOWL lacks.
//
//go:embed words-technical.txt
var technicalWords string

// ourWord is one entry of our own lists and the variants of English that
// take each spelling of it.
type ourWord struct {
	text     string
	variants spell.Variant
}

// parseOurWords reads one of our word lists: a word per line, or an
// American and a British (-ise) spelling separated by a tab. The British
// -ize variant takes the American spelling when the two differ only in
// -ize against -ise (tokenize, tokenise), and the British one otherwise
// (analog, analogue). Text after a # (a comment line, or a note after
// the words) is skipped.
func parseOurWords(list string) ([]ourWord, error) {
	all := spell.US | spell.GBIse | spell.GBIze
	var out []ourWord
	for n, line := range strings.Split(list, "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		f := strings.Fields(line)
		switch {
		case len(f) == 0:
			continue
		case len(f) == 1:
			out = append(out, ourWord{f[0], all})
		case len(f) == 2 && f[0] == f[1]:
			return nil, fmt.Errorf("line %d: %q twice", n+1, f[0])
		case len(f) == 2:
			us, gb := ourWord{f[0], spell.US}, ourWord{f[1], spell.GBIse}
			if strings.ReplaceAll(us.text, "iz", "is") == gb.text {
				us.variants |= spell.GBIze // tokenize: -ize Britain spells it as America does
			} else {
				gb.variants |= spell.GBIze // analogue
			}
			out = append(out, us, gb)
		default:
			return nil, fmt.Errorf("line %d: %q: more than two words", n+1, strings.TrimSpace(line))
		}
	}
	return out, nil
}

func main() {
	log.SetFlags(0)
	cache := flag.String("cache", "", "directory for the downloads (default: the user cache directory)")
	out := flag.String("out", "", "file to write (default: the embedded file's place in the source tree)")
	ngramMode := flag.Bool("ngram", false, "build the prediction model instead of the dictionary (ngram.go)")
	heldOut := flag.String("heldout", "", "with -ngram: also write the texts kept out of the model to this file")
	shape := flag.String("shape", "", "with -ngram: what to keep, to try out sizes (see parseShape)")
	namesMode := flag.Bool("names", false, "build the names list instead of the dictionary (names.go)")
	minCount := flag.Int("min-count", minSurnameCount, "with -names: the fewest people a surname must have to be kept")
	nearRank := flag.Int("typo-rank", typoRank, "with -names: leave out surnames one typing mistake from a word of this frequency rank or more")
	flag.Parse()
	if *cache == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			log.Fatal(err)
		}
		*cache = filepath.Join(dir, "officelite-proofdata")
	}
	if err := os.MkdirAll(*cache, 0o755); err != nil {
		log.Fatal(err)
	}
	if *ngramMode {
		sh, err := parseShape(*shape)
		if err != nil {
			log.Fatalf("-shape: %v", err)
		}
		if *out == "" {
			*out = "common/proof/ngram/data/en.ngram.gz"
		}
		buildNgram(*cache, *out, *heldOut, sh)
		return
	}
	if *namesMode {
		if *out == "" {
			*out = "common/proof/spell/data/en.names.gz"
		}
		buildNames(*cache, *out, *minCount, *nearRank)
		return
	}
	if *out == "" {
		*out = "common/proof/spell/data/en.dict.gz"
	}

	// word → the variants that have it, and whether it is offered as a
	// suggestion.
	type entry struct {
		variants  spell.Variant
		noSuggest bool
		forms     spell.Forms
	}
	words := map[string]*entry{}
	for _, v := range []struct {
		src     source
		variant spell.Variant
	}{{scowlUS, spell.US}, {scowlIse, spell.GBIse}, {scowlIze, spell.GBIze}} {
		zip, err := fetch(*cache, v.src)
		if err != nil {
			log.Fatal(err)
		}
		list, err := expandHunspellZip(zip)
		if err != nil {
			log.Fatalf("%s: %v", v.src.name, err)
		}
		for _, w := range list {
			e := words[w.text]
			if e == nil {
				e = &entry{}
				words[w.text] = e
			}
			e.variants |= v.variant
			e.noSuggest = e.noSuggest || w.noSuggest
			e.forms |= w.forms
		}
		log.Printf("%s: %d words", v.src.name, len(list))
	}

	for _, l := range []struct{ name, list string }{{"words-extra.txt", extraWords}, {"words-technical.txt", technicalWords}} {
		ours, err := parseOurWords(l.list)
		if err != nil {
			log.Fatalf("%s: %v", l.name, err)
		}
		added := 0
		for _, w := range ours {
			e := words[w.text]
			if e == nil {
				e = &entry{}
				words[w.text] = e
				added++
			}
			e.variants |= w.variants
		}
		log.Printf("%s: %d words added", l.name, added)
	}

	freqData, err := fetch(*cache, frequency)
	if err != nil {
		log.Fatal(err)
	}
	freq := map[string]float64{}
	for _, line := range strings.Split(strings.TrimPrefix(string(freqData), "\ufeff"), "\n") {
		var w string
		var n float64
		if _, err := fmt.Sscan(line, &w, &n); err == nil {
			freq[w] = n
		}
	}

	keys := make([]string, 0, len(words))
	for w := range words {
		keys = append(keys, w)
	}
	sort.Strings(keys)
	var text bytes.Buffer
	fmt.Fprintf(&text, "%s\n", spell.DictHeader)
	ranked := 0
	for _, w := range keys {
		e := words[w]
		flags := byte(e.variants)
		if e.noSuggest {
			flags |= spell.FlagNoSuggest
		}
		// The list has lower-case words only; a capitalised word
		// (London) takes the count of its lower-case spelling.
		n := freq[strings.ToLower(w)]
		if n > 0 {
			ranked++
		}
		fmt.Fprintf(&text, "%s\t%c%c%02x\n", w, spell.EncodeFlags(flags), spell.EncodeRank(rank(n)), uint8(e.forms))
	}

	var gz bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	zw.ModTime = time.Time{} // no timestamp: the same input gives the same bytes
	zw.Write(text.Bytes())
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, gz.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("%s: %d words (%d with a frequency), %d bytes, %d compressed",
		*out, len(keys), ranked, text.Len(), gz.Len())
}

// rank maps a corpus count to 0..spell.MaxRank on a logarithmic scale: 0
// for a word the frequency list lacks, and one step per doubling above the
// list's smallest counts.
func rank(count float64) int {
	if count <= 0 {
		return 0
	}
	r := int(math.Log2(count)) - 11
	return min(max(r, 1), spell.MaxRank)
}

// fetch returns a source's bytes, from the cache or the network, after
// checking its SHA-256.
func fetch(cache string, s source) ([]byte, error) {
	path := filepath.Join(cache, s.name)
	data, err := os.ReadFile(path)
	if err != nil {
		log.Printf("downloading %s", s.url)
		resp, err := http.Get(s.url)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: %s", s.url, resp.Status)
		}
		if data, err = io.ReadAll(resp.Body); err != nil {
			return nil, err
		}
		if got := sum(data); got != s.sha256 {
			return nil, fmt.Errorf("%s: SHA-256 is %s, want %s", s.url, got, s.sha256)
		}
		return data, os.WriteFile(path, data, 0o644)
	}
	if got := sum(data); got != s.sha256 {
		return nil, fmt.Errorf("%s: SHA-256 is %s, want %s (delete the file to download it again)", path, got, s.sha256)
	}
	return data, nil
}

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
