// Package proof checks the text of documents as it is typed. This file is
// its whole interface: a Checker takes the plain text of one paragraph
// (or cell, or text field) and returns the Issues in it, each a range of
// characters to underline; Suggest then gives the corrections for one of
// them, when the user asks.
//
// So far it checks spelling (packages text and spell). Grammar checking
// and text prediction will sit behind the same interface. The package
// uses no network and no user interface, so it runs unchanged in the
// desktop and browser builds and in tests.
//
// How to use it from an editor:
//
//   - make one Checker per window (they share the dictionary, which is
//     loaded once), with the user's UserDict;
//   - call Check for a paragraph whenever its text changes, on any
//     goroutine, and draw the Issues;
//   - on a right-click inside an Issue, call Suggest with its Word;
//   - "Ignore All" is IgnoreAll; "Add to Dictionary" is the UserDict's Add.
package proof

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"officelite/common/limits"
	"officelite/common/proof/grammar"
	"officelite/common/proof/spell"
	"officelite/common/proof/text"
)

// Lang names a proofing language, with the tags Word and .docx files use.
type Lang string

const (
	EnglishUS       Lang = "en-US"          // color, organize
	EnglishGB       Lang = "en-GB"          // colour, organise
	EnglishGBOxford Lang = "en-GB-oxendict" // colour, organize
)

// Langs lists the languages that can be checked, with the names to show.
var Langs = []struct {
	Lang Lang
	Name string
}{
	{EnglishUS, "English (United States)"},
	{EnglishGB, "English (United Kingdom)"},
	{EnglishGBOxford, "English (United Kingdom, -ize spelling)"},
}

// Kind is what sort of problem an Issue is.
type Kind uint8

const (
	Spelling Kind = iota // a word that is not in the dictionary
	Grammar              // a mistake a rule of package grammar found
)

// Issue is one problem found in a text.
type Issue struct {
	Start, End int // the characters [Start, End) of the text
	Kind       Kind
	Word       string // the text of the range; for Spelling, give it to Suggest and IgnoreAll

	// For Grammar: the rule's name and its title for a menu, what is
	// wrong as a sentence, and the texts to put in place of the range,
	// best first.
	Rule        string
	Title       string
	Message     string
	Suggestions []string
}

// Options are the user's settings.
type Options struct {
	Lang Lang

	// IgnoreUpper leaves words in capitals alone (NASA, HTML).
	IgnoreUpper bool
	// IgnoreDigits leaves words with digits alone (B2B, mp3).
	IgnoreDigits bool
	// IgnoreLiterals leaves internet addresses, file names, paths and
	// identifiers alone.
	IgnoreLiterals bool

	// Grammar also runs the grammar rules (package grammar), but for
	// those named in RulesOff, which is their names with commas between
	// (a string, so that Options can be compared).
	Grammar  bool
	RulesOff string

	// NoSpelling leaves spelling out: for a Checker that is wanted for
	// its grammar only.
	NoSpelling bool
}

// DefaultOptions are the settings of a new installation: Word's defaults.
func DefaultOptions() Options {
	return Options{Lang: EnglishUS, IgnoreUpper: true, IgnoreDigits: true, IgnoreLiterals: true, Grammar: true}
}

// Checker checks text with one set of options. Its methods may be called
// from several goroutines.
type Checker struct {
	opts    Options
	speller *spell.Speller
	grammar *grammar.Checker // nil unless opts.Grammar
	// modelOff are the grammar model's kinds turned off ("model:" and
	// the kind, as in opts.RulesOff).
	modelOff map[string]bool

	mu      sync.RWMutex
	ignored map[string]struct{} // IgnoreAll words, until the Checker is dropped
}

