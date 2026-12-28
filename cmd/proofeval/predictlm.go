// Measuring text prediction by a language model (package lmpredict, a
// spike, 2026-12). Two steps, because the model is slow and the gate is
// what is being chosen:
//
//	go run ./cmd/proofeval -predict-lm PACKDIR -lm-out guesses.jsonl -limit 12000 -clean a.txt -clean b.txt
//	go run ./cmd/proofeval -predict-sim guesses.jsonl
//
// The first asks the model at every place of every paragraph (the
// paragraph before is given as context, as a window would) and writes
// its guesses with their confidence and how long each took. The second
// types each text as scorePredictions does, for a grid of gates, fewest
// characters and most words, from the guesses written: the same counts,
// so the numbers compare with the n-gram's (run -predict with the same
// -limit on the same files).

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	lmengine "officelite/common/proof/engine"
	"officelite/common/proof/llm"
	"officelite/common/proof/lmpredict"
	"officelite/common/proof/spell"
)

// lmRecord is one place in one paragraph: the guesses and how long they
// took. Para is the paragraph's text (on its first place only).
type lmRecord struct {
	File   string            `json:"f"`
	Para   int               `json:"p"`
	Pos    int               `json:"pos"`
	Text   string            `json:"text,omitempty"`
	G      []lmpredict.Guess `json:"g,omitempty"`
	Micros int64             `json:"us"`
	Fed    bool              `json:"fed,omitempty"` // the call decoded new text (a word was finished)
}

// textParas gives a file's paragraphs as scorePredictions types them.
func textParas(file string, limit int) []string {
	data, err := os.ReadFile(file)
	if err != nil {
		log.Fatal(err)
	}
	var out []string
	chars := 0
	for _, para := range strings.Split(string(data), "\n") {
		para = strings.TrimSpace(para)
		if para == "" || !utf8.ValidString(para) {
			continue
		}
		if limit > 0 && chars > limit {
			break
		}
		chars += utf8.RuneCountInString(para)
		out = append(out, para)
	}
	return out
}

func dumpLMGuesses(packDir, libDir string, gpuLayers, threads int, variant spell.Variant, files []string, limit int, outFile string, useState bool, every int, floor float64) {
	if libDir == "" {
		libDir = filepath.Join(packDir, llm.LibDir)
	}
	t0 := time.Now()
	s, err := lmengine.LoadStream(libDir, filepath.Join(packDir, llm.ModelFile), threads, gpuLayers)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	s.UseState = useState
	fmt.Printf("model loaded in %v (%d threads, %d GPU layers)\n", time.Since(t0).Round(time.Millisecond), threads, gpuLayers)
	// The spike's settings, to see every gate up to three words: the
	// app asks for one word at its own gate (common/proof/predictlm.go).
	p := &lmpredict.Predictor{S: s, MaxWords: 3, MaxTok: 12, Floor: floor}
	if variant != 0 {
		sp, err := spell.New(variant, nil)
		if err != nil {
			log.Fatal(err)
		}
		p.Correct = sp.Correct
	}
	f, err := os.Create(outFile)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()
	enc := json.NewEncoder(w)
	for _, file := range files {
		name := filepath.Base(file)
		paras := textParas(file, limit)
		var us []int64
		began := time.Now()
		for pi, para := range paras {
			ctx := ""
			if pi > 0 {
				ctx = paras[pi-1]
				if len(ctx) > 600 {
					ctx = ctx[len(ctx)-600:]
					for !utf8.RuneStart(ctx[0]) {
						ctx = ctx[1:]
					}
				}
				ctx += "\n"
			}
			n := 0
			for pos := 0; pos <= len(para); {
				if every > 1 && n%every != 0 {
					n++
					_, size := utf8.DecodeRuneInString(para[pos:])
					if size == 0 {
						break
					}
					pos += size
					continue
				}
				n++
				t := time.Now()
				g, err := p.Predict(ctx + para[:pos])
				if err != nil {
					log.Fatalf("%s paragraph %d at %d: %v", name, pi, pos, err)
				}
				d := time.Since(t).Microseconds()
				us = append(us, d)
				rec := lmRecord{File: name, Para: pi, Pos: pos, G: g, Micros: d, Fed: pos > 0 && !wordRuneBefore(para, pos)}
				if pos == 0 {
					rec.Text = para
				}
				if err := enc.Encode(rec); err != nil {
					log.Fatal(err)
				}
				if pos == len(para) {
					break
				}
				_, size := utf8.DecodeRuneInString(para[pos:])
				pos += size
			}
		}
		sort.Slice(us, func(i, j int) bool { return us[i] < us[j] })
		fmt.Printf("%s: %d paragraphs, %d calls in %v; ms a call: median %.1f, 90%% %.1f, 99%% %.1f\n", name, len(paras), len(us),
			time.Since(began).Round(time.Second), float64(us[len(us)/2])/1000, float64(us[len(us)*9/10])/1000, float64(us[len(us)*99/100])/1000)
		w.Flush()
	}
}

