// Deciding whether one word is spelled correctly: the dictionary, the
// user's own words, and the rules for capitals and apostrophes.
package spell

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Speller checks words against a dictionary in one spelling variant, and
// against the user's dictionary if there is one. It may be used from
// several goroutines.
type Speller struct {
	dict    *Dict
	variant Variant
	user    *UserDict // nil for none
}

// New returns a Speller for one variant (US, GBIse or GBIze) of the
// embedded English dictionary. user may be nil.
func New(variant Variant, user *UserDict) (*Speller, error) {
	d, err := English()
	if err != nil {
		return nil, err
	}
	return &Speller{dict: d, variant: variant, user: user}, nil
}

// Correct reports whether word is spelled correctly. As in Word:
//
//   - a word in the dictionary is correct as written, with a capital
//     first letter (The, at the start of a sentence), or in capitals (THE);
//   - a name is correct only with its capital: London, LONDON, not london;
//     people's names the dictionary lacks come from the names list
//     (names.go: Damron, Peeples, Trantham);
//   - other mixed capitals must match the dictionary exactly (iPhone);
//   - a possessive is correct if the word before the apostrophe is
//     (the dog's, the dogs', James's);
//   - a word with accents is correct if it is correct without them
//     (café, naïve), since the word lists leave them out;
//   - single letters are correct.
//
// A typographic apostrophe (’) counts as a plain one.
func (s *Speller) Correct(word string) bool {
	word = strings.ReplaceAll(word, "’", "'")
	if utf8.RuneCountInString(word) <= 1 {
		return true
	}
	if s.known(word) {
		return true
	}
	// Possessives the dictionary does not list.
	if base, ok := strings.CutSuffix(word, "'s"); ok {
		return s.known(base)
	}
	if base, ok := strings.CutSuffix(word, "'S"); ok {
		return s.known(base)
	}
	if base, ok := strings.CutSuffix(word, "s'"); ok {
		return s.known(base + "s")
	}
	if base, ok := strings.CutSuffix(word, "S'"); ok {
		return s.known(base + "S")
	}
	return false
}

// known is Correct without the possessive rule.
func (s *Speller) known(word string) bool {
	for _, form := range caseForms(word) {
		if s.dict.has(form, s.variant) || (s.user != nil && s.user.Has(form)) {
			return true
		}
	}
	// People's names the dictionary lacks (names.go): Damron, Peeples.
	if isName(word) {
		return true
	}
	// A word in capitals whose dictionary spelling has capitals inside
	// it: IPHONE for iPhone, MCDONALD for McDonald.
	if v, ok := s.dict.mixedCase()[word]; ok && v&byte(s.variant) != 0 {
		return true
	}
	// The word lists spell borrowed words without their accents (cafe,
	// naive), so a word with accents is correct if it is without them.
	if plain := stripAccents(word); plain != word {
		return s.known(plain)
	}
	return false
}

// stripAccents replaces the accented letters unaccent knows by their
// plain letters, keeping capitals, and drops combining accents (the
// separate e and ´ that text copied on a Mac may have for é).
func stripAccents(word string) string {
	ascii := true
	for i := 0; i < len(word); i++ {
		if word[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return word
	}
	return strings.Map(func(r rune) rune {
		if r < utf8.RuneSelf {
			return r
		}
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		if plain := unaccent(unicode.ToLower(r)); plain < utf8.RuneSelf {
			if unicode.IsUpper(r) {
				return unicode.ToUpper(plain)
			}
			return plain
		}
		return r
	}, word)
}

// caseForms lists the dictionary spellings that make word correct: word
// itself, then its lower-case form if word is Capitalised or CAPITALS,
// then its Capitalised form if word is in CAPITALS.
func caseForms(word string) []string {
	forms := []string{word}
	first, size := utf8.DecodeRuneInString(word)
	if !unicode.IsUpper(first) {
		return forms
	}
	rest := word[size:]
	switch {
	case rest == strings.ToLower(rest): // Capitalised
		forms = append(forms, strings.ToLower(word))
	case rest == strings.ToUpper(rest): // CAPITALS
		forms = append(forms, strings.ToLower(word), word[:size]+strings.ToLower(rest))
	}
	return forms
}

// matchCase gives a suggestion the capitals of the word it replaces:
// Teh → The, TEH → THE. A suggestion with capitals of its own (London,
// iPhone) keeps them unless the word was all capitals.
func matchCase(suggestion, word string) string {
	first, size := utf8.DecodeRuneInString(word)
	if !unicode.IsUpper(first) {
		return suggestion
	}
	rest := word[size:]
	if rest != "" && rest == strings.ToUpper(rest) && rest != strings.ToLower(rest) {
		return strings.ToUpper(suggestion)
	}
	if suggestion == strings.ToLower(suggestion) {
		f, n := utf8.DecodeRuneInString(suggestion)
		return string(unicode.ToUpper(f)) + suggestion[n:]
	}
	return suggestion
}