// NewChecker returns a Checker. user is the user's dictionary, or nil.
func NewChecker(opts Options, user *spell.UserDict) (*Checker, error) {
	variant, ok := variantOf(opts.Lang)
	if !ok {
		return nil, fmt.Errorf("proof: no dictionary for language %q", opts.Lang)
	}
	sp, err := spell.New(variant, user)
	if err != nil {
		return nil, err
	}
	c := &Checker{opts: opts, speller: sp, ignored: map[string]struct{}{}}
	if opts.Grammar {
		if c.grammar, err = grammar.New(strings.Split(opts.RulesOff, ",")); err != nil {
			return nil, err
		}
		c.modelOff = map[string]bool{}
		for _, name := range strings.Split(opts.RulesOff, ",") {
			if strings.HasPrefix(name, "model:") {
				c.modelOff[name] = true
			}
		}
	}
	return c, nil
}

// Options returns the options the Checker was made with.
func (c *Checker) Options() Options { return c.opts }

// Check returns the issues in s, in order. The text should be one
// paragraph as the reader sees it: without hidden or deleted text, with
// anything that is not text (a picture, a field) replaced by a space or
// by U+FFFC.
func (c *Checker) Check(s string) []Issue {
	if text.CodeLine(s) {
		return nil // a line of a program listing: identifiers, not words
	}
	var issues []Issue
	words := text.Words(s)
	var runes []rune // s as characters, made if a hyphenated word or a name needs it
	for i, w := range words {
		if c.opts.NoSpelling || !c.wrong(w) || inContext(words, i) {
			continue
		}
		// A surname where the words around it say so (names.go).
		if runes == nil {
			runes = []rune(s)
		}
		if nameInContext(runes, words, i) {
			continue
		}
		// A word the dictionary only has with its hyphen: Wi-Fi.
		if i+1 < len(words) && words[i+1].Start == w.End+1 || i > 0 && words[i-1].End == w.Start-1 {
			if runes == nil {
				runes = []rune(s)
			}
			if c.hyphenated(runes, words, i) {
				continue
			}
		}
		issues = append(issues, Issue{Start: w.Start, End: w.End, Kind: Spelling, Word: w.Text})
	}
	if c.grammar == nil {
		return issues
	}
	// Grammar issues go in among the spelling ones, in order; one that
	// touches a misspelled word is left out, since the word may not be
	// what the rule took it for.
	found := c.grammar.Check(s)
	if extra := c.modelIssues(s, found); len(extra) > 0 {
		found = append(found, extra...)
		sort.SliceStable(found, func(i, j int) bool { return found[i].Start < found[j].Start })
	}
	if len(found) == 0 {
		return issues
	}
	if runes == nil {
		runes = []rune(s)
	}
	spelling := issues
	issues = make([]Issue, 0, len(spelling)+len(found))
	k := 0
	for _, g := range found {
		for k < len(spelling) && spelling[k].End <= g.Start {
			issues = append(issues, spelling[k])
			k++
		}
		if k < len(spelling) && spelling[k].Start < g.End {
			continue
		}
		issues = append(issues, Issue{Start: g.Start, End: g.End, Kind: Grammar, Word: string(runes[g.Start:g.End]),
			Rule: g.Rule, Title: g.Title, Message: g.Message, Suggestions: g.Suggestions})
	}
	return append(issues, spelling[k:]...)
}

