// Package text splits a paragraph into the words a spelling checker
// looks at, and marks the stretches it should leave alone (internet
// addresses, file names, identifiers, anything with a symbol in it).
//
// Positions are counted in characters (runes), as WordLite's document
// model and Gio's editors count them, not in bytes.
package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Word is one word of a text.
type Word struct {
	Start, End int    // the characters [Start, End) of the text
	Text       string // the word as written
	HasDigit   bool   // B2B, mp3, 21st
	Upper      bool   // all capitals, two letters or more: NASA
	Literal    bool   // part of an address, file name or identifier
	Special    bool   // notation: a symbol against it (y=mx+b, f(x), R&D, fs/2, U+FFFC)
}

// Words returns the words of s in order. A word is a run of letters and
// digits, starting with one; an apostrophe (' or ’) between letters is
// part of the word (don't, o'clock), and so is one after a final s (the
// dogs' bowls) unless an opening quotation mark earlier in the text is
// waiting to be closed ('my friends'). A hyphen ends a word, so
// well-known is two.
//
// Words inside a stretch without spaces that reads as something other
// than prose are marked Literal: an address (https://example.com,
// www.example.com, jo@example.com), a file name or dotted name
// (report.docx, example.com, e.g.), a path or an identifier (C:\Users,
// max_len).
//
// A word that is part of a notation, a formula or code rather than prose
// is marked Special (see notationAround): one with a maths, currency or
// code symbol against it (y=mx+b, R&D, $x, x^2), a bracket opened straight
// after it or closed straight before it (f(x), H(s), a[i]), a slash with
// a digit on its other side (fs/2, 1/f), a private-use character (Symbol
// font) or U+FFFC, which stands for an object or for text in a symbol font
// or in subscript inside a word. A mark after a word leaves it a word: a
// footnote star, ®, ™, °, a dagger, a plural "(s)" or "(es)", a closing
// bracket or quotation mark.
func Words(s string) []Word {
	var words []Word
	pos := 0           // character index of the start of the current chunk
	openQuote := false // a ' or ‘ has opened a quotation that is not closed yet
	for len(s) > 0 {
		// One chunk: a run without white space.
		space := strings.IndexFunc(s, unicode.IsSpace)
		chunk := s
		if space >= 0 {
			chunk = s[:space]
		}
		if chunk != "" {
			words, openQuote = appendChunk(words, chunk, pos, openQuote)
			pos += utf8.RuneCountInString(chunk)
		}
		if space < 0 {
			break
		}
		_, size := utf8.DecodeRuneInString(s[space:])
		s = s[space+size:]
		pos++
	}
	return words
}

// appendChunk adds the words of one run without white space, which starts
// at character pos. openQuote tells whether a single quotation mark is
// open on entry, and the second result whether one is on return.
func appendChunk(words []Word, chunk string, pos int, openQuote bool) ([]Word, bool) {
	literal := isLiteral(chunk)
	runes := []rune(chunk)
	for i := 0; i < len(runes); {
		r := runes[i]
		// A word starts with a letter or digit: a lone combining mark
		// (the parts of a keycap emoji) is not one.
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			switch {
			case (r == '\'' || r == '‘') && (i == 0 || !isWordRune(runes[i-1])):
				openQuote = true
			case isApostrophe(r):
				openQuote = false // a closing mark
			}
			i++
			continue
		}
		start := i
		w := Word{Literal: literal}
		letters, uppers := 0, 0
		for i < len(runes) {
			r = runes[i]
			switch {
			case unicode.IsDigit(r):
				w.HasDigit = true
			case unicode.IsLetter(r):
				letters++
				if unicode.IsUpper(r) {
					uppers++
				}
			case unicode.IsMark(r):
			case isApostrophe(r) && i+1 < len(runes) && unicode.IsLetter(runes[i+1]):
				// An apostrophe inside the word.
			case isApostrophe(r) && !openQuote && (runes[i-1] == 's' || runes[i-1] == 'S') &&
				(i+1 == len(runes) || !isWordRune(runes[i+1])):
				// The plural possessive: dogs'.
				i++
				goto done
			default:
				goto done
			}
			i++
		}
	done:
		w.Special = notationAround(runes, start, i)
		w.Start, w.End = pos+start, pos+i
		w.Text = string(runes[start:i])
		w.Upper = letters >= 2 && uppers == letters
		words = append(words, w)
	}
	return words, openQuote
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

