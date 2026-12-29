// Command proofeval measures the proofing engine: how well it corrects
// known misspellings, how often it marks correct words, and how fast it
// is. Run it before and after any change to common/proof and compare:
//
//	go run ./cmd/proofeval -fetch          # download the test sets (once)
//	go run ./cmd/proofeval                 # print the scores
//	go run ./cmd/proofeval -json new.json  # and save them
//	go run ./cmd/proofeval -clean book.txt # false marks on clean text
//	go run ./cmd/proofeval -aspell         # the same sets through aspell
//	go run ./cmd/proofeval -sample 10      # a tenth of each set, quickly
//
// The misspelling lists are Roger Mitton's collection at Birkbeck: the
// Birkbeck corpus (mostly handwritten, many of them far from the word),
// Holbrook (schoolchildren's writing), the list aspell is tested with
// (typing errors), and Wikipedia's list of common misspellings. Their
// licences allow research use but not redistribution, so they are
// downloaded into the user's cache directory and never added to the
// repository.
//
// For each list it reports, over every misspelling whose correction is in
// our dictionary:
//
//	flagged  the misspelling is marked (the rest are words themselves:
//	         "there" for "their" can't be caught one word at a time)
//	top 1    the first suggestion is the correction
//	top 5    one of the first five is
//	any      one of the suggestions is
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"officelite/common/proof"
	"officelite/common/proof/grammar"
	"officelite/common/proof/ngram"
	"officelite/common/proof/spell"
	"officelite/common/proof/text"
)

// sets are the misspelling lists, by file name on Roger Mitton's page.
var sets = []struct{ name, file string }{
	{"aspell", "aspell.dat"},
	{"wikipedia", "wikipedia.dat"},
	{"birkbeck", "missp.dat"},
	{"holbrook", "holbrook-missp.dat"},
}

const setsURL = "https://www.dcs.bbk.ac.uk/~ROGER/"

// Score is the result for one misspelling list.
type Score struct {
	Set        string  `json:"set"`
	Pairs      int     `json:"pairs"`       // misspelling/correction pairs in the list
	Usable     int     `json:"usable"`      // those whose correction our dictionary has
	Flagged    float64 `json:"flagged_pct"` // of usable
	Top1       float64 `json:"top1_pct"`    // of usable
	Top5       float64 `json:"top5_pct"`
	Any        float64 `json:"any_pct"`
	SuggestP50 float64 `json:"suggest_ms_p50"`
	SuggestP90 float64 `json:"suggest_ms_p90"`
}

// Clean is the result for one file of correct text.
type Clean struct {
	File      string   `json:"file"`
	Words     int      `json:"words"`
	Flagged   int      `json:"flagged"`
	Per1000   float64  `json:"flagged_per_1000_words"`
	WordsPerS float64  `json:"words_per_second"`
	Commonest []string `json:"commonest_flagged"`
}

// Report is everything one run measured.
type Report struct {
	Engine     string         `json:"engine"`
	Lang       string         `json:"lang"`
	LoadMS     float64        `json:"load_ms"`
	HeapMB     float64        `json:"heap_mb"`
	Scores     []Score        `json:"scores"`
	Clean      []Clean        `json:"clean,omitempty"`
	Tagger     *TaggerScore   `json:"tagger,omitempty"`
	Grammar    []GrammarClean `json:"grammar,omitempty"`
	Prediction []Prediction   `json:"prediction,omitempty"`
	GoOS       string         `json:"goos"`
	GoArch     string         `json:"goarch"`
	Version    string         `json:"go_version"`
}

// engine is what is being measured: ours, or aspell for comparison.
type engine interface {
	correct(word string) bool
	suggest(word string) []string
}

