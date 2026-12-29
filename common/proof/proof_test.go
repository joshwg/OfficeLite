package proof

import (
	"fmt"
	"reflect"
	"sync"
	"testing"

	"officelite/common/proof/grammar"
	"officelite/common/proof/spell"
)

func checker(t *testing.T, opts Options, user *spell.UserDict) *Checker {
	t.Helper()
	c, err := NewChecker(opts, user)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// flagged returns the words Check marks.
func flagged(c *Checker, s string) []string {
	var words []string
	for _, is := range c.Check(s) {
		words = append(words, is.Word)
	}
	return words
}

func TestCheck(t *testing.T) {
	c := checker(t, DefaultOptions(), nil)
	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"The quick brown fox jumps over the lazy dog.", nil},
		{"Teh quick brwon fox.", []string{"Teh", "brwon"}},
		{"It was'nt a well-known occurence, and/or a mistaek.", []string{"was'nt", "occurence", "mistaek"}},
		{"“Don’t,” she said. ‘Why not?’ The dogs' bowls; James's hat.", nil},
		// Left alone by default: capitals, digits, addresses, file names.
		{"NASA XYZZY sent mp3 files via B2B to jo@exmaple.com, see https://exmaple.com/teh or reprot.docx.", nil},
		{"The 1st, 2nd, 3rd, 11th, 22nd and 101st of 2024.", nil},
		{"A picture \ufffc and x = y.", nil},
		{"london and paris", []string{"london", "paris"}},
		// Prefixes written with a hyphen are not words on their own.
		{"A pre-existing, non-smoking, Un-American co-op; but pre and un alone, and pre-exsting.", []string{"pre", "un", "exsting"}},
		// A quotation in single marks is not a possessive.
		{"She called them 'my freinds' yesterday.", []string{"freinds"}},
		// Other scripts, emoji and combining marks are left alone.
		{"你好 Привет مرحبا नमस्ते #\ufe0f\u20e3 cafe\u0301 naïve", nil},
		// Word's own hyphens join words too.
		{"Wi\u2011Fi and pre\u2010existing", nil},
		// A word the dictionary has only with its hyphen.
		{"Wi-Fi, WI-FI and a Wi-Fi-enabled dropdown, but not Wi or Fi or wi-fi.", []string{"Wi", "Fi", "wi", "fi"}},
		// Anything with a special character in it is left alone, whole and
		// in part: formulas, symbols, objects and symbol-font text (U+FFFC).
		// Unit symbols after a number, and "et al", are correct only there.
		{"A 10 ns edge, 3.3 mV, 50 kOhm, 2 GSps, a 3-ns delay, 12 dBm and 5 ppm; Murmann et al. found it, but ns, et and al alone are marked, and 10 nx is too.",
			[]string{"ns", "et", "al", "nx"}}, // Murmann before et al. is a name (names.go)
		// Latin phrases: each word only within its phrase, in any case.
		{"Prima facie, a priori and de facto, the claim is per se valid; mens rea, vis-à-vis and IN VITRO too. But rea, de and facie alone are marked.",
			[]string{"rea", "de", "facie"}},
		{"Teh formula y=mxx+bq, f(xyzq), µAmpz, Δtq, R&Dq, fsq/2 and C\ufffc\ufffc stay; teh is marked.", []string{"Teh", "teh"}},
		// A line of code is left alone; a list item with a semicolon is not.
		{"vdd = 1.8; ibias = vdd*fac;", nil},
		{"for ibias = ib", nil},
		{"teh first item;", []string{"teh"}},
		// A mark after a word does not hide a misspelling.
		{"A wrod* and a recieved® item(s), but item(s) and box(es) are fine.", []string{"wrod", "recieved"}},
	}
	for _, tc := range tests {
		if got := flagged(c, tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Check(%q) marks %v, want %v", tc.in, got, tc.want)
		}
	}
}

