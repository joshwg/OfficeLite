// Package grammar finds grammar mistakes in English text: a Checker runs
// its rules over each sentence, tagged with parts of speech by package
// tag, and returns what they find with a message and corrections.
//
// A rule is a function over a sentence (rules.go and the files beside
// it), registered with a name, a group, and sentences that show it: ones
// it must mark, with their corrected text, and ones it must leave alone.
// Those examples are its tests (grammar_test.go runs them all), and its
// documentation.
//
// The rules aim to be right when they speak, not to catch everything. A
// wrong underline costs the reader more than a missed one, and the
// tagger is often wrong, so a rule fires only on a pattern that is a
// mistake in nearly every sentence it occurs in, goes by the words
// themselves and what the dictionary says they can be, and uses a tag
// only where a wrong one makes it miss a mistake, not invent one.
package grammar

import (
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"officelite/common/proof/spell"
	"officelite/common/proof/tag"
)

// Issue is one mistake found.
type Issue struct {
	Start, End  int      // the characters [Start, End) of the text
	Rule        string   // the rule's name, to turn it off by
	Title       string   // the rule's title, a few words for a menu
	Message     string   // what is wrong, as a sentence
	Suggestions []string // texts to put in place of the range, best first
}

// Rule is one check.
type Rule struct {
	Name  string // short and stable: "a-an", "should-of"
	Title string // a few words for a menu: "A or an"
	Group string // the heading it is listed under: "Confused words"
	About string // one line saying what it finds
	// Check looks at one sentence and reports what it finds.
	Check func(s *Sentence, report func(Issue))
	// Bad are sentences the rule marks, each with the text it becomes
	// when the first suggestion is taken; Good are sentences it leaves
	// alone, the near misses above all.
	Bad  [][2]string
	Good []string
}

// rules is every rule, in the order they were registered.
var rules []*Rule

// register adds a rule; the rule files call it from init.
func register(r *Rule) { rules = append(rules, r) }

// groups are the rules' groups in the order they are listed, which is
// also who wins when two rules mark the same place: a confused word
// before a missing capital.
var groups = []string{"Confused words", "Agreement", "Verb forms", "Articles", "Typing slips", "Punctuation", "Capitals"}

var ordered sync.Once

// Rules returns every rule, by group, for a settings page.
func Rules() []*Rule {
	ordered.Do(func() {
		sort.SliceStable(rules, func(i, j int) bool {
			return slices.Index(groups, rules[i].Group) < slices.Index(groups, rules[j].Group)
		})
	})
	return rules
}

// Sentence is one sentence as the rules see it.
type Sentence struct {
	Tokens []tag.Token
	Lower  []string // each token in lower case, with a plain apostrophe
	// First reports that the sentence begins its paragraph.
	First bool

	model *tag.Lexical
	dict  *spell.Dict
	text  []rune
}

// Checker checks text. It may be used from several goroutines.
type Checker struct {
	model *tag.Lexical
	dict  *spell.Dict
	off   map[string]bool // rules turned off, by name
}

// New returns a Checker with the rules named in off left out.
func New(off []string) (*Checker, error) {
	m, err := tag.English()
	if err != nil {
		return nil, err
	}
	d, err := spell.English()
	if err != nil {
		return nil, err
	}
	c := &Checker{model: m, dict: d, off: map[string]bool{}}
	for _, name := range off {
		c.off[name] = true
	}
	return c, nil
}

