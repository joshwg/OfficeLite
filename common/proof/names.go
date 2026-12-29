// Surnames the names list lacks, recognised by the words around them:
// Kris Konklin, Mr. Konklin, B. Murmann, Pelgrom et al., Murmann, B.,
// Jan van der Tuijl. A capitalised word the checker does not know is left
// unmarked there, as a name; anywhere else (Konklin alone, or at the
// start of a sentence) it is still marked. The names list itself is the
// spell package's (spell/names.go).

package proof

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"officelite/common/proof/spell"
	"officelite/common/proof/text"
)

// titles are the words a surname follows (Mr. Konklin, Professor Pelgrom),
// with or without a full stop.
var titles = []string{"Mr", "Mrs", "Ms", "Mx", "Miss", "Dr", "Prof", "Professor", "Sir", "Dame", "Lord", "Lady",
	"Rev", "Fr", "Capt", "Col", "Gen", "Sgt", "Lt", "Hon", "Judge", "Justice", "Senator", "Sen", "Rep", "Gov",
	"President", "Mayor", "Doctor", "Mister", "Aunt", "Uncle"}

// particles are the small words inside surnames: van der Tuijl, de la Cruz.
var particles = []string{"van", "von", "der", "den", "de", "da", "di", "du", "la", "le", "del", "della", "ten", "ter", "bin", "ibn", "al", "el"}

// nameInContext reports whether word i, a word the checker does not know,
// stands where a surname does. runes is the paragraph's text, which the
// words' offsets count in.
func nameInContext(runes []rune, words []text.Word, i int) bool {
	w := words[i].Text
	gap := func(a, b int) string { return string(runes[words[a].End:words[b].Start]) }
	if slices.Contains(particles, w) {
		// The particle itself (der in Jan van der Tuijl): capitalised
		// words on both sides, past any other particles.
		k := i - 1
		for k >= 0 && slices.Contains(particles, words[k].Text) && gap(k, k+1) == " " {
			k--
		}
		j := i + 1
		for j < len(words) && slices.Contains(particles, words[j].Text) && gap(j-1, j) == " " {
			j++
		}
		return k >= 0 && j < len(words) && gap(k, k+1) == " " && gap(j-1, j) == " " &&
			nameShaped(words[k].Text) && nameShaped(words[j].Text)
	}
	if !nameShaped(w) {
		return false
	}
	if i > 0 {
		prev := words[i-1].Text
		switch g := gap(i-1, i); {
		case g == " " && (spell.GivenName(prev) || slices.Contains(titles, prev)):
			return true // Kris Konklin, Professor Pelgrom
		case g == ". " && slices.Contains(titles, prev):
			return true // Mr. Konklin
		case g == ". " && initial(prev):
			return true // B. Murmann
		}
		// Jan van der Tuijl: particles back to a capitalised word.
		k := i - 1
		for k >= 0 && slices.Contains(particles, words[k].Text) && gap(k, k+1) == " " {
			k--
		}
		if k >= 0 && k < i-1 && gap(k, k+1) == " " && nameShaped(words[k].Text) {
			return true
		}
	}
	if i+2 < len(words) && words[i+1].Text == "et" && words[i+2].Text == "al" && gap(i, i+1) == " " && gap(i+1, i+2) == " " {
		return true // Pelgrom et al.
	}
	if i+1 < len(words) && gap(i, i+1) == ", " && initial(words[i+1].Text) &&
		words[i+1].End < len(runes) && runes[words[i+1].End] == '.' {
		return true // Murmann, B.
	}
	return false
}

// nameShaped reports whether w looks like a name: letters (an apostrophe
// inside, a possessive at the end) starting with a capital, the rest not
// all capitals unless the whole word is (KONKLIN).
func nameShaped(w string) bool {
	w = strings.TrimSuffix(strings.TrimSuffix(strings.ReplaceAll(w, "’", "'"), "'s"), "'")
	first, n := utf8.DecodeRuneInString(w)
	if !unicode.IsUpper(first) || utf8.RuneCountInString(w) < 2 {
		return false
	}
	for _, r := range w[n:] {
		if !unicode.IsLetter(r) && r != '\'' {
			return false
		}
	}
	return true
}

// initial reports whether w is one capital letter (the B of B. Murmann).
func initial(w string) bool {
	r, n := utf8.DecodeRuneInString(w)
	return n == len(w) && unicode.IsUpper(r)
}
