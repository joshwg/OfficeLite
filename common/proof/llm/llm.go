// Package llm finds grammar mistakes with an instruction-tuned language
// model (a small open LLM such as Qwen3.5-0.8B or Phi-4-mini, run by
// package engine): the model is asked to correct each sentence, and the
// differences between the sentence and its correction are the edits.
//
// For each sentence:
//
//  1. the model rewrites it, greedily, from a fixed prompt kept in the
//     model pack (the instruction part is decoded once and cached);
//  2. the sentence and the rewrite are aligned word by word (package
//     gec's words); each changed stretch is one edit;
//  3. each edit gets a kind: "spelling" (a word the speller marks: the
//     speller's job, never shown), "case" (only capitals: the rules'
//     job), "punct" (only punctuation), "grammar";
//  4. a guard drops what a grammar checker must not do: words put in that
//     are not small function words, more than two words taken out or a
//     content word taken out, and a content word replaced by one that is
//     not a near spelling of it (a language model will "correct" the
//     hippocampus into the pituitary gland);
//  5. each remaining grammar edit gets a confidence from 0 to 1: how much
//     more likely the model finds the sentence with the edit than without
//     it, judged alone and with the model's other edits made (see
//     CheckSentence). The pack's
//     thresholds (thresholds.json, per kind) decide what is shown.
//
// The research behind it (the comparison with our own tagger, the choice
// of model and thresholds) is spikes/llm/RESULTS.md in the project's
// research folder.
package llm

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Model is a loaded LLM: package engine's LM, or a stand-in in tests.
type Model interface {
	Tokenize(text string, bos, special bool) []int32
	Text(ids []int32) string
	SetPrefix(toks []int32) error
	Generate(tail []int32, max int) (out []int32, end int32, err error)
	LogProb(tail, answer []int32) (float64, error)
	EndToken() int32
}

// The files of an LLM pack, besides the manifest, model.gguf and lib/.
const (
	PromptFile     = "prompt.json"     // {"before": ..., "after": ..., "bos": bool}
	ThresholdsFile = "thresholds.json" // {"grammar": probability}
)

// Prompt is the model's chat-templated prompt around the sentence: the
// sentence goes between Before and After (with a space before it, so
// that it is tokenized as it would be in one piece of text).
type Prompt struct {
	Before string `json:"before"`
	After  string `json:"after"`
	BOS    bool   `json:"bos"` // the model wants its start token first
}

// Checker finds corrections with an LLM. Its methods may be called from
// several goroutines; the model is used by one at a time.
type Checker struct {
	model      Model
	prompt     Prompt
	thresholds map[string]float64
	misspelled func(string) bool // the speller's verdict on a word; nil: none is
	mu         sync.Mutex
}

// Load reads a pack's prompt and thresholds, and readies model (which
// must be the pack's) with the prompt's fixed start. misspelled, if not
// nil, tells which words the speller marks.
func Load(dir string, model Model, misspelled func(string) bool) (*Checker, error) {
	prompt, err := os.ReadFile(filepath.Join(dir, PromptFile))
	if err != nil {
		return nil, err
	}
	thresholds, err := os.ReadFile(filepath.Join(dir, ThresholdsFile))
	if err != nil {
		return nil, err
	}
	return New(prompt, thresholds, model, misspelled)
}