// Check returns the mistakes in s, one paragraph of text, in order.
// Where two overlap, the one that starts first is kept; at one place, the
// one whose rule comes first. If the one dropped asked for a capital on
// the same word (their is → There is), the one kept gives it.
func (c *Checker) Check(s string) []Issue {
	tokens := tag.Tokens(s)
	if len(tokens) == 0 {
		return nil
	}
	text := []rune(s)
	var issues []Issue
	for i, toks := range tag.Sentences(tokens) {
		c.model.Tag(toks)
		sent := &Sentence{Tokens: toks, Lower: make([]string, len(toks)), First: i == 0, model: c.model, dict: c.dict, text: text}
		for k, t := range toks {
			sent.Lower[k] = strings.ReplaceAll(strings.ToLower(t.Text), "’", "'")
		}
		for _, r := range Rules() {
			if c.off[r.Name] {
				continue
			}
			r.Check(sent, func(is Issue) {
				is.Rule, is.Title = r.Name, r.Title
				issues = append(issues, is)
			})
		}
	}
	// In order of place; at one place, in the rules' order.
	sort.SliceStable(issues, func(i, j int) bool { return issues[i].Start < issues[j].Start })
	out := issues[:0]
	for _, is := range issues {
		if len(out) == 0 || is.Start >= out[len(out)-1].End {
			out = append(out, is)
			continue
		}
		if kept := &out[len(out)-1]; is.Rule == "sentence-capital" && is.Start == kept.Start && kept.Rule != is.Rule {
			capital := make([]string, len(kept.Suggestions))
			for k, t := range kept.Suggestions {
				r := []rune(t)
				if len(r) > 0 {
					r[0] = unicode.ToUpper(r[0])
				}
				capital[k] = string(r)
			}
			kept.Suggestions = capital
		}
	}
	return out
}

// Apply returns s with the first suggestion of every issue put in: for
// the rules' examples, and for a "fix all".
func Apply(s string, issues []Issue) string {
	runes := []rune(s)
	for i := len(issues) - 1; i >= 0; i-- {
		is := issues[i]
		if len(is.Suggestions) == 0 {
			continue
		}
		runes = append(runes[:is.Start:is.Start], append([]rune(is.Suggestions[0]), runes[is.End:]...)...)
	}
	return string(runes)
}

// The helpers the rules are written with.

// Len is the number of tokens.
func (s *Sentence) Len() int { return len(s.Tokens) }

// Is reports whether token i, in lower case, is one of words. A position
// outside the sentence is no word.
func (s *Sentence) Is(i int, words ...string) bool {
	if i < 0 || i >= len(s.Lower) {
		return false
	}
	for _, w := range words {
		if s.Lower[i] == w {
			return true
		}
	}
	return false
}

// Tag is token i's part of speech (NN, VBZ), or "" outside the sentence.
func (s *Sentence) Tag(i int) string {
	if i < 0 || i >= len(s.Tokens) {
		return ""
	}
	return s.model.Name(s.Tokens[i].Tag)
}

// HasTag reports whether token i's tag is one of tags; a tag ending in *
// stands for every tag that starts so (VB* is VB, VBD, VBG, VBN, VBP,
// VBZ).
func (s *Sentence) HasTag(i int, tags ...string) bool {
	t := s.Tag(i)
	if t == "" {
		return false
	}
	for _, want := range tags {
		if p, ok := strings.CutSuffix(want, "*"); ok && strings.HasPrefix(t, p) || t == want {
			return true
		}
	}
	return false
}

// Word reports whether token i is a word (it starts with a letter).
func (s *Sentence) Word(i int) bool {
	if i < 0 || i >= len(s.Lower) || s.Lower[i] == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s.Lower[i])
	return unicode.IsLetter(r)
}

// Forms is what the dictionary says token i can be, and whether it has
// the word.
func (s *Sentence) Forms(i int) (spell.Forms, bool) {
	if i < 0 || i >= len(s.Tokens) {
		return 0, false
	}
	return s.dict.Forms(strings.ReplaceAll(s.Tokens[i].Text, "’", "'"))
}

// Touching reports whether token i follows token i-1 with nothing
// between them (don't is do and n't, touching).
func (s *Sentence) Touching(i int) bool {
	return i > 0 && i < len(s.Tokens) && s.Tokens[i].Start == s.Tokens[i-1].End
}