func main() {
	log.SetFlags(0)
	dir := flag.String("data", "", "directory of the test sets (default: the user cache directory)")
	fetch := flag.Bool("fetch", false, "download the test sets and exit")
	lang := flag.String("lang", string(proof.EnglishUS), "language to check")
	jsonOut := flag.String("json", "", "also write the report to this file")
	useAspell := flag.Bool("aspell", false, "measure the aspell command instead, for comparison")
	misses := flag.Int("misses", 0, "print this many misspellings per set whose correction was not first")
	only := flag.String("sets", "", "comma-separated sets to run (default: all)")
	sample := flag.Int("sample", 1, "use every Nth pair of each set, for a quick run")
	tagger := flag.Bool("tagger", false, "score the part-of-speech tagger instead (tagger.go)")
	part := flag.String("treebank", "dev", "part of the treebank to score the tagger on: dev or test")
	grammarMode := flag.Bool("grammar", false, "count what the grammar rules mark in the -clean files instead (grammar.go)")
	gecSrc := flag.String("src", "", "with -grammar: a file of sentences with mistakes, one a line, to correct and compare with the -ref files")
	dumpFile := flag.String("dump", "", "with -grammar: write every text checked to this file, one JSON string a line (for a model to read)")
	editsFile := flag.String("edits", "", "with -grammar: score a model's corrections from this file instead of the rules (external.go)")
	withRules := flag.Bool("with-rules", false, "with -edits: the rules' marks too, a rule winning where both mark the same characters")
	issuesOut := flag.String("issues-out", "", "with -grammar: write the marks scored to this file, in the -edits form")
	minProb := flag.Float64("min-prob", 0, "with -edits: leave out corrections the model is less sure of than this")
	modelThreads := flag.Int("model-threads", 4, "with -llm: CPU threads")
	llmDir := flag.String("llm", "", "with -grammar: the language model pack in this folder, run by the program's own engine (build with -tags llama), as -edits")
	llmLib := flag.String("llm-lib", "", "with -llm: the llama.cpp folder to load (default the pack's lib)")
	gpuLayers := flag.Int("gpu-layers", 0, "with -llm: model layers to put on the GPU (a GPU build of llama.cpp in -llm-lib)")
	allEdits := flag.String("model-edits-out", "", "with -llm: write every edit of every text, any kind, with its confidence, in the -edits form")
	goodFile := flag.String("good", "", "with -grammar: a file of correct sentences, one a line (rule@@sentence and rule!!sentence allowed), none of which should be marked")
	capitalize := flag.Bool("capitalize", false, "give each misspelling and its correction a capital first letter, as at the start of a sentence (names are correct only so)")
	flagOnly := flag.Bool("flag-only", false, "count only what is marked, without asking for suggestions (quicker)")
	nameBand := flag.Int("name-band", 0, "count only the surnames of the names list had by at least 100·2^N people (spell.MinSurnameBand)")
	predict := flag.Bool("predict", false, "measure text prediction on the -clean files instead (predict.go)")
	modelFile := flag.String("model", "", "with -predict: a model file to measure in place of the embedded one")
	gate := flag.Float64("gate", 0, "with -predict: the gate (default: the windows' own)")
	maxWords := flag.Int("words", 0, "with -predict: the most words a prediction runs to (default: the windows' own)")
	minChars := flag.Int("chars", 0, "with -predict: the fewest characters a prediction may offer (default: the windows' own)")
	limit := flag.Int("limit", 400_000, "with -predict: type about this many characters of each file (0: all)")
	predictLM := flag.String("predict-lm", "", "measure prediction by the language model pack in this folder: write its guesses to -lm-out (predictlm.go)")
	lmOut := flag.String("lm-out", "lm-guesses.jsonl", "with -predict-lm: the file of guesses")
	lmState := flag.Bool("lm-state", false, "with -predict-lm: save and restore the state in place of a second sequence")
	lmEvery := flag.Int("lm-every", 1, "with -predict-lm: ask at every nth place only (to time)")
	lmFloor := flag.Float64("lm-floor", 0.05, "with -predict-lm: the lowest confidence a guess is kept at")
	predictSim := flag.String("predict-sim", "", "type the texts from a -predict-lm file of guesses for a grid of settings")
	var refs []string
	flag.Func("ref", "with -src: a file of the same sentences corrected by a person (may repeat)", func(s string) error {
		refs = append(refs, s)
		return nil
	})
	var clean []string
	flag.Func("clean", "a file of correct text to count false marks in (may repeat)", func(s string) error {
		clean = append(clean, s)
		return nil
	})
	flag.Parse()
	spell.MinSurnameBand = *nameBand
	if *dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			log.Fatal(err)
		}
		*dir = filepath.Join(cache, "officelite-proofeval")
	}
	if *fetch {
		if err := download(*dir); err != nil {
			log.Fatal(err)
		}
		return
	}

	rep := Report{Engine: "officelite", Lang: *lang, GoOS: runtime.GOOS, GoArch: runtime.GOARCH, Version: runtime.Version()}
	variantOf := map[string]spell.Variant{"en-US": spell.US, "en-GB": spell.GBIse, "en-GB-oxendict": spell.GBIze}
	if *predictLM != "" {
		dumpLMGuesses(*predictLM, *llmLib, *gpuLayers, *modelThreads, variantOf[*lang], clean, *limit, *lmOut, *lmState, *lmEvery, *lmFloor)
		return
	}
	if *predictSim != "" {
		simulateLM(*predictSim)
		return
	}
	if *predict {
		rep.Prediction = scorePredictions(*modelFile, map[string]spell.Variant{"en-US": spell.US, "en-GB": spell.GBIse, "en-GB-oxendict": spell.GBIze}[*lang], ngram.Options{Gate: *gate, MaxWords: *maxWords, MinChars: *minChars}, clean, *limit, *misses)
		if *jsonOut != "" {
			data, _ := json.MarshalIndent(rep, "", "  ")
			if err := os.WriteFile(*jsonOut, append(data, '\n'), 0o644); err != nil {
				log.Fatal(err)
			}
		}
		return
	}
	if *grammarMode {
		rules, err := grammar.New(nil)
		if err != nil {
			log.Fatal(err)
		}
		var c checker = rules
		if *llmDir != "" {
			var with checker
			if *withRules {
				with = rules
			}
			x := loadLLM(*llmDir, *llmLib, *modelThreads, *gpuLayers, with)
			if *allEdits != "" {
				f, err := os.Create(*allEdits)
				if err != nil {
					log.Fatal(err)
				}
				x.allOut = bufio.NewWriter(f)
				defer func() { x.allOut.Flush(); f.Close() }()
			}
			c = x
		}
		if *editsFile != "" {
			var with checker
			if *withRules {
				with = rules
			}
			x := loadExternal(*editsFile, *minProb, with)
			defer func() {
				if x.unseen > 0 {
					log.Printf("%d texts were not in %s", x.unseen, *editsFile)
				}
			}()
			c = x
		}
		if *issuesOut != "" {
			f, err := os.Create(*issuesOut)
			if err != nil {
				log.Fatal(err)
			}
			r := &recorder{c: c, w: bufio.NewWriter(f), seen: map[string]bool{}}
			defer func() { r.w.Flush(); f.Close() }()
			c = r
		}
		if *dumpFile != "" {
			f, err := os.Create(*dumpFile)
			if err != nil {
				log.Fatal(err)
			}
			d := &dumper{c: c, w: bufio.NewWriter(f), seen: map[string]bool{}}
			defer func() { d.w.Flush(); f.Close() }()
			c = d
		}
		if *gecSrc != "" {
			scoreCorrections(c, *gecSrc, refs, *misses)
			return
		}
		if *goodFile != "" {
			scoreGood(c, *goodFile, *misses)
			return
		}
		rep.Grammar = scoreGrammar(c, clean, *misses)
		if *jsonOut != "" {
			data, _ := json.MarshalIndent(rep, "", "  ")
			if err := os.WriteFile(*jsonOut, append(data, '\n'), 0o644); err != nil {
				log.Fatal(err)
			}
		}
		return
	}
	if *tagger {
		if treebankFiles[*part] == "" {
			log.Fatalf("no part %q of the treebank", *part)
		}
		sc := scoreTagger(*dir, *part, max(*misses, 12))
		printTagger(sc)
		rep.Tagger = &sc
		if *jsonOut != "" {
			data, _ := json.MarshalIndent(rep, "", "  ")
			if err := os.WriteFile(*jsonOut, append(data, '\n'), 0o644); err != nil {
				log.Fatal(err)
			}
		}
		return
	}
	var eng engine
	before := heapMB()
	start := time.Now()
	opts := proof.DefaultOptions()
	opts.Lang = proof.Lang(*lang)
	opts.Grammar = false // this part measures spelling; -grammar measures the rules
	checker, err := proof.NewChecker(opts, nil)
	if err != nil {
		log.Fatal(err)
	}
	ours := ourEngine{checker}
	ours.suggest("warmup") // builds the by-length index
	rep.LoadMS = ms(time.Since(start))
	rep.HeapMB = heapMB() - before
	eng = ours
	if *useAspell {
		rep.Engine = "aspell"
		eng = aspell{lang: strings.ReplaceAll(*lang, "-", "_")}
	}

	fmt.Printf("engine %s, %s: load %.0f ms, heap %.1f MB\n\n", rep.Engine, rep.Lang, rep.LoadMS, rep.HeapMB)
	fmt.Printf("%-10s %6s %6s %8s %6s %6s %6s %9s %9s\n", "set", "pairs", "usable", "flagged", "top 1", "top 5", "any", "p50 ms", "p90 ms")
	for _, set := range sets {
		if *only != "" && !slices.Contains(strings.Split(*only, ","), set.name) {
			continue
		}
		pairs, err := readPairs(filepath.Join(*dir, set.file))
		if err != nil {
			log.Printf("%s: %v (run with -fetch first)", set.name, err)
			continue
		}
		if *sample > 1 {
			var some []pair
			for i := 0; i < len(pairs); i += *sample {
				some = append(some, pairs[i])
			}
			pairs = some
		}
		if *capitalize {
			for i := range pairs {
				pairs[i].wrong, pairs[i].right = capitalized(pairs[i].wrong), capitalized(pairs[i].right)
			}
		}
		if *flagOnly {
			eng = flagOnlyEngine{eng}
		}
		sc := score(set.name, pairs, eng, ours, *misses)
		rep.Scores = append(rep.Scores, sc)
		fmt.Printf("%-10s %6d %6d %7.1f%% %5.1f%% %5.1f%% %5.1f%% %9.2f %9.2f\n",
			sc.Set, sc.Pairs, sc.Usable, sc.Flagged, sc.Top1, sc.Top5, sc.Any, sc.SuggestP50, sc.SuggestP90)
	}
	for _, file := range clean {
		c, err := cleanText(file, checker)
		if err != nil {
			log.Print(err)
			continue
		}
		rep.Clean = append(rep.Clean, c)
		fmt.Printf("\n%s: %d words, %d marked (%.2f per 1,000), %.0f words/s\n  most marked: %s\n",
			c.File, c.Words, c.Flagged, c.Per1000, c.WordsPerS, strings.Join(c.Commonest, " "))
	}
	if *jsonOut != "" {
		data, _ := json.MarshalIndent(rep, "", "  ")
		if err := os.WriteFile(*jsonOut, append(data, '\n'), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

type pair struct{ wrong, right string }

// readPairs reads a list in Mitton's format: a correct word on a line
// starting with $, then its misspellings, one per line. A _
// stands for a space (a_lot).
func readPairs(path string) ([]pair, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var pairs []pair
	var right string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		// Holbrook's lines carry a count after the misspelling.
		line = strings.Fields(line)[0]
		line = strings.ReplaceAll(line, "_", " ")
		if w, ok := strings.CutPrefix(line, "$"); ok {
			right = w
		} else if right != "" && line != right {
			pairs = append(pairs, pair{line, right})
		}
	}
	return pairs, sc.Err()
}

func score(name string, pairs []pair, eng engine, dict ourEngine, misses int) Score {
	sc := Score{Set: name, Pairs: len(pairs)}
	var flagged, top1, top5, any int
	var times []time.Duration
	for _, p := range pairs {
		// Only corrections our own dictionary has: the others measure
		// the word list, not the engine, and the same pairs are used
		// for every engine so the numbers compare.
		if strings.Contains(p.wrong, " ") || !dict.correctPhrase(p.right) {
			continue
		}
		sc.Usable++
		if eng.correct(p.wrong) {
			continue
		}
		flagged++
		start := time.Now()
		list := eng.suggest(p.wrong)
		times = append(times, time.Since(start))
		i := slices.IndexFunc(list, func(s string) bool { return strings.EqualFold(s, p.right) })
		if i == 0 {
			top1++
		} else if misses > 0 {
			misses--
			fmt.Printf("    %s: want %s, got %v\n", p.wrong, p.right, list)
		}
		if i >= 0 && i < 5 {
			top5++
		}
		if i >= 0 {
			any++
		}
	}
	pct := func(n int) float64 { return 100 * float64(n) / float64(max(sc.Usable, 1)) }
	sc.Flagged, sc.Top1, sc.Top5, sc.Any = pct(flagged), pct(top1), pct(top5), pct(any)
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	if len(times) > 0 {
		sc.SuggestP50 = ms(times[len(times)/2])
		sc.SuggestP90 = ms(times[len(times)*9/10])
	}
	return sc
}

// cleanText counts the words marked in a file of correct text.
func cleanText(file string, c *proof.Checker) (Clean, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return Clean{}, err
	}
	out := Clean{File: filepath.Base(file)}
	counts := map[string]int{}
	start := time.Now()
	for _, para := range strings.Split(string(data), "\n") {
		out.Words += len(text.Words(para))
		for _, is := range c.Check(para) {
			out.Flagged++
			counts[is.Word]++
		}
	}
	// Check ran the tokeniser a second time; close enough for a rate.
	out.WordsPerS = float64(out.Words) / time.Since(start).Seconds()
	out.Per1000 = 1000 * float64(out.Flagged) / float64(max(out.Words, 1))
	words := make([]string, 0, len(counts))
	for w := range counts {
		words = append(words, w)
	}
	sort.Slice(words, func(i, j int) bool {
		if counts[words[i]] != counts[words[j]] {
			return counts[words[i]] > counts[words[j]]
		}
		return words[i] < words[j]
	})
	for _, w := range words[:min(len(words), 40)] {
		out.Commonest = append(out.Commonest, fmt.Sprintf("%s(%d)", w, counts[w]))
	}
	return out, nil
}

