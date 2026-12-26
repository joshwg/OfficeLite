// Scoring a grammar model's corrections with the same measures as the
// rules (spike). The model reads the texts proofeval would check (-dump),
// writes its corrections to a file (-edits), and proofeval scores them
// alone or merged with the rules (-with-rules, a rule winning where both
// mark the same characters).

package main

import (
	"bufio"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"

	"officelite/common/proof"
	llama "officelite/common/proof/engine"
	"officelite/common/proof/grammar"
	"officelite/common/proof/llm"
)

// checker is what the grammar scores need.
type checker interface {
	Check(s string) []grammar.Issue
}

// dumper records every text it is asked to check, then answers with the
// rules.
type dumper struct {
	c    checker
	w    *bufio.Writer
	seen map[string]bool
}

func (d *dumper) Check(s string) []grammar.Issue {
	if !d.seen[s] {
		d.seen[s] = true
		b, _ := json.Marshal(s)
		d.w.Write(append(b, '\n'))
	}
	return d.c.Check(s)
}

// externalEdit is one correction in an -edits file.
type externalEdit struct {
	Start, End int     // characters (runes) of the text
	Rule       string  `json:"rule"`
	Suggestion string  `json:"suggestion"`
	Prob       float64 `json:"prob"`
}

// external answers with the corrections in an -edits file: JSON lines
// {"text": ..., "issues": [{"Start", "End", "rule", "suggestion", "prob"}]}.
type external struct {
	edits   map[string][]grammar.Issue
	rules   checker // merged in when not nil
	minProb float64
	unseen  int
	lm      *llm.Checker  // -llm: the same, by a language model
	allOut  *bufio.Writer // -model-edits-out: every edit of every kind, with its confidence
	allSeen map[string]bool
}

func loadExternal(file string, minProb float64, rules checker) *external {
	f, err := os.Open(file)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	x := &external{edits: map[string][]grammar.Issue{}, rules: rules, minProb: minProb}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		var line struct {
			Text   string         `json:"text"`
			Issues []externalEdit `json:"issues"`
		}
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			log.Fatal(err)
		}
		var out []grammar.Issue
		for _, e := range line.Issues {
			if e.Prob < minProb {
				continue
			}
			out = append(out, grammar.Issue{Start: e.Start, End: e.End, Rule: "model:" + e.Rule, Suggestions: []string{e.Suggestion}})
		}
		x.edits[line.Text] = out
	}
	if err := sc.Err(); err != nil {
		log.Fatal(err)
	}
	return x
}

func (x *external) Check(s string) []grammar.Issue {
	model, ok := x.edits[s]
	if x.lm != nil {
		es, err := x.lm.Check(s)
		if err != nil {
			log.Fatal(err)
		}
		model, ok = nil, true
		for _, e := range es {
			if x.lm.Shown(e) {
				model = append(model, grammar.Issue{Start: e.Start, End: e.End, Rule: "model:" + e.Kind, Suggestions: []string{e.Suggestion}})
			}
		}
		if x.allOut != nil && !x.allSeen[s] {
			x.allSeen[s] = true
			var list []externalEdit
			for _, e := range es {
				list = append(list, externalEdit{Start: e.Start, End: e.End, Rule: e.Kind, Suggestion: e.Suggestion, Prob: e.Prob})
			}
			b, _ := json.Marshal(map[string]any{"text": s, "issues": list})
			x.allOut.Write(append(b, '\n'))
		}
	}
	if !ok {
		x.unseen++
	}
	if x.rules == nil {
		return model
	}
	out := x.rules.Check(s)
	ruled := out
	for _, m := range model {
		clash := false
		for _, r := range ruled {
			// Overlapping, or both inserting at the same place.
			if m.Start < r.End && r.Start < m.End || m.Start == r.Start {
				clash = true
				break
			}
		}
		if !clash {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// recorder writes every text's issues to a file, in the -edits form, so
// that the rules' and a model's marks can be judged by the same script.
type recorder struct {
	c    checker
	w    *bufio.Writer
	seen map[string]bool
}

func (r *recorder) Check(s string) []grammar.Issue {
	out := r.c.Check(s)
	if !r.seen[s] {
		r.seen[s] = true
		var es []externalEdit
		for _, is := range out {
			sug := ""
			if len(is.Suggestions) > 0 {
				sug = is.Suggestions[0]
			}
			es = append(es, externalEdit{Start: is.Start, End: is.End, Rule: is.Rule, Suggestion: sug, Prob: 1})
		}
		b, _ := json.Marshal(map[string]any{"text": s, "issues": es})
		r.w.Write(append(b, '\n'))
	}
	return out
}

// loadLLM answers with a language model pack (-llm), through the
// program's own path (package llm, package engine: build with -tags
// llama), merged with the rules as -edits -with-rules merges them. lib
// is the llama.cpp folder (the pack's own if ""), gpu the layers to put
// on a GPU it has a backend for (0 in the app: for scoring only).
func loadLLM(dir, lib string, threads, gpu int, rules checker) *external {
	if lib == "" {
		lib = filepath.Join(dir, "lib")
	}
	lm, err := llama.LoadLM(lib, filepath.Join(dir, llm.ModelFile), threads, gpu)
	if err != nil {
		log.Fatal(err)
	}
	opts := proof.DefaultOptions()
	opts.Grammar = false
	speller, err := proof.NewChecker(opts, nil)
	if err != nil {
		log.Fatal(err)
	}
	misspelled := func(w string) bool {
		for _, is := range speller.Check(w) {
			if is.Kind == proof.Spelling {
				return true
			}
		}
		return false
	}
	c, err := llm.Load(dir, lm, misspelled)
	if err != nil {
		log.Fatal(err)
	}
	return &external{edits: map[string][]grammar.Issue{}, rules: rules, lm: c, allSeen: map[string]bool{}}
}
