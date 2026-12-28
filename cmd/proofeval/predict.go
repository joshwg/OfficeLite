// Measuring text prediction by typing a text, one key at a time, with
// the prediction on:
//
//	go run ./cmd/proofeval -predict -clean text.txt [-clean more.txt]
//	go run ./cmd/proofeval -predict -model m.ngram.gz -gate 0.6 -clean text.txt
//
// At every place in every paragraph it asks for a prediction as the
// window would. One that is what the text goes on to say is taken with
// one key; any other is typed past. It reports the keys saved, how many
// predictions were shown and how many of them were right: a prediction
// that stays the same while it is typed into counts once. Text the model
// was built from flatters it: use text it has not seen (cmd/proofdata
// -ngram -heldout writes some).

package main

import (
	"compress/gzip"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"officelite/common/proof/ngram"
	"officelite/common/proof/spell"
)

// Prediction is the result of typing one file.
type Prediction struct {
	File   string  `json:"file"`
	Chars  int     `json:"chars"`
	Words  int     `json:"words"`
	Keys   int     `json:"keys"`
	Shown  int     `json:"shown"`
	Right  int     `json:"right"`
	Saved  float64 `json:"saved_percent"`
	Micros float64 `json:"microseconds_per_key"`
	// ByTyped is Shown and Right by how many letters of the word had
	// been typed when the prediction came: 0, 1, 2, and 3 or more.
	ByTyped  [4][2]int `json:"by_letters_typed"`
	examples []string
}

func scorePredictions(modelFile string, variant spell.Variant, opt ngram.Options, files []string, limit, show int) []Prediction {
	before := heapMB()
	start := time.Now()
	var m *ngram.Model
	var err error
	if modelFile == "" {
		m, err = ngram.English()
	} else {
		var f *os.File
		if f, err = os.Open(modelFile); err == nil {
			var zr *gzip.Reader
			if zr, err = gzip.NewReader(f); err == nil {
				m, err = ngram.Read(zr)
			}
			f.Close()
		}
	}
	if err != nil {
		log.Fatal(err)
	}
	// As the windows do: only the words of the language's spelling.
	if opt.Allowed == nil && variant != 0 {
		sp, err := spell.New(variant, nil)
		if err != nil {
			log.Fatal(err)
		}
		opt.Allowed = m.Allowed(sp.Correct)
	}
	runs := m.Runs()
	fmt.Printf("model: %d words, runs %v; load %.0f ms, heap %.1f MB\n", m.Words(), runs, ms(time.Since(start)), heapMB()-before)
	var out []Prediction
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			log.Fatal(err)
		}
		p := Prediction{File: filepath.Base(file)}
		calls := 0
		began := time.Now()
		for _, para := range strings.Split(string(data), "\n") {
			para = strings.TrimSpace(para)
			if para == "" || !utf8.ValidString(para) {
				continue
			}
			if limit > 0 && p.Chars > limit {
				break
			}
			p.Chars += utf8.RuneCountInString(para)
			p.Words += len(strings.Fields(para))
			last := "" // the paragraph as the prediction now showing would make it
			for pos := 0; pos < len(para); {
				s := m.Predict(para[:pos], opt)
				calls++
				if s != "" {
					whole := para[:pos] + s
					if whole != last {
						p.Shown++
						last = whole
						typed := 0
						for i := pos; i > 0 && typed < 3; typed++ {
							r, size := utf8.DecodeLastRuneInString(para[:i])
							if !unicode.IsLetter(r) {
								break
							}
							i -= size
						}
						p.ByTyped[typed][0]++
						r, _ := utf8.DecodeRuneInString(para[min(len(whole), len(para)):])
						if strings.HasPrefix(para, whole) && !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '’' {
							p.Right++
							p.ByTyped[typed][1]++
							p.Keys++
							pos = len(whole)
							continue
						}
						if len(p.examples) < show {
							a := max(0, pos-40)
							for !utf8.RuneStart(para[a]) {
								a++
							}
							b := min(len(para), pos+len(s)+12)
							for b < len(para) && !utf8.RuneStart(para[b]) {
								b++
							}
							p.examples = append(p.examples, fmt.Sprintf("%s[[%s]]  text: %q", para[a:pos], s, para[pos:b]))
						}
					}
				} else {
					last = ""
				}
				_, size := utf8.DecodeRuneInString(para[pos:])
				pos += size
				p.Keys++
			}
		}
		p.Saved = 100 * (1 - float64(p.Keys)/float64(max(p.Chars, 1)))
		p.Micros = float64(time.Since(began).Microseconds()) / float64(max(calls, 1))
		fmt.Printf("%s: %d words; keys saved %.2f%%; shown %d (%.1f per 100 words), right %d (%.0f%%); %.1f µs a key\n",
			p.File, p.Words, p.Saved, p.Shown, 100*float64(p.Shown)/float64(max(p.Words, 1)), p.Right,
			100*float64(p.Right)/float64(max(p.Shown, 1)), p.Micros)
		fmt.Printf("      by letters typed:")
		for n, c := range p.ByTyped {
			fmt.Printf("  %d%s: %d of %d (%.0f%%)", n, map[bool]string{true: "+"}[n == 3], c[1], c[0], 100*float64(c[1])/float64(max(c[0], 1)))
		}
		fmt.Println()
		for _, e := range p.examples {
			fmt.Printf("      %s\n", e)
		}
		out = append(out, p)
	}
	return out
}
