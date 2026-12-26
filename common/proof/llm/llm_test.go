package llm

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeModel stands in for an LLM: a token is a character; it rewrites
// the sentences in fixes and keeps the rest, and scores an answer from
// scores (default -10).
type fakeModel struct {
	fixes  map[string]string
	scores map[string]float64
	prefix []int32
}

func (f *fakeModel) Tokenize(text string, bos, special bool) []int32 {
	var out []int32
	for _, r := range text {
		out = append(out, int32(r))
	}
	return out
}
func (f *fakeModel) Text(ids []int32) string {
	var b strings.Builder
	for _, t := range ids {
		if t >= 0 {
			b.WriteRune(rune(t))
		}
	}
	return b.String()
}
func (f *fakeModel) SetPrefix(t []int32) error { f.prefix = t; return nil }
func (f *fakeModel) EndToken() int32           { return -1 }

// sentence recovers the sentence from a tail: " " + s + after ("|").
func (f *fakeModel) sentence(tail []int32) string {
	s := f.Text(tail)
	return strings.TrimPrefix(strings.TrimSuffix(s, "|"), " ")
}
func (f *fakeModel) Generate(tail []int32, max int) ([]int32, int32, error) {
	s := f.sentence(tail)
	if r, ok := f.fixes[s]; ok {
		s = r
	}
	return f.Tokenize(s, false, false), -1, nil
}
func (f *fakeModel) LogProb(tail, answer []int32) (float64, error) {
	a := f.Text(answer)
	if v, ok := f.scores[a]; ok {
		return v, nil
	}
	return -10, nil
}

func newChecker(t *testing.T, m Model) *Checker {
	dir := t.TempDir()
	b, _ := json.Marshal(Prompt{Before: "Correct:", After: "|"})
	os.WriteFile(filepath.Join(dir, PromptFile), b, 0o644)
	os.WriteFile(filepath.Join(dir, ThresholdsFile), []byte(`{"grammar": 0.9}`), 0o644)
	c, err := Load(dir, m, func(w string) bool { return w == "teh" })
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func show(s string, es []Edit) []string {
	rs := []rune(s)
	var out []string
	for _, e := range es {
		out = append(out, string(rs[e.Start:e.End])+"->"+e.Suggestion+"/"+e.Kind)
	}
	return out
}

func TestAlign(t *testing.T) {
	for _, c := range []struct {
		src, dst string
		want     []string
	}{
		{"It reliant on it.", "It relies on it.", []string{"reliant->relies"}},
		{"near to there present day.", "near to the present day.", []string{"there->the"}},
		{"we went to home today.", "we went home today.", []string{" to->"}},
		{"I want buy milk.", "I want to buy milk.", []string{"->" + " to"}},
		{"Dogs bark loudly", "Dogs bark loudly.", []string{"->."}},
		{"cat sat.", "The cat sat.", []string{"->The "}},
		{"The safe-guard works.", "The safeguard works.", []string{"safe-guard->safeguard"}},
		{"Same text.", "Same text.", nil},
	} {
		var got []string
		for _, e := range align(c.src, c.dst) {
			rs := []rune(c.src)
			got = append(got, string(rs[e.Start:e.End])+"->"+e.Suggestion)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("align(%q, %q) = %q, want %q", c.src, c.dst, got, c.want)
		}
	}
}

func TestGuard(t *testing.T) {
	w := strings.Fields
	for _, c := range []struct {
		src, dst string
		ok       bool
	}{
		{"reliant", "relies", true},
		{"thus", "this", true},
		{"there", "the", true},
		{"relieve", "relief", true},
		{"boarder", "border", true},
		{"statistical significance", "statistically significant", true},
		{"hippocampus", "pituitary gland", false}, // content changed
		{"plural", "a single", false},
		{"", "the", true},
		{"", "Ltd.", false}, // a content word put in
		{"of", "", true},
		{"1", "", false},                              // a figure taken out
		{"The Discussion section details", "", false}, // a sentence taken out
		{"does thus", "performs", false},
	} {
		if got := guard(w(c.src), w(c.dst)); got != c.ok {
			t.Errorf("guard(%q -> %q) = %v, want %v", c.src, c.dst, got, c.ok)
		}
	}
}

func TestCheckSentence(t *testing.T) {
	m := &fakeModel{
		fixes: map[string]string{
			"It reliant on a transformer.":           "It relies on a transformer.",
			"We saw teh cat and it were happy.":      "We saw the cat and it was happy.",
			"The hippocampus regulates it, it does.": "The pituitary gland regulates it, it does.",
			"Totally different.":                     "Nothing like the sentence at all, really.",
		},
		scores: map[string]float64{
			"It reliant on a transformer.":      -20,
			"It relies on a transformer.":       -5, // much more likely: confident
			"We saw teh cat and it were happy.": -20,
			"We saw teh cat and it was happy.":  -19, // only a little more likely
		},
	}
	c := newChecker(t, m)
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{"It reliant on a transformer.", []string{"reliant->relies/grammar"}},
		{"We saw teh cat and it were happy.", []string{"teh->the/spelling", "were->was/grammar"}},
		{"The hippocampus regulates it, it does.", []string{"hippocampus->pituitary gland/guarded"}},
		{"Totally different.", nil},
		{"12 34.", nil},
	} {
		es, err := c.CheckSentence(tc.in)
		if err != nil {
			t.Fatal(err)
		}
		if got := show(tc.in, es); !slices.Equal(got, tc.want) {
			t.Errorf("CheckSentence(%q) = %q, want %q", tc.in, got, tc.want)
		}
		for _, e := range es {
			switch {
			case strings.HasPrefix(tc.in, "It reliant") && !(e.Prob > 0.99 && c.Shown(e)):
				t.Errorf("relies: prob %v, shown %v", e.Prob, c.Shown(e))
			case strings.HasPrefix(tc.in, "We saw") && e.Kind == "grammar" && (e.Prob > 0.8 || c.Shown(e)):
				t.Errorf("was: prob %v should be low and not shown", e.Prob)
			case e.Kind != "grammar" && c.Shown(e):
				t.Errorf("%s edit shown", e.Kind)
			}
		}
	}
	if string(rune(m.prefix[0])) != "C" {
		t.Errorf("prefix not set: %v", m.prefix)
	}
}

func TestCleanOutput(t *testing.T) {
	for in, want := range map[string]string{
		"Corrected: The cat sat.":   "The cat sat.",
		"\"The cat sat.\"":          "The cat sat.",
		"The cat sat.\n\nI fixed x": "The cat sat.",
	} {
		if got := cleanOutput("The cat sit.", in); got != want {
			t.Errorf("cleanOutput(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestTwoMistakes: with two mistakes, each edit is judged with the other
// fixed, so both are confident.
func TestTwoMistakes(t *testing.T) {
	s := "Our tool make reports and these report are easy."
	m := &fakeModel{
		fixes: map[string]string{s: "Our tool makes reports and these reports are easy."},
		scores: map[string]float64{
			"Our tool makes reports and these reports are easy.": -2,
			"Our tool make reports and these reports are easy.":  -9,
			"Our tool makes reports and these report are easy.":  -8,
			s: -12, // alone, each fix still beats the original
		},
	}
	c := newChecker(t, m)
	es, err := c.CheckSentence(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 2 || !c.Shown(es[0]) || !c.Shown(es[1]) {
		t.Errorf("%v: both should be shown", es)
	}
}
