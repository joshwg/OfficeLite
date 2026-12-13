// Package tag splits English text into sentences and tokens and gives
// each token its part of speech. The grammar checker's rules are written
// over its output.
//
// Tokens follow the conventions of the Penn Treebank, so that the rules
// can speak of the parts of a contraction: punctuation marks are
// tokens of their own, a hyphen between words is one too (well - known),
// and contractions come apart at the clitic: do n't, I 'm, the dog 's,
// can not. Positions are counted in characters (runes), as in package
// text.
package tag

import (
	"strings"
	"unicode"
)

// Token is one token of a text.
type Token struct {
	Start, End int    // the characters [Start, End) of the text
	Text       string // the token as written
	Tag        Tag    // its part of speech, once tagged
}

// Tokens splits s into tokens, in order.
func Tokens(s string) []Token {
	var out []Token
	runes := []rune(s)
	for i := 0; i < len(runes); {
		if isGap(runes[i]) {
			i++
			continue
		}
		// One chunk: a run without white space.
		j := i
		for j < len(runes) && !isGap(runes[j]) {
			j++
		}
		out = appendChunk(out, runes, i, j)
		i = j
	}
	return out
}

// isGap reports whether r separates chunks: white space, the mark of an
// object in the text (U+FFFC), or a character with no width that a file
// may carry (a byte-order mark, a zero-width space).
func isGap(r rune) bool {
	return unicode.IsSpace(r) || r == 0xFFFC || r == 0xFEFF || r == 0x200B
}