// Ranges count characters and give back the word.
func TestCheckRanges(t *testing.T) {
	c := checker(t, DefaultOptions(), nil)
	const s = "Café “naïve” wrod, and anohter \u2014 wörrd."
	runes := []rune(s)
	issues := c.Check(s)
	var got []string
	for _, is := range issues {
		if is.Kind != Spelling {
			t.Errorf("kind %v", is.Kind)
		}
		if text := string(runes[is.Start:is.End]); text != is.Word {
			t.Errorf("range [%d,%d) is %q, Word is %q", is.Start, is.End, text, is.Word)
		}
		got = append(got, fmt.Sprintf("%s@%d", is.Word, is.Start))
	}
	if want := []string{"wrod@13", "anohter@23", "wörrd@33"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestOptions(t *testing.T) {
	strict := checker(t, Options{Lang: EnglishUS}, nil)
	if got, want := flagged(strict, "XYZZY mp33x at exmaple.com 22th 21st 2024 2ND the 1990s IPHONE ١٢٣"), []string{"XYZZY", "mp33x", "exmaple", "22th"}; !reflect.DeepEqual(got, want) {
		t.Errorf("with nothing ignored: %v, want %v", got, want)
	}
	if got := flagged(strict, "y=mxx+bq f(xyzq) fsq/2"); got != nil {
		t.Errorf("with nothing ignored, special characters: %v", got)
	}
	if got := flagged(checker(t, Options{Lang: EnglishGB}, nil), "colour color organise organize"); !reflect.DeepEqual(got, []string{"color", "organize"}) {
		t.Errorf("en-GB marks %v", got)
	}
	if got := flagged(checker(t, Options{Lang: EnglishGBOxford}, nil), "colour color organise organize"); !reflect.DeepEqual(got, []string{"color", "organise"}) {
		t.Errorf("en-GB-oxendict marks %v", got)
	}
	if _, err := NewChecker(Options{Lang: "tlh"}, nil); err == nil {
		t.Error("an unknown language was accepted")
	}
	for _, l := range Langs {
		if _, err := NewChecker(Options{Lang: l.Lang}, nil); err != nil {
			t.Errorf("%s: %v", l.Lang, err)
		}
	}
}

func TestIgnoreAndUserDict(t *testing.T) {
	user, _ := spell.LoadUserDict("")
	c := checker(t, DefaultOptions(), user)
	const s = "Zorblax met zorblax and Frobni."
	if got := flagged(c, s); len(got) != 3 {
		t.Fatalf("marks %v", got)
	}
	c.IgnoreAll("zorblax") // with exactly these capitals
	c.IgnoreAll("xqzorb’s")
	if got := flagged(c, "xqzorb's xqzorb’s Xqzorb's"); !reflect.DeepEqual(got, []string{"Xqzorb's"}) {
		t.Errorf("IgnoreAll with an apostrophe: %v", got)
	}
	if got := flagged(c, s); !reflect.DeepEqual(got, []string{"Zorblax", "Frobni"}) {
		t.Errorf("after IgnoreAll: %v", got)
	}
	user.Add("Frobni")
	if got := flagged(c, s); !reflect.DeepEqual(got, []string{"Zorblax"}) {
		t.Errorf("after Add: %v", got)
	}
	// Another window's Checker shares the user dictionary, not the ignores.
	if got := flagged(checker(t, DefaultOptions(), user), s); !reflect.DeepEqual(got, []string{"Zorblax", "zorblax"}) {
		t.Errorf("second checker: %v", got)
	}
}

func TestSuggest(t *testing.T) {
	c := checker(t, DefaultOptions(), nil)
	if got := c.Suggest("recieve"); len(got) == 0 || got[0] != "receive" || len(got) > 8 {
		t.Errorf("Suggest(recieve) = %v", got)
	}
}

func TestIsNumber(t *testing.T) {
	for w, want := range map[string]bool{
		"1": true, "2024": true, "1st": true, "2nd": true, "3rd": true, "4th": true, "11th": true, "12th": true,
		"13th": true, "21st": true, "112th": true, "101st": true, "22th": false, "1nd": false, "11st": false,
		"mp3": false, "3d": false, "1sts": false, "1ST": true, "2ND": true, "1990s": true, "90s": true, "1995s": false,
		"5s": false, "١٢٣": true,
	} {
		if got := isNumber(w); got != want {
			t.Errorf("isNumber(%q) = %v", w, got)
		}
	}
}

// Check, Suggest and IgnoreAll may run together (go test -race).
func TestConcurrent(t *testing.T) {
	user, _ := spell.LoadUserDict("")
	c := checker(t, DefaultOptions(), user)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 50 {
				c.Check("Teh quick brwon fox and zorblax.")
				switch (i + j) % 10 {
				case 0:
					c.Suggest("brwon")
				case 1:
					c.IgnoreAll("zorblax")
				case 2:
					user.Add(fmt.Sprintf("word%d", j))
				}
			}
		}()
	}
	wg.Wait()
}

