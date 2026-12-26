package proof

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"officelite/common/proof/llm"
)

// fakeLM stands in for a language model (llm.Model): a token is a
// character; it rewrites the sentences in fixes and keeps the rest, and
// scores an answer from scores (default -10, so an edit to a sentence
// not listed is not confident). panics makes Generate panic.
type fakeLM struct {
	fixes  map[string]string
	scores map[string]float64
	panics bool
}

func (f *fakeLM) Tokenize(text string, bos, special bool) []int32 {
	var out []int32
	for _, r := range text {
		out = append(out, int32(r))
	}
	return out
}
func (f *fakeLM) Text(ids []int32) string {
	var b strings.Builder
	for _, t := range ids {
		if t >= 0 {
			b.WriteRune(rune(t))
		}
	}
	return b.String()
}
func (f *fakeLM) SetPrefix([]int32) error { return nil }
func (f *fakeLM) EndToken() int32         { return -1 }
func (f *fakeLM) Generate(tail []int32, max int) ([]int32, int32, error) {
	if f.panics {
		panic("native crash")
	}
	s := strings.TrimPrefix(strings.TrimSuffix(f.Text(tail), "|"), " ")
	if r, ok := f.fixes[s]; ok {
		s = r
	}
	return f.Tokenize(s, false, false), -1, nil
}
func (f *fakeLM) LogProb(tail, answer []int32) (float64, error) {
	if v, ok := f.scores[f.Text(answer)]; ok {
		return v, nil
	}
	return -10, nil
}

// withFakeModel installs a stand-in grammar model for one test: a pack
// folder with its small files, and a fakeLM.
func withFakeModel(t *testing.T, lm *fakeLM) *atomic.Int32 {
	t.Helper()
	dir := t.TempDir()
	b, _ := json.Marshal(llm.Prompt{Before: "Correct:", After: "|"})
	os.WriteFile(filepath.Join(dir, llm.PromptFile), b, 0o644)
	os.WriteFile(filepath.Join(dir, llm.ThresholdsFile), []byte(`{"grammar": 0.9}`), 0o644)
	os.WriteFile(filepath.Join(dir, llm.ManifestFile), []byte(`{"kind": "llm", "name": "fake", "version": "test"}`), 0o644)
	if lm == nil {
		lm = &fakeLM{}
	}
	oldDir, oldLoad, oldNotify := ModelDir, loadModel, OnModelResults
	var notified atomic.Int32
	ModelDir = func() string { return dir }
	loadModel = func(dir string) (sentenceModel, error) { return llm.Load(dir, lm, nil) }
	OnModelResults = func() { notified.Add(1) }
	resetModel()
	t.Cleanup(func() {
		WaitModel(5 * time.Second)
		ModelDir, loadModel, OnModelResults = oldDir, oldLoad, oldNotify
		resetModel()
	})
	return &notified
}

// grammarOnly returns s's grammar issues as text|rule=suggestion.
func grammarOnly(c *Checker, s string) []string {
	var out []string
	rs := []rune(s)
	for _, is := range c.Check(s) {
		if is.Kind == Grammar {
			out = append(out, string(rs[is.Start:is.End])+"|"+is.Rule+"="+strings.Join(is.Suggestions, "/"))
		}
	}
	return out
}

// sure gives a fix a much better score than its sentence.
func sure(scores map[string]float64, from, to string) {
	scores[from], scores[to] = -20, -2
}

