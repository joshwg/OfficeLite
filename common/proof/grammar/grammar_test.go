package grammar

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// TestRuleExamples runs every rule's own examples: each Bad sentence
// must become its corrected text when the suggestions are applied, with
// the rule named among those that spoke, and no rule at all may mark a
// Good sentence of any rule.
func TestRuleExamples(t *testing.T) {
	c, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, r := range Rules() {
		if r.Name == "" || r.Title == "" || len(r.Title) > 24 || r.Group == "" || r.About == "" || r.Check == nil || names[r.Name] {
			t.Errorf("rule %q is incomplete or repeated", r.Name)
		}
		names[r.Name] = true
		if len(r.Bad) < 2 || len(r.Good) < 3 {
			t.Errorf("%s: %d bad and %d good examples; a rule needs some of each", r.Name, len(r.Bad), len(r.Good))
		}
		for _, ex := range r.Bad {
			issues := c.Check(ex[0])
			found := false
			for _, is := range issues {
				found = found || is.Rule == r.Name
				if is.Message == "" || len(is.Suggestions) == 0 || is.Start >= is.End {
					t.Errorf("%s: %q gives an issue without a message, a suggestion or a range: %+v", r.Name, ex[0], is)
				}
			}
			if !found {
				t.Errorf("%s: not marked: %q (marked by %v)", r.Name, ex[0], ruleNames(issues))
			}
			if got := Apply(ex[0], issues); got != ex[1] {
				t.Errorf("%s: %q\n   became %q\n     want %q", r.Name, ex[0], got, ex[1])
			}
			// The corrected sentence is correct.
			if again := c.Check(ex[1]); len(again) != 0 {
				t.Errorf("%s: the correction %q is marked by %v", r.Name, ex[1], ruleNames(again))
			}
		}
		for _, ex := range r.Good {
			if issues := c.Check(ex); len(issues) != 0 {
				t.Errorf("%s: good sentence %q is marked by %v: %q", r.Name, ex, ruleNames(issues), issues[0].Message)
			}
		}
	}
}

func ruleNames(issues []Issue) []string {
	var out []string
	for _, is := range issues {
		out = append(out, is.Rule)
	}
	return out
}

func TestCheck(t *testing.T) {
	c, _ := New(nil)
	// Ranges count characters, in order, and never overlap.
	const s = "Café: their is a apple , and i should of went. it’s naïve."
	issues := c.Check(s)
	runes := []rune(s)
	last := 0
	for _, is := range issues {
		if is.Start < last || is.End > len(runes) || is.Start >= is.End {
			t.Errorf("issue %+v out of order or range", is)
		}
		last = is.End
	}
	if len(issues) < 5 {
		t.Errorf("found %v in %q", ruleNames(issues), s)
	}
	if got := Apply(s, issues); !strings.HasPrefix(got, "Café: there is an apple, and I should have ") {
		t.Errorf("applied: %q", got)
	}
	// Nothing in nothing, and odd input does no harm.
	for _, in := range []string{"", "   ", "￼", "...", "a", "\x00\xff", strings.Repeat("the ", 3)} {
		c.Check(in)
	}
	// A rule turned off stays silent; the others go on.
	off, _ := New([]string{"a-an"})
	if got := ruleNames(off.Check("Their is a apple.")); len(got) != 1 || got[0] != "their-there" {
		t.Errorf("with a-an off: %v", got)
	}
}

func BenchmarkCheck(b *testing.B) {
	c, _ := New(nil)
	const para = "The club met on Tuesday to review the budget for the coming year. After a long " +
		"discussion, the members agreed that the first priority should be to repair the roof of the main " +
		"hall before the winter. The treasurer said that there was enough money in the reserve fund."
	for b.Loop() {
		c.Check(para)
	}
}

// TestCorrectSentences runs the rules over the correct sentences of
// testdata/correct.txt, written to tempt them. A line is rule@@sentence
// for a sentence no rule may mark, and rule!!sentence for one that the
// rules are known to mark: a mistake after all, a sentence that talks
// about a wrong form by using it, or a false alarm not yet cured. Both
// are checked, so that a new false alarm cannot hide behind a cured one:
// when a rule gets better, change its !! lines to @@.
func TestCorrectSentences(t *testing.T) {
	data, err := os.ReadFile("testdata/correct.txt")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := New(nil)
	total, known := 0, 0
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" || line[0] == '#' {
			continue
		}
		_, sentence, clean := strings.Cut(line, "@@")
		if !clean {
			var ok bool
			if _, sentence, ok = strings.Cut(line, "!!"); !ok {
				t.Fatalf("no rule@@ or rule!! in %q", line)
			}
			known++
		}
		total++
		issues := c.Check(sentence)
		switch {
		case clean && len(issues) > 0:
			t.Errorf("correct sentence marked by %v: %q", ruleNames(issues), sentence)
		case !clean && len(issues) == 0:
			t.Errorf("no longer marked, change !! to @@: %q", sentence)
		}
	}
	if total < 1300 {
		t.Fatalf("only %d sentences", total)
	}
	// The known marks stay a small part of the whole.
	if known*100 > total*3 {
		t.Errorf("%d of %d sentences are known marks, more than 3%%", known, total)
	}
}

// TestOverlap checks what Check does with two finds at one place.
func TestOverlap(t *testing.T) {
	c, _ := New(nil)
	// Two rules on the first word: the confused word wins, and takes the
	// capital the other asked for, so that one correction leaves nothing
	// to correct.
	const s = "their is a problem with the door today."
	issues := c.Check(s)
	if len(issues) != 1 || issues[0].Rule != "their-there" || issues[0].Suggestions[0] != "There" {
		t.Fatalf("%q: %+v", s, issues)
	}
	if again := c.Check(Apply(s, issues)); len(again) != 0 {
		t.Errorf("after the correction: %+v", again)
	}
	// A correction never brings a new issue with it, here or in any of
	// the rules' examples.
	for _, r := range Rules() {
		for _, ex := range r.Bad {
			for _, is := range c.Check(ex[0]) {
				if again := c.Check(Apply(ex[0], []Issue{is})); len(again) >= len(c.Check(ex[0])) {
					t.Errorf("%s: correcting %q alone leaves %v", r.Name, ex[0], ruleNames(again))
				}
			}
		}
	}
	// Capitals and typographic apostrophes are kept.
	for in, want := range map[string]string{
		"THEY WAS LATE AGAIN.": "THEY WERE LATE AGAIN.",
		"He don’t know.":       "He doesn’t know.",
		"I isn't sure.":        "I am not sure.",
	} {
		if got := Apply(in, c.Check(in)); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
	// Every rule's group is one of the listed groups: one that is not
	// would sort first and win every tie.
	for _, r := range Rules() {
		if !slices.Contains(groups, r.Group) {
			t.Errorf("%s: group %q is not listed", r.Name, r.Group)
		}
	}
}