// ClauseStart reports whether token i begins the sentence or a clause of
// it: nothing before it, or a comma, a semicolon, a quotation mark or one
// of a few joining words. A pronoun there is a subject, and what follows
// it is its verb; elsewhere (everything he did went wrong) it may end a
// clause that the next word is no part of. "And" is not among the
// joining words: after it the pronoun may be half a subject (my brother
// and I are). "But" is one unless it means "except" (everyone but you was
// invited).
func (s *Sentence) ClauseStart(i int) bool {
	if s.Is(i-1, "but") {
		return !s.Is(i-2, "everyone", "everybody", "anyone", "anybody", "nobody", "one", "all", "none", "nothing", "anything", "everything", "who", "what", "last", "next")
	}
	return i == 0 || s.Is(i-1, ",", ";", ":", "so", "because", "when", "then", "while", "although", "since", "\"", "“", "‘", "(")
}

// Shouted reports whether the sentence is written in capitals throughout
// (a heading: A NEW HOPE), so that a word in capitals is a word and not an
// abbreviation.
func (s *Sentence) Shouted() bool {
	words := 0
	for i, t := range s.Tokens {
		if !s.Word(i) {
			continue
		}
		if t.Text != strings.ToUpper(t.Text) {
			return false
		}
		if utf8.RuneCountInString(t.Text) > 1 {
			words++
		}
	}
	return words >= 2
}

// Abbreviation reports whether token i is two letters or more, all in
// capitals, in a sentence that is not: IT, FBI, NASA.
func (s *Sentence) Abbreviation(i int) bool {
	if !s.Word(i) {
		return false
	}
	t := s.Tokens[i].Text
	return utf8.RuneCountInString(t) > 1 && t == strings.ToUpper(t) && !s.Shouted()
}

// Code reports whether the sentence reads as code, a formula or a table
// row more than as prose: it has square, curly or angle brackets, an
// equals sign, an underscore, a call (a round bracket right after a
// word: f(x), but not item(s)), a dollar sign that is not a price, or
// two words in capitals as SQL has. The rules about spacing and single
// letters leave such sentences alone. Round brackets with spaces around
// them, prices, and one word in capitals are prose.
func (s *Sentence) Code() bool {
	capitals := 0
	for i, t := range s.Tokens {
		if strings.ContainsAny(t.Text, "{}[]<>=_|\\`^~") {
			return true
		}
		if t.Text == "(" && s.Touching(i) && s.Word(i-1) && !(s.Is(i+1, "s", "es") && s.Is(i+2, ")")) {
			return true
		}
		if strings.Contains(t.Text, "$") && !strings.ContainsAny(t.Text, "0123456789") &&
			!(i+1 < len(s.Tokens) && s.Touching(i+1) && s.HasTag(i+1, "CD")) {
			return true
		}
		if len(t.Text) >= 4 && t.Text == strings.ToUpper(t.Text) && s.Word(i) && !strings.Contains(t.Text, ".") {
			capitals++
		}
	}
	return capitals >= 2
}

// Replace is an Issue for tokens [i, j): they should read as text. The
// capitals of what is replaced are kept (Their is → There is, THEIR IS
// → THERE IS), and so is a typographic apostrophe.
func (s *Sentence) Replace(i, j int, message string, text ...string) Issue {
	is := Issue{Start: s.Tokens[i].Start, End: s.Tokens[j-1].End, Message: message}
	old := string(s.text[is.Start:is.End])
	for _, t := range text {
		t = matchCapital(t, old)
		if strings.Contains(old, "’") {
			t = strings.ReplaceAll(t, "'", "’")
		}
		is.Suggestions = append(is.Suggestions, t)
	}
	return is
}

// matchCapital gives text the capitals of like: all of them if like is
// in capitals, the first letter if like starts with one.
func matchCapital(text, like string) string {
	if text == "" || like == "" || !(like[0] >= 'A' && like[0] <= 'Z') {
		return text
	}
	letters := 0
	for _, r := range like {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	if letters > 1 && like == strings.ToUpper(like) {
		return strings.ToUpper(text)
	}
	if text[0] >= 'a' && text[0] <= 'z' {
		return strings.ToUpper(text[:1]) + text[1:]
	}
	return text
}
