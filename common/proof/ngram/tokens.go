// Cutting text into the tokens a model counts. The builder
// (cmd/proofdata) and Predict cut the same way, which matters more than
// cutting well.

package ngram

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kind is what a Token is.
type Kind uint8

const (
	Word  Kind = iota // letters, with apostrophes and hyphens inside
	Num               // a number: 12, 3.5, 1,000, 10:30, 3rd
	Break             // a comma, semicolon, colon, dash or bracket
	Stop              // the end of a sentence or of a paragraph
	Other             // anything else that is not a space: a symbol, B2B
)

// Token is one token of a text.
type Token struct {
	Kind Kind
	Text string // a Word's text, apostrophes made plain; "" for the rest
}

// abbreviations are words whose full stop does not end a sentence, lower
// case.
var abbreviations = map[string]bool{
	"mr": true, "mrs": true, "ms": true, "dr": true, "prof": true, "st": true, "vs": true, "etc": true, "inc": true,
	"ltd": true, "co": true, "jr": true, "sr": true, "gen": true, "col": true, "capt": true, "lt": true,
	"sgt": true, "rev": true, "hon": true, "gov": true, "sen": true, "rep": true, "mt": true, "ft": true, "e.g": true,
	"i.e": true, "eg": true, "ie": true, "cf": true, "jan": true, "feb": true, "aug": true, "sept": true, "sep": true,
	"oct": true, "nov": true, "dec": true,
}

// Tokens cuts s into tokens. open reports that s ends inside a word: its
// last token is then what has been typed of that word so far.
func Tokens(s string) (tokens []Token, open bool) {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case unicode.IsLetter(r):
			j := i + size
			digits := false
			for j < len(s) {
				r2, n := utf8.DecodeRuneInString(s[j:])
				if unicode.IsLetter(r2) || unicode.IsMark(r2) {
					j += n
					continue
				}
				if unicode.IsDigit(r2) {
					digits = true
					j += n
					continue
				}
				// An apostrophe or a hyphen with a letter after it.
				if r2 == '\'' || r2 == '’' || r2 == '-' {
					if r3, _ := utf8.DecodeRuneInString(s[j+n:]); unicode.IsLetter(r3) {
						j += n
						continue
					}
				}
				break
			}
			if digits {
				tokens = append(tokens, Token{Kind: Other})
			} else {
				tokens = append(tokens, Token{Kind: Word, Text: strings.ReplaceAll(s[i:j], "’", "'")})
			}
			// The word may still be growing if nothing follows it, or
			// only an apostrophe or hyphen that a letter may yet follow.
			rest := s[j:]
			open = !digits && (rest == "" || rest == "'" || rest == "’" || rest == "-")
			if open && rest != "" {
				return tokens, true
			}
			i = j
		case unicode.IsDigit(r):
			j := i + size
			for j < len(s) {
				r2, n := utf8.DecodeRuneInString(s[j:])
				if unicode.IsDigit(r2) || unicode.IsLetter(r2) {
					j += n
					continue
				}
				if r2 == '.' || r2 == ',' || r2 == ':' || r2 == '/' || r2 == '-' {
					if r3, _ := utf8.DecodeRuneInString(s[j+n:]); unicode.IsDigit(r3) {
						j += n
						continue
					}
				}
				break
			}
			tokens = append(tokens, Token{Kind: Num})
			i, open = j, false
		case r == '.':
			i += size
			open = false
			// Not the end of a sentence: after an initial or an
			// abbreviation, inside a.m. and U.S., or before a small
			// letter (an ellipsis... like this).
			if n := len(tokens); n > 0 && tokens[n-1].Kind == Word {
				last := tokens[n-1].Text
				if utf8.RuneCountInString(last) == 1 && last != "I" && last != "a" || abbreviations[strings.ToLower(last)] {
					continue
				}
			}
			if r2, _ := utf8.DecodeRuneInString(strings.TrimLeft(s[i:], ". ")); unicode.IsLower(r2) {
				tokens = append(tokens, Token{Kind: Break})
				continue
			}
			tokens = append(tokens, Token{Kind: Stop})
		case r == '!' || r == '?' || r == '\n' || r == '\r' || r == ' ' || r == ' ':
			tokens = append(tokens, Token{Kind: Stop})
			i, open = i+size, false
		case r == ',' || r == ';' || r == ':' || r == '(' || r == ')' || r == '[' || r == ']' || r == '\u2014' || r == '\u2013':
			tokens = append(tokens, Token{Kind: Break})
			i, open = i+size, false
		case unicode.IsSpace(r), r == '"', r == '“', r == '”', r == '‘', r == '’', r == '\'', r == '*', r == '_':
			// Spaces, and quotation marks and emphasis marks, which
			// come and go around the same words.
			i, open = i+size, false
		case r == '-':
			// A spaced or doubled hyphen is a dash.
			if n := len(tokens); n == 0 || tokens[n-1].Kind != Break {
				tokens = append(tokens, Token{Kind: Break})
			}
			i, open = i+size, false
		default:
			tokens = append(tokens, Token{Kind: Other})
			i, open = i+size, false
		}
	}
	// Two stops or two breaks in a row are one.
	out := tokens[:0]
	for _, t := range tokens {
		if n := len(out); n > 0 && t.Kind != Word && t.Kind != Num && t.Kind != Other && out[n-1].Kind == t.Kind {
			continue
		}
		out = append(out, t)
	}
	return out, open
}

// Lower returns word with its first letter small if word is one capital
// letter followed by small ones (The, not I, NASA or McCoy), and whether
// it changed it. It is how a word that starts a sentence is looked up.
func Lower(word string) (string, bool) {
	r, size := utf8.DecodeRuneInString(word)
	if !unicode.IsUpper(r) || size == len(word) {
		return word, false
	}
	for _, r2 := range word[size:] {
		if unicode.IsUpper(r2) {
			return word, false
		}
	}
	return string(unicode.ToLower(r)) + word[size:], true
}