// inContext reports whether word i is correct only where it stands: a
// unit symbol written after a number (10 ns, 5 mV, 3 dB), or a word of a
// Latin phrase within that phrase (et al, de facto, mens rea).
func inContext(words []text.Word, i int) bool {
	w := words[i]
	if i > 0 && spaced(words[i-1], w) && isNumber(words[i-1].Text) && unitSymbol(w.Text) {
		return true
	}
	for _, p := range phraseIndex[strings.ToLower(w.Text)] {
		first := i - p.at
		if first < 0 || first+len(p.words) > len(words) {
			continue
		}
		match := true
		for k, pw := range p.words {
			x := words[first+k]
			if !strings.EqualFold(x.Text, pw) || k > 0 && !spaced(words[first+k-1], x) {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// spaced reports whether word b follows word a with one character, a
// space or a hyphen, between them (a 3-ns delay, vis-à-vis).
func spaced(a, b text.Word) bool { return b.Start == a.End+1 }

// phrases are the Latin and French phrases of English prose whose words
// the dictionary does not have alone. Each such word is correct only
// within its phrase, so that "rea" or "de" typed for "are" or "be" is
// still marked.
var phrases = []string{
	"et al", "a fortiori", "a posteriori", "a priori", "ab initio", "ad infinitum", "ad nauseam",
	"amicus curiae", "bona fide", "bona fides", "bona vacantia", "caveat emptor", "ceteris paribus",
	"de facto", "de jure", "de minimis", "de novo", "en banc", "ex officio", "ex parte",
	"forum non conveniens", "in camera", "in limine", "in personam", "in silico", "in toto",
	"in vitro", "in vivo", "inter alia", "inter vivos", "ipso facto", "mala fide", "mea culpa",
	"mens rea", "modus operandi", "mutatis mutandis", "nolo contendere", "nunc pro tunc",
	"obiter dictum", "pari passu", "per annum", "per curiam", "per diem", "per se", "prima facie",
	"pro bono", "pro forma", "pro rata", "pro se", "quantum meruit", "qui tam", "ratio decidendi",
	"res ipsa loquitur", "res judicata", "stare decisis", "sub judice", "sub rosa", "sui generis",
	"terra incognita", "ultra vires", "vis a vis", "vis à vis", "voir dire",
}

// phraseIndex maps each word of the phrases to where it stands in them.
var phraseIndex = func() map[string][]phrasePlace {
	m := map[string][]phrasePlace{}
	for _, p := range phrases {
		words := strings.Fields(p)
		for k, w := range words {
			m[w] = append(m[w], phrasePlace{words, k})
		}
	}
	return m
}()

// phrasePlace is a phrase and the place of one of its words in it.
type phrasePlace struct {
	words []string
	at    int
}

// units are the unit symbols accepted after a number, with or without an
// SI prefix (unitPrefixes): SI units and the others engineers write.
var units = map[string]bool{
	"m": true, "g": true, "s": true, "A": true, "K": true, "mol": true, "cd": true,
	"V": true, "W": true, "F": true, "H": true, "J": true, "C": true, "S": true, "T": true, "N": true,
	"Pa": true, "Wb": true, "Wh": true, "VA": true, "var": true, "eV": true, "Hz": true, "Ohm": true,
	"L": true, "l": true, "rad": true, "sr": true, "lm": true, "lx": true, "Gy": true, "Sv": true, "Bq": true,
	"b": true, "B": true, "bps": true, "Bps": true, "sps": true, "Sps": true, "flops": true, "FLOPS": true,
	"dB": true, "dBm": true, "dBc": true, "dBi": true, "dBV": true, "dBW": true, "dBu": true, "dBFS": true, "VAr": true,
	"bar": true, "atm": true, "Torr": true, "psi": true, "rpm": true, "ppm": true, "ppb": true,
	"min": true, "h": true, "d": true, "yr": true, "mph": true, "ft": true, "lb": true, "lbs": true, "oz": true,
}

// unitPrefixes are the SI prefixes, micro written u as on a keyboard.
const unitPrefixes = "qryzafpnumcdhkMGTPEZYRQ"

// unitSymbol reports whether w is a unit symbol: a unit, or an SI prefix
// and a unit (ns, kOhm, GHz, MSps).
func unitSymbol(w string) bool {
	if units[w] {
		return true
	}
	return len(w) > 1 && strings.IndexByte(unitPrefixes, w[0]) >= 0 && units[w[1:]] ||
		strings.HasPrefix(w, "da") && units[w[2:]]
}

// prefixes are the prefixes that are written with a hyphen before a word
// (pre-existing, non-smoker) without being words themselves.
var prefixes = map[string]bool{
	"anti": true, "bi": true, "co": true, "de": true, "inter": true, "intra": true,
	"macro": true, "micro": true, "mid": true, "multi": true, "neo": true, "non": true,
	"pre": true, "pseudo": true, "quasi": true, "re": true, "semi": true, "tri": true,
	"un": true,
}

// hyphenated reports whether word i is correct together with the word
// joined to it by a hyphen, before or after, or is a prefix joined to the
// word after it.
func (c *Checker) hyphenated(runes []rune, words []text.Word, i int) bool {
	if i+1 < len(words) && words[i+1].Start == words[i].End+1 && isHyphen(runes[words[i].End]) &&
		prefixes[strings.ToLower(words[i].Text)] {
		return true
	}
	for _, pair := range [][2]int{{i, i + 1}, {i - 1, i}} {
		if pair[0] < 0 || pair[1] >= len(words) {
			continue
		}
		a, b := words[pair[0]], words[pair[1]]
		if b.Start == a.End+1 && isHyphen(runes[a.End]) &&
			c.speller.Correct(string(runes[a.Start:a.End])+"-"+string(runes[b.Start:b.End])) {
			return true
		}
	}
	return false
}

// isHyphen reports whether r is a hyphen: the keyboard's, or the hyphen
// and non-breaking hyphen that Word inserts.
func isHyphen(r rune) bool { return r == '-' || r == '\u2010' || r == '\u2011' }

// latin reports whether every letter of w is in the Latin script. Words
// in other scripts are not English and are left alone.
func latin(w string) bool {
	for _, r := range w {
		if unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) {
			return false
		}
	}
	return true
}

// wrong reports whether a word is to be marked as misspelled. A word
// with a special character in its run (text.Word.Special) or a letter of
// another script is never marked, whatever the options.
func (c *Checker) wrong(w text.Word) bool {
	switch {
	case w.Special,
		w.Literal && c.opts.IgnoreLiterals,
		w.Upper && c.opts.IgnoreUpper,
		utf8.RuneCountInString(w.Text) > limits.ProofMaxWordLen,
		!latin(w.Text):
		return false
	case w.HasDigit:
		if c.opts.IgnoreDigits || isNumber(w.Text) {
			return false
		}
	}
	c.mu.RLock()
	_, ignored := c.ignored[plainApostrophe(w.Text)]
	c.mu.RUnlock()
	return !ignored && !c.speller.Correct(w.Text)
}

// plainApostrophe replaces the typographic apostrophe by the plain one.
func plainApostrophe(w string) string { return strings.ReplaceAll(w, "’", "'") }

// isNumber reports whether a word with digits is a number, a correct
// ordinal or a decade: 2024, 1st, 22nd, 113TH, 1990s.
func isNumber(w string) bool {
	if strings.IndexFunc(w, func(r rune) bool { return !unicode.IsDigit(r) }) < 0 {
		return true // digits of any script
	}
	w = strings.ToLower(w)
	digits := strings.TrimRight(w, "abcdefghijklmnopqrstuvwxyz")
	suffix := w[len(digits):]
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		return false
	}
	if suffix == "s" && len(digits) >= 2 && digits[len(digits)-1] == '0' {
		return true // the 90s, the 1920s
	}
	want := "th"
	if n := len(digits); n < 2 || digits[n-2] != '1' { // 11th, 12th, 13th
		switch digits[n-1] {
		case '1':
			want = "st"
		case '2':
			want = "nd"
		case '3':
			want = "rd"
		}
	}
	return suffix == want
}

// Suggest returns corrections for a misspelled word, best first: at most
// limits.ProofMaxSuggestions, and none if it has nothing good. It takes
// about 10 ms, so call it when the user asks, not for every Issue.
func (c *Checker) Suggest(word string) []string {
	return c.speller.Suggest(word, limits.ProofMaxSuggestions)
}

// IgnoreAll makes Check pass this word, with exactly these capitals, from
// now on. It lasts as long as the Checker; nothing is saved.
func (c *Checker) IgnoreAll(word string) {
	c.mu.Lock()
	c.ignored[plainApostrophe(word)] = struct{}{}
	c.mu.Unlock()
}