func BenchmarkCheck(b *testing.B) {
	c, _ := NewChecker(DefaultOptions(), nil)
	const para = "The club met on Tuesday to review the budget for the coming year. After a long " +
		"discussion, the members agreed that the first priority should be to repair the roof of the main " +
		"hall before the winter. The treasurer said that there was enough money in the reserve fund."
	for b.Loop() {
		c.Check(para)
	}
}

// TestGrammarOption checks that grammar issues come with the spelling
// ones only when asked for, in order, with their rule, message and
// corrections, and that a rule's find on a misspelled word is left out.
func TestGrammarOption(t *testing.T) {
	const s = "Their is a apple and a teh, i think. Its a zorblax."
	opts := DefaultOptions()
	opts.Grammar = false
	for _, is := range checker(t, opts, nil).Check(s) {
		if is.Kind != Spelling {
			t.Fatalf("grammar is off, but got %+v", is)
		}
	}
	opts = DefaultOptions()
	// Without spelling, and with a rule turned off.
	opts.NoSpelling, opts.RulesOff = true, "a-an,lowercase-i"
	var only []string
	for _, is := range checker(t, opts, nil).Check(s) {
		only = append(only, is.Rule)
	}
	if !reflect.DeepEqual(only, []string{"their-there", "its-its"}) {
		t.Errorf("grammar only, two rules off: %v", only)
	}
	c := checker(t, DefaultOptions(), nil)
	var got []string
	last := 0
	runes := []rune(s)
	for _, is := range c.Check(s) {
		if is.Start < last || string(runes[is.Start:is.End]) != is.Word {
			t.Errorf("issue out of order, or its Word is not its range: %+v", is)
		}
		last = is.End
		switch is.Kind {
		case Spelling:
			got = append(got, "spelling:"+is.Word)
		case Grammar:
			if is.Message == "" || len(is.Suggestions) == 0 {
				t.Errorf("grammar issue without message or suggestion: %+v", is)
			}
			got = append(got, is.Rule+":"+is.Word+">"+is.Suggestions[0])
		}
	}
	want := []string{"their-there:Their>There", "a-an:a>an", "spelling:teh", "lowercase-i:i>I", "its-its:Its>It's", "spelling:zorblax"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	// A rule's find that touches a misspelled word is left out: "greyer"
	// is a British spelling, misspelled for this checker, and the rules
	// alone mark "more greyer".
	const grey = "This is more greyer now."
	rules, err := grammar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	if found := rules.Check(grey); len(found) != 1 || found[0].Rule != "double-comparative" {
		t.Fatalf("the rules alone on %q: %+v", grey, found)
	}
	if issues := c.Check(grey); len(issues) != 1 || issues[0].Kind != Spelling || issues[0].Word != "greyer" {
		t.Errorf("%q: %+v", grey, issues)
	}
}
