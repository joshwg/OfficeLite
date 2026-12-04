// A phonetic key for English words: a short code that is the same for
// words that sound alike, so that Suggest can find "physics" for
// "fisiks", which is too many letters away to find by counting edits.
//
// The key is a simplified Metaphone (Lawrence Philips, 1990). Vowels are
// dropped except at the start of a word, where any vowel becomes A;
// consonants that sound the same share a letter (c, k and q are K; f, v
// and ph are F; s and z are S); silent letters go (knight, lamb, wrong);
// X stands for the sh sound (sh, ch, -tion) and 0 for th. It only has to
// be right often enough to rank candidates: nothing depends on its being
// the true pronunciation.
package spell

import "strings"

// phoneticKey returns the key of a word. It looks only at the letters a
// to z, in either case.
func phoneticKey(word string) string {
	// Lower-case ASCII letters only.
	w := make([]byte, 0, len(word))
	for i := 0; i < len(word); i++ {
		c := word[i]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if 'a' <= c && c <= 'z' {
			w = append(w, c)
		}
	}
	if len(w) == 0 {
		return ""
	}
	// Silent first letters.
	switch {
	case hasPrefix(w, "kn"), hasPrefix(w, "gn"), hasPrefix(w, "pn"), hasPrefix(w, "wr"), hasPrefix(w, "ps"):
		w = w[1:]
	case hasPrefix(w, "wh"):
		w = append([]byte{'w'}, w[2:]...)
	case w[0] == 'x':
		w[0] = 's'
	}

	at := func(i int) byte {
		if i < 0 || i >= len(w) {
			return 0
		}
		return w[i]
	}
	vowel := func(c byte) bool { return c != 0 && strings.IndexByte("aeiouy", c) >= 0 }
	soft := func(c byte) bool { return c == 'e' || c == 'i' || c == 'y' }

	key := make([]byte, 0, len(w))
	emit := func(c byte) {
		if len(key) == 0 || key[len(key)-1] != c {
			key = append(key, c)
		}
	}
	for i := 0; i < len(w); i++ {
		c := w[i]
		switch c {
		case 'a', 'e', 'i', 'o', 'u':
			if i == 0 {
				emit('A')
			}
		case 'y':
			if i == 0 && vowel(at(1)) {
				emit('Y')
			} else if i == 0 {
				emit('A')
			}
		case 'b':
			if !(at(i-1) == 'm' && i == len(w)-1) { // lamb
				emit('B')
			}
		case 'c':
			switch {
			case at(i+1) == 'h':
				if at(i-1) == 's' || at(i+2) == 'r' { // school, chrome
					emit('K')
				} else {
					emit('X')
				}
				i++
			case soft(at(i + 1)):
				emit('S')
			default:
				emit('K')
			}
		case 'd':
			if at(i+1) == 'g' && soft(at(i+2)) { // edge
				emit('J')
				i++
			} else {
				emit('T')
			}
		case 'g':
			switch {
			case at(i+1) == 'h':
				switch {
				case vowel(at(i+2)) && i == 0: // ghost
					emit('K')
				case i+2 == len(w) && at(i-1) == 'u' && (at(i-2) == 'o' || at(i-2) == 'a'): // tough, laugh
					emit('F')
				} // otherwise silent: night
				i++
			case at(i+1) == 'n' && (i+2 == len(w) || (i+3 == len(w) && at(i+2) == 's')): // sign, signs
			case soft(at(i + 1)):
				emit('J')
			default:
				emit('K')
			}
		case 'h':
			if vowel(at(i+1)) && (i == 0 || vowel(at(i-1))) { // hat, ahead
				emit('H')
			}
		case 'k':
			if at(i-1) != 'c' {
				emit('K')
			}
		case 'p':
			if at(i+1) == 'h' {
				emit('F')
				i++
			} else {
				emit('P')
			}
		case 'q':
			emit('K')
		case 's':
			switch {
			case at(i+1) == 'h':
				emit('X')
				i++
			case at(i+1) == 'c' && at(i+2) == 'h':
				emit('S')
				emit('K')
				i += 2
			case at(i+1) == 'i' && (at(i+2) == 'o' || at(i+2) == 'a'): // mission
				emit('X')
			case at(i+1) == 'c' && soft(at(i+2)): // science
				emit('S')
				i++
			default:
				emit('S')
			}
		case 't':
			switch {
			case at(i+1) == 'h':
				emit('0')
				i++
			case at(i+1) == 'i' && (at(i+2) == 'o' || at(i+2) == 'a'): // nation
				emit('X')
			case at(i+1) == 'c' && at(i+2) == 'h': // catch
			default:
				emit('T')
			}
		case 'v', 'f':
			emit('F')
		case 'w':
			if vowel(at(i + 1)) {
				emit('W')
			}
		case 'x':
			emit('K')
			emit('S')
		case 'z':
			emit('S')
		case 'j':
			emit('J')
		default: // l m n r
			emit(c - 'a' + 'A')
		}
	}
	return string(key)
}

func hasPrefix(w []byte, p string) bool { return len(w) >= len(p) && string(w[:len(p)]) == p }