func TestModelMarks(t *testing.T) {
	lm := &fakeLM{fixes: map[string]string{}, scores: map[string]float64{}}
	for from, to := range map[string]string{
		"We went to home.":             "We went home.",
		"It sat on mat.":               "It sat on the mat.",
		"The fact than there are two.": "The fact that there are two.",
		"The dogs runs.":               "The dogs run.",
	} {
		lm.fixes[from] = to
		sure(lm.scores, from, to)
	}
	notified := withFakeModel(t, lm)
	c, err := NewChecker(Options{Lang: EnglishUS, Grammar: true, NoSpelling: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	text := "We went to home. It sat on mat."
	// The first Check knows only the rules, and queues the sentences.
	if got := grammarOnly(c, text); len(got) != 0 {
		t.Errorf("before the model has read the text: %q", got)
	}
	if !WaitModel(5 * time.Second) {
		t.Fatal("the model did not finish")
	}
	if notified.Load() == 0 {
		t.Error("OnModelResults was not called")
	}
	want := []string{"went to|model:grammar=went", "on|model:grammar=on the"}
	if got := grammarOnly(c, text); !slices.Equal(got, want) {
		t.Errorf("marks %q, want %q", got, want)
	}
	for _, is := range c.Check(text) {
		if strings.HasPrefix(is.Word, "went") && (is.Title != "Delete “to” (model)" || !strings.Contains(is.Message, "% sure")) {
			t.Errorf("title %q, message %q", is.Title, is.Message)
		}
	}

	// A rule wins where both mark the same word: than-that is a rule.
	text = "The fact than there are two."
	grammarOnly(c, text)
	WaitModel(5 * time.Second)
	if got := grammarOnly(c, text); len(got) != 1 || strings.Contains(got[0], "model:") {
		t.Errorf("rule and model on one word: %q, want the rule's mark alone", got)
	}

	// An edit changes one sentence: the other's marks stay, the new one
	// is read.
	text = "We went to home. The dogs runs."
	grammarOnly(c, text)
	WaitModel(5 * time.Second)
	want = []string{"went to|model:grammar=went", "runs|model:grammar=run"}
	if got := grammarOnly(c, text); !slices.Equal(got, want) {
		t.Errorf("after an edit: %q, want %q", got, want)
	}

	// Turned off, it shows nothing; grammar off, no model either.
	c2, _ := NewChecker(Options{Lang: EnglishUS, Grammar: true, NoSpelling: true, RulesOff: "model:grammar"}, nil)
	if got := grammarOnly(c2, text); len(got) != 0 {
		t.Errorf("model turned off: %q", got)
	}
	c3, _ := NewChecker(Options{Lang: EnglishUS, NoSpelling: true}, nil)
	if got := grammarOnly(c3, text); len(got) != 0 {
		t.Errorf("grammar off: %q", got)
	}
}

// TestModelNotSure: a change the model is not sure of is not shown.
func TestModelNotSure(t *testing.T) {
	withFakeModel(t, &fakeLM{fixes: map[string]string{"It sat on mat.": "It sat on the mat."}})
	c, _ := NewChecker(Options{Lang: EnglishUS, Grammar: true, NoSpelling: true}, nil)
	grammarOnly(c, "It sat on mat.")
	WaitModel(5 * time.Second)
	if got := grammarOnly(c, "It sat on mat."); len(got) != 0 {
		t.Errorf("%q, want nothing", got)
	}
}

// TestModelDeleteFirstWord: a word deleted at the start of a sentence
// takes in the word after, which gets its capital.
func TestModelDeleteFirstWord(t *testing.T) {
	lm := &fakeLM{fixes: map[string]string{"The dog ran.": "Dog ran."}, scores: map[string]float64{}}
	sure(lm.scores, "The dog ran.", "Dog ran.")
	withFakeModel(t, lm)
	c, _ := NewChecker(Options{Lang: EnglishUS, Grammar: true, NoSpelling: true}, nil)
	grammarOnly(c, "The dog ran.")
	WaitModel(5 * time.Second)
	want := []string{"The dog|model:grammar=Dog"}
	if got := grammarOnly(c, "The dog ran."); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestNoModel(t *testing.T) {
	resetModel()
	c, _ := NewChecker(Options{Lang: EnglishUS, Grammar: true, NoSpelling: true}, nil)
	c.Check("We went to home.")
	model.Lock()
	started := model.started
	model.Unlock()
	if started {
		t.Error("the model started under go test with no pack")
	}
	if s := ModelStatus(); s != "not installed" {
		t.Errorf("status %q", s)
	}
}

// TestModelLoadFails: a pack that does not load leaves the rules alone.
func TestModelLoadFails(t *testing.T) {
	withFakeModel(t, nil)
	loadModel = func(string) (sentenceModel, error) { return nil, errTest }
	c, _ := NewChecker(Options{Lang: EnglishUS, Grammar: true, NoSpelling: true}, nil)
	text := "The fact than there are two."
	before := grammarOnly(c, text)
	WaitModel(5 * time.Second)
	if got := grammarOnly(c, text); !slices.Equal(got, before) || len(got) != 1 {
		t.Errorf("%q, want the rule's mark %q", got, before)
	}
	if s := ModelStatus(); !strings.HasPrefix(s, "could not be loaded") {
		t.Errorf("status %q", s)
	}
}

// TestModelPanic: a panic in the model stops the model, not the program.
func TestModelPanic(t *testing.T) {
	withFakeModel(t, &fakeLM{panics: true})
	c, _ := NewChecker(Options{Lang: EnglishUS, Grammar: true, NoSpelling: true}, nil)
	text := "The fact than there are two. We went to home."
	c.Check(text)
	if !WaitModel(5 * time.Second) {
		t.Fatal("the model did not stop")
	}
	if s := ModelStatus(); !strings.HasPrefix(s, "stopped: the model failed: native crash") {
		t.Errorf("status %q", s)
	}
	if got := grammarOnly(c, text); len(got) != 1 || strings.Contains(got[0], "model:") {
		t.Errorf("after the crash: %q, want the rule's mark alone", got)
	}
}

func TestModelTyping(t *testing.T) {
	withFakeModel(t, nil)
	model.Lock()
	model.started, model.status = true, "loading" // queue without a reader
	model.cache, model.queued, model.wake = map[string][]llm.Edit{}, map[string]bool{}, make(chan struct{}, 1)
	model.Unlock()
	typed := "We went home."
	for i := 1; i <= len(typed); i++ {
		modelSentences(typed[:i])
	}
	modelSentences("It sat.")
	model.Lock()
	q := slices.Clone(model.queue)
	model.status = "" // let WaitModel pass
	model.started = false
	model.Unlock()
	if want := []string{"We went home.", "It sat."}; !slices.Equal(q, want) {
		t.Errorf("queue %q, want %q", q, want)
	}
}

var errTest = errTestT("no pack")

type errTestT string

func (e errTestT) Error() string { return string(e) }
