// Scoring the part-of-speech tagger and its tokeniser on a treebank:
//
//	go run ./cmd/proofeval -fetch                 # also downloads the treebank
//	go run ./cmd/proofeval -tagger                # the development part
//	go run ./cmd/proofeval -tagger -treebank test # the test part
//
// The treebank is Universal Dependencies English-EWT (CC BY-SA 4.0); it
// is downloaded to the user's cache directory, only to be measured
// against, and nothing made from it is in the repository.
// It reports:
//
//	accuracy     tokens given the right tag, with the treebank's own tokens
//	unknown      the same, for words the treebank's training part does not
//	             have (the rarer words)
//	sentences    sentences with every tag right
//	tokens       how well our tokeniser's tokens match the treebank's, from
//	             the sentences' text (F1 of token boundaries)
//	end to end   tokens we cut as the treebank does and tag right, over the
//	             treebank's tokens: what a rule sees for real text

package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"officelite/common/proof/tag"
)

const treebankURL = "https://raw.githubusercontent.com/UniversalDependencies/UD_English-EWT/r2.19/"

var treebankFiles = map[string]string{
	"train": "en_ewt-ud-train.conllu",
	"dev":   "en_ewt-ud-dev.conllu",
	"test":  "en_ewt-ud-test.conllu",
}

// TaggerScore is the tagger's result on one part of the treebank.
type TaggerScore struct {
	Part       string   `json:"part"`
	Sentences  int      `json:"sentences"`
	Tokens     int      `json:"tokens"`
	Accuracy   float64  `json:"accuracy_pct"`
	Unknown    float64  `json:"unknown_word_accuracy_pct"`
	UnknownN   int      `json:"unknown_words"`
	WholeSent  float64  `json:"whole_sentence_pct"`
	TokenF1    float64  `json:"tokenizer_f1_pct"`
	EndToEnd   float64  `json:"end_to_end_pct"`
	TokensPerS float64  `json:"tokens_per_second"`
	LoadMS     float64  `json:"load_ms"`
	HeapMB     float64  `json:"heap_mb"`
	Confusions []string `json:"commonest_confusions"`
}

func readTreebank(dir, part string) []treeSentence {
	f, err := os.Open(filepath.Join(dir, treebankFiles[part]))
	if err != nil {
		log.Fatalf("%v (run with -fetch first)", err)
	}
	defer f.Close()
	s, err := readCoNLLU(f)
	if err != nil {
		log.Fatal(err)
	}
	return s
}

func scoreTagger(dir, part string, show int) TaggerScore {
	before := heapMB()
	start := time.Now()
	m, err := tag.English()
	if err != nil {
		log.Fatal(err)
	}
	sc := TaggerScore{Part: part, LoadMS: ms(time.Since(start)), HeapMB: heapMB() - before}

	seen := map[string]bool{}
	for _, s := range readTreebank(dir, "train") {
		for _, w := range s.Words {
			seen[strings.ToLower(w.Word)] = true
		}
	}
	sentences := readTreebank(dir, part)
	sc.Sentences = len(sentences)
	var right, unknownRight, whole, same, ours, e2e int
	confused := map[string]int{}
	var tagging time.Duration
	for _, s := range sentences {
		// With the treebank's tokens.
		toks := make([]tag.Token, len(s.Words))
		for i, w := range s.Words {
			toks[i].Text = w.Word
		}
		t0 := time.Now()
		m.Tag(toks)
		tagging += time.Since(t0)
		all := true
		for i, w := range s.Words {
			sc.Tokens++
			got := m.Name(toks[i].Tag)
			unknown := !seen[strings.ToLower(w.Word)]
			if unknown {
				sc.UnknownN++
			}
			if got == w.Tag {
				right++
				if unknown {
					unknownRight++
				}
			} else {
				all = false
				confused[w.Tag+" as "+got]++
			}
		}
		if all {
			whole++
		}

		// From the text, with our tokeniser: a token counts when it
		// covers the same characters as one of the treebank's.
		if s.Text == "" {
			continue
		}
		gold := map[[2]int]string{}
		runes := []rune(s.Text)
		pos := 0
		for _, w := range s.Words {
			wr := []rune(w.Word)
			for pos < len(runes) && !hasPrefix(runes[pos:], wr) {
				pos++
			}
			gold[[2]int{pos, pos + len(wr)}] = w.Tag
			pos += len(wr)
		}
		mine := tag.Tokens(s.Text)
		for _, sent := range tag.Sentences(mine) {
			m.Tag(sent)
		}
		ours += len(mine)
		for _, t := range mine {
			if g, ok := gold[[2]int{t.Start, t.End}]; ok {
				same++
				if g == m.Name(t.Tag) {
					e2e++
				}
			}
		}
	}
	pct := func(n, of int) float64 { return 100 * float64(n) / float64(max(of, 1)) }
	sc.Accuracy, sc.Unknown, sc.WholeSent = pct(right, sc.Tokens), pct(unknownRight, sc.UnknownN), pct(whole, sc.Sentences)
	precision, recall := pct(same, ours), pct(same, sc.Tokens)
	sc.TokenF1 = 2 * precision * recall / max(precision+recall, 1)
	sc.EndToEnd = pct(e2e, sc.Tokens)
	sc.TokensPerS = float64(sc.Tokens) / tagging.Seconds()

	keys := make([]string, 0, len(confused))
	for k := range confused {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if confused[keys[i]] != confused[keys[j]] {
			return confused[keys[i]] > confused[keys[j]]
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys[:min(len(keys), show)] {
		sc.Confusions = append(sc.Confusions, fmt.Sprintf("%s (%d)", k, confused[k]))
	}
	return sc
}

func hasPrefix(s, p []rune) bool {
	if len(p) > len(s) {
		return false
	}
	for i := range p {
		if s[i] != p[i] {
			return false
		}
	}
	return true
}

func printTagger(sc TaggerScore) {
	fmt.Printf("tagger, %s part: %d sentences, %d tokens; load %.0f ms, heap %.1f MB, %.0f tokens/s\n",
		sc.Part, sc.Sentences, sc.Tokens, sc.LoadMS, sc.HeapMB, sc.TokensPerS)
	fmt.Printf("  accuracy %.2f%%   unknown words %.2f%% (of %d)   whole sentences %.1f%%\n",
		sc.Accuracy, sc.Unknown, sc.UnknownN, sc.WholeSent)
	fmt.Printf("  tokeniser F1 %.2f%%   end to end %.2f%%\n", sc.TokenF1, sc.EndToEnd)
	if len(sc.Confusions) > 0 {
		fmt.Printf("  most confused: %s\n", strings.Join(sc.Confusions, ", "))
	}
}