// New is Load with the contents of the pack's prompt and thresholds
// files, for the browser build, which has no pack folder.
func New(prompt, thresholds []byte, model Model, misspelled func(string) bool) (*Checker, error) {
	c := &Checker{model: model, misspelled: misspelled, thresholds: map[string]float64{}}
	if err := parseJSON(PromptFile, prompt, &c.prompt); err != nil {
		return nil, err
	}
	if c.prompt.Before == "" || c.prompt.After == "" {
		return nil, fmt.Errorf("llm: %s has no prompt", PromptFile)
	}
	var th map[string]*float64
	if err := parseJSON(ThresholdsFile, thresholds, &th); err != nil {
		return nil, err
	}
	for k, v := range th {
		if v != nil {
			c.thresholds[k] = *v
		}
	}
	if model != nil {
		if err := model.SetPrefix(model.Tokenize(c.prompt.Before, c.prompt.BOS, true)); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// parseJSON reads b, the contents of the pack file name, into v.
func parseJSON(name string, b []byte, v any) error {
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("llm: %s: %w", name, err)
	}
	return nil
}

// Threshold returns the least confidence at which an edit of kind is
// shown, and false if that kind is never shown.
func (c *Checker) Threshold(kind string) (float64, bool) {
	p, ok := c.thresholds[kind]
	return p, ok
}

// Shown reports whether an edit is likely enough to show.
func (c *Checker) Shown(e Edit) bool {
	p, ok := c.thresholds[e.Kind]
	return ok && e.Prob >= p
}

// maxAnswer is how many tokens the model may write for a sentence of n.
func maxAnswer(n int) int { return 2*n + 24 }

// tail is the prompt after the cached part: the sentence and the rest.
func (c *Checker) tail(s string) []int32 {
	t := c.model.Tokenize(" "+s, false, false) // the user's text: never read as markers
	return append(t, c.model.Tokenize(c.prompt.After, false, true)...)
}

// Rewrite returns the model's correction of sentence s, cleaned.
func (c *Checker) Rewrite(s string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out, _, err := c.model.Generate(c.tail(s), maxAnswer(len(c.model.Tokenize(s, false, false))))
	if err != nil {
		return "", err
	}
	return cleanOutput(s, c.model.Text(out)), nil
}

// CheckSentence returns the edits in one sentence (every kind; Shown
// keeps the ones to show), positions within the sentence. Prob is set
// for the grammar edits the guard lets through, 0 for the rest.
func (c *Checker) CheckSentence(s string) ([]Edit, error) {
	if !hasLetter(s) {
		return nil, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	tail := c.tail(s)
	out, end, err := c.model.Generate(tail, maxAnswer(len(c.model.Tokenize(s, false, false))))
	if err != nil {
		return nil, err
	}
	rewrite := cleanOutput(s, c.model.Text(out))
	if rewrite == "" || similarity(s, rewrite) < 0.6 {
		return nil, nil // nothing, or a rewrite rather than a correction
	}
	if end < 0 {
		end = c.model.EndToken()
	}
	edits := align(s, rewrite)
	for i := range edits {
		e := &edits[i]
		e.Kind = c.kindOf(e.src, e.dst)
		if e.Kind == "grammar" && !guard(e.src, e.dst) {
			e.Kind = "guarded"
		}
	}
	// The confidence of an edit is the mean of two measures of how much
	// the model wants it:
	//   - with the others: log P(its whole correction) against that
	//     correction with this one edit taken back;
	//   - alone: log P(the sentence with only this edit) against the
	//     original.
	// Each goes through a logistic. With one edit in the sentence the two
	// are the same. With several, "with the others" alone trusts every
	// change of a sentence the model rewrites (old prose, set phrases),
	// and "alone" alone misses two real mistakes in one sentence; their
	// mean scored best on the test sets at equal false alarms
	// (spikes/llm/RESULTS.md, "Confidence").
	lp := func(text string) (float64, error) {
		return c.model.LogProb(tail, append(c.model.Tokenize(text, false, false), end))
	}
	var full, orig float64
	fullDone, origDone := false, false
	for i := range edits {
		e := &edits[i]
		if e.Kind != "grammar" {
			continue
		}
		if !fullDone {
			if full, err = lp(applyAll(s, edits, -1)); err != nil {
				return nil, err
			}
			fullDone = true
		}
		without, err := lp(applyAll(s, edits, i))
		if err != nil {
			return nil, err
		}
		with := sigmoid(full - without)
		alone := with
		if len(edits) > 1 {
			if !origDone {
				if orig, err = lp(s); err != nil {
					return nil, err
				}
				origDone = true
			}
			only, err := lp(applyEdit(s, e.Edit))
			if err != nil {
				return nil, err
			}
			alone = sigmoid(only - orig)
		}
		e.Prob = math.Round(1e4*(with+alone)/2) / 1e4
	}
	res := make([]Edit, len(edits))
	for i, e := range edits {
		res[i] = e.Edit
	}
	return res, nil
}

// Check returns the edits in a paragraph, sentence by sentence (split
// as package gec splits), positions within the paragraph.
func (c *Checker) Check(p string) ([]Edit, error) {
	rs := []rune(p)
	var out []Edit
	for _, sen := range Sentences(p) {
		es, err := c.CheckSentence(string(rs[sen.Start:sen.End]))
		if err != nil {
			return nil, err
		}
		for _, e := range es {
			e.Start += sen.Start
			e.End += sen.Start
			out = append(out, e)
		}
	}
	return out, nil
}

func hasLetter(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r < 128 && unicode.IsLetter(r) }) >= 0
}

// sigmoid is the logistic of a log-probability difference.
func sigmoid(d float64) float64 { return 1 / (1 + math.Exp(-math.Max(math.Min(d, 50), -50))) }

// applyEdit returns s with e made.
func applyEdit(s string, e Edit) string {
	rs := []rune(s)
	return string(rs[:e.Start]) + e.Suggestion + string(rs[e.End:])
}

// applyAll returns s with every edit made but edits[skip] (none
// skipped if skip < 0). The edits are in order and do not overlap.
func applyAll(s string, edits []edit, skip int) string {
	rs := []rune(s)
	var b strings.Builder
	at := 0
	for i, e := range edits {
		if i == skip {
			continue
		}
		b.WriteString(string(rs[at:e.Start]))
		b.WriteString(e.Suggestion)
		at = e.End
	}
	b.WriteString(string(rs[at:]))
	return b.String()
}

// cleanOutput takes the corrected sentence out of what the model wrote:
// the first line, without a "Corrected:" label or quotation marks the
// sentence does not have.
func cleanOutput(src, out string) string {
	out = strings.TrimSpace(out)
	low := strings.ToLower(out)
	for _, label := range []string{"corrected sentence:", "corrected:", "sentence:", "output:"} {
		if strings.HasPrefix(low, label) {
			out = strings.TrimSpace(out[len(label):])
			break
		}
	}
	if i := strings.IndexByte(out, '\n'); i >= 0 {
		out = strings.TrimSpace(out[:i])
	}
	src = strings.TrimSpace(src)
	for _, q := range []string{`"`, "'", "\u201c"} {
		if strings.HasPrefix(out, q) && !strings.HasPrefix(src, q) && utf8.RuneCountInString(out) > 2 {
			out = strings.TrimRight(strings.TrimPrefix(out, q), "\"'\u201d")
		}
	}
	return out
}

// kindOf sorts an edit by what it changes.
func (c *Checker) kindOf(src, dst []string) string {
	for _, w := range src {
		if isWord(w) && c.misspelled != nil && c.misspelled(w) {
			return "spelling"
		}
	}
	if len(src) == len(dst) {
		same := true
		for i := range src {
			same = same && strings.EqualFold(src[i], dst[i])
		}
		if same {
			return "case"
		}
	}
	for _, w := range append(append([]string{}, src...), dst...) {
		if isWord(w) {
			return "grammar"
		}
	}
	return "punct"
}

// isWord reports whether a token starts with a letter or digit.
func isWord(w string) bool {
	r, _ := utf8.DecodeRuneInString(w)
	return unicode.IsLetter(r) || unicode.IsNumber(r)
}