// appendChunk adds the tokens of runes[from:to], a run without white
// space.
func appendChunk(out []Token, runes []rune, from, to int) []Token {
	add := func(a, b int) {
		if b > a {
			out = append(out, Token{Start: a, End: b, Text: string(runes[a:b])})
		}
	}
	chunk := string(runes[from:to])
	// An address, a file name or a word written with periods (Ph.D.) is
	// one token, whatever is in it. A trailing mark is not part of it.
	whole := 0
	for end := to; end > from && whole == 0; end-- {
		if wholeWords[strings.ToLower(string(runes[from:end]))] {
			whole = end
		}
		if !strings.ContainsRune(".,;:!?)]}\"'’”", runes[end-1]) {
			break
		}
	}
	if whole > 0 || isAddress(chunk) || isDottedName(chunk) {
		end := to
		for end > from && strings.ContainsRune(".,;:!?)]}\"'’”", runes[end-1]) {
			end--
		}
		if whole > 0 {
			end = whole
		}
		add(from, end)
		for k := end; k < to; k++ {
			add(k, k+1)
		}
		return out
	}
	for i := from; i < to; {
		r := runes[i]
		switch {
		case isWordRune(r):
			j := wordEnd(runes, i, to)
			// The period of an abbreviation belongs to it: Dr., Inc.
			if j < to && runes[j] == '.' && isAbbreviation(string(runes[i:j])) {
				j++
			}
			out = appendWord(out, runes, i, j)
			i = j
		case r == '.' || r == '!' || r == '?' || r == '-' || r == '*' || r == '_' || r == '=':
			// A run of one mark is one token: ..., --, !!! (and ! with
			// ? in any mix: ?!)
			j := i
			for j < to && (runes[j] == r || (r == '!' || r == '?') && (runes[j] == '!' || runes[j] == '?')) {
				j++
			}
			add(i, j)
			i = j
		default:
			add(i, i+1)
			i++
		}
	}
	return out
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

func isApostrophe(r rune) bool { return r == '\'' || r == '’' }

// isAddress reports whether a run without white space is an internet
// address: it has "://" or an @ between word characters, or starts with
// www.
func isAddress(chunk string) bool {
	if strings.Contains(chunk, "://") || strings.HasPrefix(strings.ToLower(chunk), "www.") {
		return true
	}
	at := strings.IndexByte(chunk, '@')
	return at > 0 && at < len(chunk)-1 && strings.Contains(chunk[at:], ".")
}

// isDottedName reports whether a run without white space is a file or
// host name: letters, digits and - _ with a period inside, the last part
// two to four letters (report.docx, example.com). A capital after the
// period makes it two sentences with the space left out.
func isDottedName(chunk string) bool {
	chunk = strings.TrimRight(chunk, ".,;:!?)]}\"'’”")
	dot := strings.LastIndexByte(chunk, '.')
	if dot <= 0 || len(chunk)-dot-1 < 2 || len(chunk)-dot-1 > 4 {
		return false
	}
	for i, r := range chunk {
		switch {
		case i > dot && !unicode.IsLower(r) && !unicode.IsDigit(r):
			return false
		case !isWordRune(r) && r != '.' && r != '-' && r != '_':
			return false
		}
	}
	return unicode.IsLetter(rune(chunk[dot+1])) && !strings.Contains(chunk, "..")
}

// wordEnd returns the end of the word starting at i: letters, digits and
// marks, with these inside it when a word character follows: an
// apostrophe (don't, o'clock), a period or comma between digits (3.5,
// 1,000), a period after a single letter (U.S., e.g.), and a slash or
// colon between digits (1/2, 10:30).
func wordEnd(runes []rune, i, to int) int {
	j := i
	for j < to {
		r := runes[j]
		switch {
		case isWordRune(r):
			j++
			continue
		case j+1 < to && isWordRune(runes[j+1]):
			next, prev := runes[j+1], runes[j-1]
			digits := unicode.IsDigit(prev) && unicode.IsDigit(next)
			switch {
			case isApostrophe(r) && unicode.IsLetter(next),
				(r == '.' || r == ',' || r == '/' || r == ':') && digits,
				r == '.' && unicode.IsLetter(prev) && unicode.IsLetter(next) && (j-2 < i || !isWordRune(runes[j-2])):
				j++
				continue
			}
		case r == '.' && j-1 >= i && unicode.IsLetter(runes[j-1]) && (j-2 < i || runes[j-2] == '.') && j > i+1:
			// The last period of an abbreviation of single letters
			// (U.S.) belongs to it.
			j++
		}
		break
	}
	return j
}

// clitics are the endings a contraction is split at, lower case, longest
// first.
var clitics = []string{"n't", "'ll", "'re", "'ve", "'s", "'m", "'d"}

// appendWord adds the tokens of the word runes[a:b]: the word, or its
// parts when it is a contraction.
func appendWord(out []Token, runes []rune, a, b int) []Token {
	w := strings.ReplaceAll(strings.ToLower(string(runes[a:b])), "’", "'")
	cut := b
	switch {
	case w == "cannot":
		cut = a + 3
	default:
		for _, c := range clitics {
			if n := len(c); len(w) > n && strings.HasSuffix(w, c) {
				cut = b - n // the clitics are ASCII: n bytes are n runes
				break
			}
		}
	}
	if cut > a {
		out = append(out, Token{Start: a, End: cut, Text: string(runes[a:cut])})
	}
	if cut < b {
		out = append(out, Token{Start: cut, End: b, Text: string(runes[cut:b])})
	}
	return out
}

// abbreviations end in a period that belongs to them, lower case and
// without the period. Those marked false are abbreviations only with a
// capital (Gen. Smith, Mar. 3), being ordinary words otherwise (the gen,
// to mar).
var abbreviations = map[string]bool{
	"mr": true, "mrs": true, "ms": true, "dr": true, "prof": true, "sr": true, "jr": true,
	"vs": true, "etc": true, "inc": true, "ltd": true, "corp": true, "approx": true, "dept": true,
	"st": false, "co": false, "jan": false, "feb": false, "mar": false, "apr": false, "jun": false, "jul": false,
	"aug": false, "sep": false, "sept": false, "oct": false, "nov": false, "dec": false, "gen": false,
	"col": false, "lt": false, "sgt": false, "rev": false, "hon": false, "gov": false, "sen": false, "rep": false,
}

// isAbbreviation reports whether a word, as written, takes a period as
// part of it.
func isAbbreviation(w string) bool {
	anyCase, ok := abbreviations[strings.ToLower(w)]
	return ok && (anyCase || unicode.IsUpper([]rune(w)[0]))
}

// wholeWords are written with periods inside and are one token each,
// lower case.
var wholeWords = map[string]bool{
	"ph.d.": true, "ph.d": true, "e.g.": true, "i.e.": true, "a.m.": true, "p.m.": true, "m.d.": true,
	"b.a.": true, "m.a.": true, "b.sc.": true, "m.sc.": true, "u.s.a.": true, "d.c.": true,
}

// endsSentenceToo are abbreviations a sentence often ends with, so that
// a sentence does start after them when a word that starts sentences
// follows: "... and so on, etc. The shop ..."
var endsSentenceToo = map[string]bool{
	"etc.": true, "inc.": true, "ltd.": true, "co.": true, "jr.": true, "sr.": true, "corp.": true,
	"u.s.": true, "u.k.": true, "u.s.a.": true, "a.m.": true, "p.m.": true, "d.c.": true, "ph.d.": true,
}

// sentenceStarters are words that begin sentences far more often than
// they follow an abbreviation as part of a name.
var sentenceStarters = map[string]bool{
	"The": true, "A": true, "An": true, "He": true, "She": true, "It": true, "We": true, "They": true, "I": true,
	"This": true, "That": true, "These": true, "Those": true, "There": true, "But": true, "And": true, "So": true,
	"If": true, "When": true, "In": true, "On": true, "At": true, "For": true, "You": true, "My": true, "Our": true,
	"His": true, "Her": true, "Their": true, "However": true, "Then": true, "What": true, "Why": true, "How": true,
}

// beforeNumber are abbreviations that a number follows: p. 5, No. 7.
var beforeNumber = map[string]bool{
	"p": true, "pp": true, "no": true, "nos": true, "vol": true, "ch": true, "fig": true, "sec": true,
	"art": true, "para": true, "eq": true, "ex": true, "op": true, "cf": true, "ca": true,
}

// Sentences cuts tokens into sentences: after a full stop, question mark
// or exclamation mark (and any closing quotation marks or brackets after
// it) when the next token starts with a capital letter, a digit or an
// opening quotation mark. A full stop does not end a sentence after an
// initial (George W. Bush, J. K. Rowling) or before a number it
// introduces (p. 5), an ellipsis never does, and an abbreviation that
// keeps its period does only if it is one that sentences end with and a
// word that starts sentences follows (etc. The shop). The slices share
// tokens' memory.
func Sentences(tokens []Token) [][]Token {
	var out [][]Token
	start := 0
	cut := func(end int) {
		out = append(out, tokens[start:end])
		start = end
	}
	for i := 0; i < len(tokens); i++ {
		t := tokens[i].Text
		if t == "" {
			continue
		}
		// An abbreviation with its period, then a sentence starter.
		if endsSentenceToo[strings.ToLower(t)] && i+1 < len(tokens) && sentenceStarters[tokens[i+1].Text] {
			cut(i + 1)
			continue
		}
		if !strings.ContainsRune(".!?", rune(t[0])) || strings.Trim(t, ".!?") != "" || strings.HasPrefix(t, "..") {
			continue
		}
		end := i + 1
		for end < len(tokens) && isCloser(tokens[end].Text) && tokens[end].Start == tokens[end-1].End {
			end++
		}
		if end < len(tokens) {
			next := tokens[end].Text
			if !startsSentence(next) {
				continue
			}
			if t == "." && i > start && tokens[i-1].End == tokens[i].Start && tokens[i-1].Text != "" {
				prev := tokens[i-1].Text
				// An initial: one capital letter, with a name or
				// another initial after it, and before it a name, an
				// initial or nothing.
				if r := []rune(prev); len(r) == 1 && unicode.IsUpper(r[0]) && unicode.IsUpper([]rune(next)[0]) && !sentenceStarters[next] {
					if i-1 == start || tokens[i-2].Text == "." || tokens[i-2].Text != "" && unicode.IsUpper([]rune(tokens[i-2].Text)[0]) {
						continue
					}
					// The first of two initials, after any word: by E. B.
					// White.
					if len([]rune(next)) == 1 && end+1 < len(tokens) && tokens[end+1].Text == "." {
						continue
					}
				}
				if beforeNumber[strings.ToLower(prev)] && unicode.IsDigit([]rune(next)[0]) {
					continue
				}
			}
		}
		cut(end)
		i = end - 1
	}
	if start < len(tokens) {
		out = append(out, tokens[start:])
	}
	return out
}

func isCloser(t string) bool {
	return t == `"` || t == "'" || t == "”" || t == "’" || t == ")" || t == "]"
}

func startsSentence(t string) bool {
	if t == "" {
		return false
	}
	r := []rune(t)[0]
	return unicode.IsUpper(r) || unicode.IsDigit(r) || strings.ContainsRune("\"'“‘([", r)
}
