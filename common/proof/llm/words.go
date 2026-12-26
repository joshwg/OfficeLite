package llm

// The words and sentences of a paragraph as the model's edits are counted
// in: the same splitting the grammar research used for scoring (gec.py's
// tokens and sentence split in the research folder), so that marks land
// where the scores were measured. Positions are characters (runes).

import (
	"unicode"
)

// Word is one word (or punctuation mark) as the model reads it.
type Word struct {
	Text       string // with curly quotes made straight, as the training text had them
	Start, End int    // the characters [Start, End) of the text
}

// straight maps the curly quotes to the straight ones, one character for
// one, so that positions in the mapped text are positions in the text.
func straight(r rune) rune {
	switch r {
	case '\u201c', '\u201d':
		return '"'
	case '\u2018', '\u2019':
		return '\''
	}
	return r
}

// pyAlnum reports whether r is a letter or a digit as Python's
// str.isalnum has it (the \w of its regular expressions, less the
// underscore).
func pyAlnum(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// pySpace reports whether r is white space as Python's str.isspace has
// it: Go's, and the four information separators U+001C to U+001F.
func pySpace(r rune) bool { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f }

// Words returns the words of s: runs of letters and digits, with an
// apostrophe inside (don't, o'clock), each other character that is not
// white space on its own. This is gec.py's tokens, the regular
// expression [^\W_]+(?:'[^\W_]+)*|[^\s\w]|_ over s with straight quotes.
func Words(s string) []Word {
	rs := []rune(s)
	for i, r := range rs {
		rs[i] = straight(r)
	}
	var out []Word
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case pyAlnum(r):
			j := i + 1
			for j < len(rs) && pyAlnum(rs[j]) {
				j++
			}
			for j+1 < len(rs) && rs[j] == '\'' && pyAlnum(rs[j+1]) {
				j += 2
				for j < len(rs) && pyAlnum(rs[j]) {
					j++
				}
			}
			out = append(out, Word{string(rs[i:j]), i, j})
			i = j
		case pySpace(r):
			i++
		default: // the underscore, and every other character
			out = append(out, Word{string(r), i, i + 1})
			i++
		}
	}
	return out
}

// Sentence is one sentence of a paragraph: the characters [Start, End).
type Sentence struct{ Start, End int }

// Sentences splits a paragraph where the model's checks split it: at
// white space after . ! or ?, when a capital letter follows, or a
// straight quotation mark or opening bracket and then a capital. This is
// gec.py's split, (?<=[.!?])\s+(?=["'(]?[A-Z]). The white space belongs
// to neither sentence.
func Sentences(s string) []Sentence {
	rs := []rune(s)
	var out []Sentence
	start := 0
	for i := 1; i < len(rs); i++ {
		if !pySpace(rs[i]) || (rs[i-1] != '.' && rs[i-1] != '!' && rs[i-1] != '?') {
			continue
		}
		j := i
		for j < len(rs) && pySpace(rs[j]) {
			j++
		}
		k := j
		if k < len(rs) && (rs[k] == '"' || rs[k] == '\'' || rs[k] == '(') {
			k++
		}
		if k < len(rs) && rs[k] >= 'A' && rs[k] <= 'Z' {
			out = append(out, Sentence{start, i})
			start = j
		}
		i = j - 1
	}
	return append(out, Sentence{start, len(rs)})
}