type ourEngine struct{ c *proof.Checker }

func (e ourEngine) correct(word string) bool     { return len(e.c.Check(word)) == 0 }
func (e ourEngine) suggest(word string) []string { return e.c.Suggest(word) }

// correctPhrase reports whether every word of a correction is in the
// dictionary.
func (e ourEngine) correctPhrase(s string) bool { return len(e.c.Check(s)) == 0 }

// aspell runs the aspell command once per word. It is slow (a process per
// word) and its times are not comparable; its scores are.
type aspell struct{ lang string }

func (a aspell) run(word string) (ok bool, list []string) {
	cmd := exec.Command("aspell", "-a", "--lang="+a.lang, "--sug-mode=normal")
	cmd.Stdin = strings.NewReader(word + "\n")
	out, err := cmd.Output()
	if err != nil {
		log.Fatalf("aspell: %v", err)
	}
	for _, line := range bytes.Split(out, []byte("\n")) {
		switch {
		case len(line) == 0 || line[0] == '@':
		case line[0] == '*' || line[0] == '+' || line[0] == '-':
			return true, nil
		case line[0] == '#':
			return false, nil
		case line[0] == '&':
			_, after, _ := strings.Cut(string(line), ": ")
			return false, strings.Split(after, ", ")
		}
	}
	return true, nil
}

func (a aspell) correct(word string) bool { ok, _ := a.run(word); return ok }
func (a aspell) suggest(word string) []string {
	_, list := a.run(word)
	return list[:min(len(list), 8)]
}

func download(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, set := range sets {
		resp, err := http.Get(setsURL + set.file)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("%s: %s", setsURL+set.file, resp.Status)
		}
		path := filepath.Join(dir, set.file)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
		log.Printf("%s (%d bytes)", path, len(data))
	}
	for _, file := range treebankFiles {
		resp, err := http.Get(treebankURL + file)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("%s: %s", treebankURL+file, resp.Status)
		}
		path := filepath.Join(dir, file)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
		log.Printf("%s (%d bytes)", path, len(data))
	}
	return nil
}

func heapMB() float64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapAlloc) / (1 << 20)
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// capitalized gives a word a capital first letter (-capitalize).
func capitalized(w string) string {
	r, n := utf8.DecodeRuneInString(w)
	return string(unicode.ToUpper(r)) + w[n:]
}

// flagOnlyEngine is an engine that suggests nothing (-flag-only).
type flagOnlyEngine struct{ engine }

func (flagOnlyEngine) suggest(string) []string { return nil }