// wordRuneBefore says whether the rune before pos is a word's.
func wordRuneBefore(s string, pos int) bool {
	r, _ := utf8.DecodeLastRuneInString(s[:pos])
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' || r == '’'
}

// simulateLM types the texts from the guesses for a grid of settings.
func simulateLM(file string) {
	f, err := os.Open(file)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	type key struct {
		file      string
		para, pos int
	}
	guesses := map[key][]lmpredict.Guess{}
	texts := map[string][]string{}
	var order []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var r lmRecord
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			log.Fatal(err)
		}
		if _, ok := texts[r.File]; !ok {
			order = append(order, r.File)
		}
		if r.Pos == 0 {
			for len(texts[r.File]) <= r.Para {
				texts[r.File] = append(texts[r.File], "")
			}
			texts[r.File][r.Para] = r.Text
		}
		guesses[key{r.File, r.Para, r.Pos}] = r.G
	}
	if err := sc.Err(); err != nil {
		log.Fatal(err)
	}
	// tab: taking a guess also takes the space after it, as WordLite's
	// Tab puts one there (a mark typed next takes its place, so where the
	// text has a mark there it costs no key either way).
	fmt.Printf("%-22s %3s %5s %5s %5s | %7s %8s %6s | %s\n", "text", "tab", "gate", "chars", "words", "saved%", "shown/100", "right%", "right by letters typed 0/1/2/3+")
	for _, name := range order {
		for _, tab := range []bool{false, true} {
			for _, maxWords := range []int{1, 3} {
				for _, minChars := range []int{1, 2, 3} {
					for _, gate := range []float64{0.05, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9} {
						var p Prediction
						for pi, para := range texts[name] {
							p.Chars += utf8.RuneCountInString(para)
							p.Words += len(strings.Fields(para))
							last := ""
							for pos := 0; pos < len(para); {
								s := ""
								for _, g := range guesses[key{name, pi, pos}] {
									if len(strings.Fields(g.Text)) > maxWords {
										break
									}
									if g.Conf >= gate && utf8.RuneCountInString(g.Text) >= minChars {
										s = g.Text
									}
								}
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
											if tab && pos < len(para) && para[pos] == ' ' {
												pos++
											}
											continue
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
						by := ""
						for _, c := range p.ByTyped {
							by += fmt.Sprintf(" %d/%d", c[1], c[0])
						}
						fmt.Printf("%-22s %3s %5.2f %5d %5d | %7.2f %8.1f %6.0f |%s\n", name, map[bool]string{true: "yes", false: "no"}[tab], gate, minChars, maxWords, p.Saved,
							100*float64(p.Shown)/float64(max(p.Words, 1)), 100*float64(p.Right)/float64(max(p.Shown, 1)), by)
					}
				}
			}
		}
	}
}