func isApostrophe(r rune) bool { return r == '\'' || r == '’' }

// isLiteral reports whether a run without white space is an address, a
// file or dotted name, a path or an identifier.
func isLiteral(chunk string) bool {
	if strings.Contains(chunk, "://") || strings.ContainsAny(chunk, "@_\\") {
		return true
	}
	lower := strings.ToLower(chunk)
	if strings.HasPrefix(lower, "www.") {
		return true
	}
	// A dot, or a slash that begins a path, with a letter or digit on
	// both sides: example.com, report.docx, e.g., 3.5mm, usr/lib/x. A
	// single slash between two words (and/or) is prose.
	runes := []rune(chunk)
	slashes := 0
	for i := 1; i+1 < len(runes); i++ {
		inside := isWordRune(runes[i-1]) && isWordRune(runes[i+1])
		switch {
		case runes[i] == '.' && inside:
			return true
		case runes[i] == '/' && inside:
			slashes++
		}
	}
	return slashes >= 2 || (slashes == 1 && strings.HasPrefix(chunk, "/"))
}

// notationAround reports whether the word runes[a:b] of a run without
// white space is part of a notation (see Words).
func notationAround(runes []rune, a, b int) bool {
	at := func(i int) rune {
		if i < 0 || i >= len(runes) {
			return 0
		}
		return runes[i]
	}
	before, after := at(a-1), at(b)
	switch {
	case notation(before), notation(after):
		return true
	case isOpen(before) && isWordRune(at(a-2)): // the x of f(x)
		return true
	case isClose(before) && a >= 2: // the b of (a)b
		return true
	case isOpen(after) && !pluralMark(runes, a, b): // the f of f(x), the H of H(s)
		return true
	case isClose(after) && isWordRune(at(b+1)): // the a of (a)b
		return true
	case before == '/' && unicode.IsDigit(at(a-2)), after == '/' && unicode.IsDigit(at(b+1)): // 1/f, fs/2
		return true
	}
	return false
}

// notation reports whether r is a character of a notation rather than of
// prose: a maths sign or modifier (= + < > ^ ~ ±), a currency sign, one of
// # % & _ \, a private-use character (a Symbol-font character a file kept
// as U+F0xx) or U+FFFC. Marks written after words (® ™ ° * †) are not.
func notation(r rune) bool {
	switch {
	case r == 0:
		return false
	case unicode.In(r, unicode.Sm, unicode.Sk, unicode.Sc, unicode.Co):
		return true
	}
	return strings.ContainsRune("#%&_\\\uFFFC", r)
}

func isOpen(r rune) bool  { return r == '(' || r == '[' || r == '{' }
func isClose(r rune) bool { return r == ')' || r == ']' || r == '}' }

// pluralMark reports whether the bracket after the word runes[a:b] opens
// a plural ending, "(s)" or "(es)", at the end of the run: word(s),
// box(es). After a single letter it is a function's argument: H(s).
func pluralMark(runes []rune, a, b int) bool {
	rest := string(runes[b:])
	if b-a < 2 {
		return false
	}
	for _, m := range []string{"(s)", "(es)", "(S)", "(ES)"} {
		if strings.HasPrefix(rest, m) {
			next, _ := utf8.DecodeRuneInString(rest[len(m):])
			return len(rest) == len(m) || !isWordRune(next)
		}
	}
	return false
}
