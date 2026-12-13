// Counting what the grammar rules mark in text that is taken to be
// correct, the figure that matters most for them: every mark there is a
// false alarm, or a mistake the text really has.
//
//	go run ./cmd/proofeval -grammar -clean book.txt -clean other.txt
//	go run ./cmd/proofeval -grammar            # just list the rules
//
// For each file it prints the marks per 1,000 words and, for each rule
// that spoke, how often and where (up to -misses places, 5 if not
// given), so that a rule that is wrong too often can be found and
// tightened. Paragraphs are separated by blank lines; the line breaks
// inside one are taken as spaces.

package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"officelite/common/proof/grammar"
	"officelite/common/proof/tag"
)

// GrammarClean is the grammar rules' result on one file.
type GrammarClean struct {
	File      string         `json:"file"`
	Words     int            `json:"words"`
	Marks     int            `json:"marks"`
	Per1000   float64        `json:"marks_per_1000_words"`
	ByRule    map[string]int `json:"by_rule"`
	WordsPerS float64        `json:"words_per_second"`
}

func scoreGrammar(c *grammar.Checker, files []string, show int) []GrammarClean {
	if show <= 0 {
		show = 5
	}
	if len(files) == 0 {
		group := ""
		for _, r := range grammar.Rules() {
			if r.Group != group {
				group = r.Group
				fmt.Printf("%s\n", group)
			}
			fmt.Printf("  %-20s %s\n", r.Name, r.About)
		}
		fmt.Printf("%d rules\n", len(grammar.Rules()))
		return nil
	}
	var out []GrammarClean
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			log.Print(err)
			continue
		}
		res := GrammarClean{File: filepath.Base(file), ByRule: map[string]int{}}
		where := map[string][]string{}
		start := time.Now()
		for _, para := range strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n\n") {
			para = strings.Join(strings.Fields(para), " ")
			res.Words += len(strings.Fields(para))
			runes := []rune(para)
			for _, is := range c.Check(para) {
				res.Marks++
				res.ByRule[is.Rule]++
				if len(where[is.Rule]) < show {
					a, b := max(is.Start-30, 0), min(is.End+25, len(runes))
					where[is.Rule] = append(where[is.Rule],
						string(runes[a:is.Start])+"[["+string(runes[is.Start:is.End])+"]]"+string(runes[is.End:b]))
				}
			}
		}
		res.WordsPerS = float64(res.Words) / time.Since(start).Seconds()
		res.Per1000 = 1000 * float64(res.Marks) / float64(max(res.Words, 1))
		fmt.Printf("%s: %d words, %d marks (%.2f per 1,000), %.0f words/s\n", res.File, res.Words, res.Marks, res.Per1000, res.WordsPerS)
		names := make([]string, 0, len(res.ByRule))
		for name := range res.ByRule {
			names = append(names, name)
		}
		sort.Slice(names, func(i, j int) bool {
			if res.ByRule[names[i]] != res.ByRule[names[j]] {
				return res.ByRule[names[i]] > res.ByRule[names[j]]
			}
			return names[i] < names[j]
		})
		for _, name := range names {
			fmt.Printf("  %s: %d\n", name, res.ByRule[name])
			for _, w := range where[name] {
				fmt.Printf("      %s\n", w)
			}
		}
		out = append(out, res)
	}
	return out
}

// scoreGood counts the sentences of a file of correct sentences that the
// rules mark, by rule. A line may be "rule@@sentence", the rule being the
// one the sentence was written to tempt.
func scoreGood(c *grammar.Checker, file string, show int) {
	data, err := os.ReadFile(file)
	if err != nil {
		log.Fatal(err)
	}
	total, marked := 0, 0
	byRule := map[string]int{}
	var shown []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line == "" || line[0] == '#' {
			continue
		}
		// rule@@sentence, or rule!!sentence for one the rules are known
		// to mark (the test data's own form).
		if _, after, ok := strings.Cut(line, "@@"); ok {
			line = strings.TrimSpace(after)
		} else if _, after, ok := strings.Cut(line, "!!"); ok {
			line = strings.TrimSpace(after)
		}
		total++
		issues := c.Check(line)
		if len(issues) == 0 {
			continue
		}
		marked++
		for _, is := range issues {
			byRule[is.Rule]++
		}
		if len(shown) < show {
			shown = append(shown, fmt.Sprintf("%s: %s", issues[0].Rule, line))
		}
	}
	fmt.Printf("%s: %d correct sentences, %d marked (%.1f%%)\n", filepath.Base(file), total, marked, 100*float64(marked)/float64(max(total, 1)))
	names := make([]string, 0, len(byRule))
	for n := range byRule {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		return byRule[names[i]] > byRule[names[j]] || byRule[names[i]] == byRule[names[j]] && names[i] < names[j]
	})
	for _, n := range names {
		fmt.Printf("  %-20s %d\n", n, byRule[n])
	}
	for _, s := range shown {
		fmt.Printf("      %s\n", s)
	}
}

