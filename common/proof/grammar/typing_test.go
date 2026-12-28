package grammar

import (
	"testing"
	"unicode/utf8"
)

// TestEveryPrefix checks every rule example as it is typed, cut after
// each character: WordLite checks the sentence under the cursor at every
// keystroke, so a rule must hold up on a sentence that is only begun.
// "Your" alone, the start of "Your welcome.", crashed WordLite on
// 2026-12-28: the rule read the second word before counting the words.
func TestEveryPrefix(t *testing.T) {
	c, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range Rules() {
		var texts []string
		for _, ex := range r.Bad {
			texts = append(texts, ex[0], ex[1])
		}
		texts = append(texts, r.Good...)
		for _, text := range texts {
			for n := range len(text) + 1 {
				if !utf8.ValidString(text[:n]) {
					continue
				}
				func() {
					defer func() {
						if p := recover(); p != nil {
							t.Errorf("%s: %q panics: %v", r.Name, text[:n], p)
						}
					}()
					c.Check(text[:n])
				}()
			}
		}
	}
}

// FuzzCheck runs the checker on any text, from the rules' examples:
// nothing may panic, and every issue lies within the text.
//
//	systemd-run --user --scope -p MemoryMax=8G go test ./common/proof/grammar -run '^$' -fuzz FuzzCheck -parallel 4 -fuzztime 5m
func FuzzCheck(f *testing.F) {
	for _, r := range Rules() {
		for _, ex := range r.Bad {
			f.Add(ex[0])
		}
		for _, ex := range r.Good {
			f.Add(ex)
		}
	}
	c, err := New(nil)
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, text string) {
		for _, is := range c.Check(text) {
			if is.Start < 0 || is.End > len(text) || is.Start > is.End {
				t.Errorf("%s: issue %d-%d outside %q", is.Rule, is.Start, is.End, text)
			}
		}
	})
}