// scoreCorrections applies each correction the rules offer, one at a
// time, to sentences that have mistakes, and says whether it brings the
// sentence nearer to how people corrected it (the -ref files), takes it
// further away, or neither: nearness is the fewest tokens to change to
// reach any of the references. A reference that is the sentence as it
// was written, left so by one of the people though others corrected it,
// is not counted: against it every correction, right or wrong, takes the
// sentence further.
func scoreCorrections(c *grammar.Checker, src string, refFiles []string, show int) {
	read := func(file string) []string {
		data, err := os.ReadFile(file)
		if err != nil {
			log.Fatal(err)
		}
		return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	}
	sents := read(src)
	var refs [][]string
	for _, f := range refFiles {
		r := read(f)
		if len(r) != len(sents) {
			log.Fatalf("%s has %d lines, %s has %d", f, len(r), src, len(sents))
		}
		refs = append(refs, r)
	}
	words := func(s string) []string {
		var out []string
		for _, t := range tag.Tokens(s) {
			out = append(out, t.Text)
		}
		return out
	}
	distance := func(s string, i int) int {
		best := 1 << 30
		w := words(s)
		for _, r := range refs {
			if r[i] != sents[i] {
				best = min(best, editDistance(w, words(r[i])))
			}
		}
		if best == 1<<30 { // nobody changed it
			best = editDistance(w, words(sents[i]))
		}
		return best
	}
	type count struct{ better, worse, same int }
	byRule := map[string]*count{}
	var all count
	worse := map[string][]string{}
	marked := 0
	for i, s := range sents {
		issues := c.Check(s)
		if len(issues) > 0 {
			marked++
		}
		before := distance(s, i)
		for _, is := range issues {
			after := distance(grammar.Apply(s, []grammar.Issue{is}), i)
			k := byRule[is.Rule]
			if k == nil {
				k = &count{}
				byRule[is.Rule] = k
			}
			switch {
			case after < before:
				k.better++
				all.better++
			case after > before:
				k.worse++
				all.worse++
				if len(worse[is.Rule]) < show {
					r := []rune(s)
					a, b := max(is.Start-30, 0), min(is.End+25, len(r))
					worse[is.Rule] = append(worse[is.Rule], string(r[a:is.Start])+"[["+string(r[is.Start:is.End])+" > "+is.Suggestions[0]+"]]"+string(r[is.End:b]))
				}
			default:
				k.same++
				all.same++
			}
		}
	}
	total := all.better + all.worse + all.same
	fmt.Printf("%s: %d sentences, %d with a mark, %d corrections\n", filepath.Base(src), len(sents), marked, total)
	fmt.Printf("  nearer the references %d (%.0f%%), further %d (%.0f%%), neither %d\n",
		all.better, 100*float64(all.better)/float64(max(total, 1)), all.worse, 100*float64(all.worse)/float64(max(total, 1)), all.same)
	names := make([]string, 0, len(byRule))
	for n := range byRule {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Printf("  %-20s %7s %7s %7s\n", "rule", "nearer", "further", "neither")
	for _, n := range names {
		k := byRule[n]
		fmt.Printf("  %-20s %7d %7d %7d\n", n, k.better, k.worse, k.same)
		for _, w := range worse[n] {
			fmt.Printf("      %s\n", w)
		}
	}
}

// editDistance is the fewest tokens to add, drop or change to turn a
// into b.
func editDistance(a, b []string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			v := prev[j-1]
			if a[i-1] != b[j-1] {
				v++
			}
			cur[j] = min(v, prev[j]+1, cur[j-1]+1)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
