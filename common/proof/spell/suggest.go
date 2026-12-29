// Suggesting corrections for a misspelled word.
//
// Candidates are found by comparing the word with every dictionary word of
// about its length (about 10 ms; nothing is indexed, see dict.go), keeping
// those within limits.ProofSuggestMaxDistance edits (one more for a long
// word, one for a very short one). They are then ordered by
// a cost that models how words are really mistyped and misspelled, less a
// bonus for common words:
//
//   - swapping two neighbouring letters (teh), doubling or undoubling a
//     letter (occured), and confusing two vowels (seperate) are cheap;
//   - hitting a neighbouring key (QWERTY) is cheaper than any other wrong
//     letter;
//   - a wrong first letter is dear, since people rarely get it wrong.
//
// Words that sound like the misspelling (phonetic.go) are candidates too,
// however many letters differ: physics for fisiks. A word that is two
// words run together (alot, thankyou) also gets the split as a suggestion.
package spell

import (
	"math"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"officelite/common/limits"
)

// The costs of single edits, where a plain wrong, missing or extra letter
// costs 1, and the weight of a word's frequency rank against them. They
// were set with cmd/proofeval on the public misspelling lists; change them
// only with its scores in hand.
const (
	costTranspose = 0.5  // two neighbouring letters swapped
	costDouble    = 0.35 // a letter doubled, or a double letter typed once
	costVowel     = 0.6  // one vowel for another
	costNearKey   = 0.9  // a neighbouring key
	costFirst     = 0.45 // added when the first letters differ
	costSplit     = 2.2  // a missing space

	// splitAtLatest is the place (from 0) the best split into two common
	// words takes among the suggestions if its cost would put it lower,
	// and splitCommonRank the frequency rank both words need for that.
	splitAtLatest   = 2
	splitCommonRank = 14
	costCapital     = 0.7 // added for a name when the word was typed in lower case

	// A candidate that sounds like the word (phonetic.go) costs
	// costSoundsAlike, plus costSoundsStep if its key is one edit off,
	// plus a share of its edit cost so that closer spellings come first.
	costSoundsAlike  = 1.1
	costSoundsStep   = 0.7
	soundsEditWeight = 0.25

	// soundsMaxEdit is the most a sound-alike candidate's edit cost may
	// be, per letter of the longer of the two words.
	soundsMaxEdit = 0.6

	// suggestLongWord is the length from which a word may be one edit
	// further from its suggestions than limits.ProofSuggestMaxDistance.
	suggestLongWord = 8

	// phoneticMaxLenDiff is how much longer or shorter than the word a
	// sound-alike candidate may be, in bytes.
	phoneticMaxLenDiff = 5

	costApostrophe = 0.4  // a missing apostrophe: dont
	rankWeight     = 0.06 // subtracted per frequency rank
	userWordRank   = 12   // the rank a word of the user's dictionary counts as
	unrankedAsRank = 2    // a word the frequency list lacks counts as rare
)

// Suggest returns up to max corrections for word, best first, with the
// capitals of word (Teh gives The). It returns nil for a word it has
// nothing for.
func (s *Speller) Suggest(word string, max int) []string {
	list := s.suggest(word, max)
	// A name typed without its capital (damron) is offered with it, after
	// the first nameSuggestAt dictionary words: more lower-case typing
	// mistakes are surnames by chance (cort for court is the name Cort)
	// than names are typed without their capital, and first place cost
	// 1.6 points of top-1 corrections on Holbrook and 1.9 on aspell.
	r, size := utf8.DecodeRuneInString(word)
	if !unicode.IsLower(r) || max <= 0 {
		return list
	}
	name := string(unicode.ToUpper(r)) + word[size:]
	if !isName(name) || slices.Contains(list, name) {
		return list
	}
	at := min(nameSuggestAt, len(list), max-1)
	list = slices.Insert(list, at, name)
	return list[:min(len(list), max)]
}

// nameSuggestAt is where a capitalised name goes among the suggestions
// for its lower-case spelling.
const nameSuggestAt = 3

// suggest is Suggest without the names list.
func (s *Speller) suggest(word string, max int) []string {
	word = strings.ReplaceAll(word, "’", "'")
	// A possessive: correct the word before the apostrophe.
	for _, suffix := range []string{"'s", "'S", "'"} {
		if base, ok := strings.CutSuffix(word, suffix); ok && base != "" && !s.known(base) {
			list := s.suggest(base, max)
			for i := range list {
				list[i] += suffix
			}
			return list
		}
	}
	n := utf8.RuneCountInString(word)
	if n < 2 || n > limits.ProofMaxWordLen || max <= 0 {
		return nil
	}
	lower := strings.ToLower(word)
	target := []rune(lower)

	type candidate struct {
		text string
		cost float64
	}
	var found []candidate
	maxDist := limits.ProofSuggestMaxDistance
	switch {
	case n <= 3:
		maxDist = 1 // every short word is two edits from many others
	case n >= suggestLongWord:
		maxDist++ // long words are misspelled in more places
	}
	typedKey := phoneticKey(lower)
	keyDist := 0
	if len(typedKey) >= 4 {
		keyDist = 1
	}
	lowerInput := word == lower
	byLen := s.dict.lengths()
	var folded [limits.ProofMaxWordLen * utf8.UTFMax]byte
	for l := 1; l < len(byLen); l++ {
		nearLen := l >= len(lower)-maxDist && l <= len(lower)+maxDist
		if !nearLen && (l < len(lower)-phoneticMaxLenDiff || l > len(lower)+phoneticMaxLenDiff) {
			continue
		}
		for _, i := range byLen[l] {
			if s.dict.flags[i]&byte(s.variant) == 0 || s.dict.flags[i]&FlagNoSuggest != 0 {
				continue
			}
			w := s.dict.word(int(i))
			if len(w) > len(folded) {
				continue
			}
			// Compare without regard to case (ASCII is enough to find
			// the candidates; the cost below is exact).
			f := folded[:len(w)]
			capital := false
			for j, c := range w {
				if 'A' <= c && c <= 'Z' {
					c += 'a' - 'A'
					capital = true
				}
				f[j] = c
			}
			near := nearLen && within(lower, f, maxDist)
			// Sounds alike: the same phonetic key, or for longer
			// keys one that is a single edit away.
			sounds := -1
			if len(typedKey) >= 2 {
				switch k := s.dict.key(int(i)); {
				case string(k) == typedKey:
					sounds = 0
				case keyDist > 0 && within(typedKey, k, keyDist):
					sounds = 1
				}
			}
			if !near && sounds < 0 {
				continue
			}
			text := string(w)
			if text == word {
				continue
			}
			cand := []rune(strings.ToLower(text))
			cost := editCost(target, cand)
			if !near && cost > soundsMaxEdit*float64(longer(len(target), len(cand))) {
				// Alike by its key but with hardly a letter in
				// common: a coincidence, not a spelling by ear.
				continue
			}
			if sounds >= 0 {
				cost = min(cost, costSoundsAlike+costSoundsStep*float64(sounds)+soundsEditWeight*cost)
			}
			if capital && lowerInput {
				cost += costCapital
			}
			rank := int(s.dict.rank[i])
			if rank == 0 {
				rank = unrankedAsRank
			}
			found = append(found, candidate{text, cost - rankWeight*float64(rank)})
		}
	}

	// The user's own words, compared the same way.
	if s.user != nil {
		for _, text := range s.user.Words() {
			if text == word || !within(lower, []byte(strings.ToLower(text)), maxDist) {
				continue
			}
			cost := editCost(target, []rune(strings.ToLower(text)))
			found = append(found, candidate{text, cost - rankWeight*userWordRank})
		}
	}

	// Two words run together. Single letters other than "a" and "I" are
	// left out: almost any word splits into a letter and a word.
	split := candidate{cost: math.Inf(1)}
	for i := 1; i < len(target); i++ {
		left, right := string(target[:i]), string(target[i:])
		if (i == 1 && left != "a" && left != "i") || (i == len(target)-1 && right != "a") {
			continue
		}
		li, ri := s.findFolded(left), s.findFolded(right)
		if li < 0 || ri < 0 {
			continue
		}
		// Both halves must be words in real use: a rare one (ed, ca)
		// is far more likely a coincidence than a missing space.
		rank := min(int(s.dict.rank[li]), int(s.dict.rank[ri]))
		if rank == 0 {
			continue
		}
		c := candidate{string(s.dict.word(li)) + " " + string(s.dict.word(ri)), costSplit - rankWeight*float64(rank)}
		found = append(found, c)
		if rank >= splitCommonRank && c.cost < split.cost {
			split = c
		}
	}

	sort.SliceStable(found, func(i, j int) bool {
		if found[i].cost != found[j].cost {
			return found[i].cost < found[j].cost
		}
		return found[i].text < found[j].text
	})
	// The best split into two common words is always offered, third at
	// the latest: a missing space is a frequent slip (alot, thankyou)
	// however many single words are near.
	if split.text != "" {
		at := slices.IndexFunc(found, func(c candidate) bool { return c.text == split.text })
		if at > splitAtLatest {
			found = slices.Insert(slices.Delete(found, at, at+1), splitAtLatest, split)
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, c := range found {
		text := matchCase(c.text, word)
		if seen[text] || text == word {
			continue
		}
		seen[text] = true
		out = append(out, text)
		if len(out) == max {
			break
		}
	}
	return out
}

// findFolded returns the index of a lower-case word in the Speller's
// variant, trying its Capitalised spelling too (i → I), or -1.
func (s *Speller) findFolded(lower string) int {
	first, size := utf8.DecodeRuneInString(lower)
	for _, form := range []string{lower, string(unicode.ToUpper(first)) + lower[size:]} {
		if i := s.dict.find(form); i >= 0 && s.dict.flags[i]&byte(s.variant) != 0 && s.dict.flags[i]&FlagNoSuggest == 0 {
			return i
		}
	}
	return -1
}

// within reports whether a and b are at most max edits apart, counting a
// swap of neighbours as one edit (Damerau-Levenshtein, in bytes). It gives
// up as soon as a row of the table exceeds max.
func within(a string, b []byte, max int) bool {
	la, lb := len(a), len(b)
	if la-lb > max || lb-la > max {
		return false
	}
	const width = limits.ProofMaxWordLen*utf8.UTFMax + 1
	if la >= width || lb >= width {
		return false
	}
	var rows [3][width]int
	prev2, prev, cur := &rows[0], &rows[1], &rows[2]
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		cur[0] = i
		best := i
		for j := 1; j <= lb; j++ {
			v := prev[j-1]
			if a[i-1] != b[j-1] {
				v++
			}
			v = min(v, prev[j]+1, cur[j-1]+1)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				v = min(v, prev2[j-2]+1)
			}
			cur[j] = v
			best = min(best, v)
		}
		if best > max {
			return false
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[lb] <= max
}

// editCost is the weighted cost of turning the typed word into the
// candidate (both lower case); see the top of the file.
func editCost(typed, cand []rune) float64 {
	lt, lc := len(typed), len(cand)
	rows := make([][]float64, 3)
	for i := range rows {
		rows[i] = make([]float64, lc+1)
	}
	prev2, prev, cur := rows[0], rows[1], rows[2]
	for j := 1; j <= lc; j++ {
		prev[j] = prev[j-1] + insertCost(cand, j-1)
	}
	for i := 1; i <= lt; i++ {
		cur[0] = prev[0] + deleteCost(typed, i-1)
		for j := 1; j <= lc; j++ {
			v := prev[j-1] + substituteCost(typed[i-1], cand[j-1])
			v = min(v, prev[j]+deleteCost(typed, i-1), cur[j-1]+insertCost(cand, j-1))
			if i > 1 && j > 1 && typed[i-1] == cand[j-2] && typed[i-2] == cand[j-1] {
				v = min(v, prev2[j-2]+costTranspose)
			}
			cur[j] = v
		}
		prev2, prev, cur = prev, cur, prev2
	}
	cost := prev[lc]
	if lt > 0 && lc > 0 && typed[0] != cand[0] {
		cost += costFirst
	}
	return cost
}

// deleteCost is the cost of dropping typed[i]: less if it repeats its
// neighbour (occurred typed as occurrred).
func deleteCost(typed []rune, i int) float64 {
	if i > 0 && typed[i] == typed[i-1] {
		return costDouble
	}
	return 1
}

// insertCost is the cost of adding cand[j] to the typed word: less if it
// doubles a letter (occured for occurred) or is an apostrophe (dont).
func insertCost(cand []rune, j int) float64 {
	switch {
	case cand[j] == '\'':
		return costApostrophe
	case j > 0 && cand[j] == cand[j-1]:
		return costDouble
	}
	return 1
}

func substituteCost(typed, cand rune) float64 {
	switch {
	case typed == cand:
		return 0
	case isVowel(typed) && isVowel(cand):
		return costVowel
	case nearKeys(typed, cand):
		return costNearKey
	case unaccent(typed) == unaccent(cand):
		return costDouble // cafe for café
	}
	return 1
}

func isVowel(r rune) bool { return strings.ContainsRune("aeiouy", r) }

// unaccent maps an accented lower-case Latin letter to its plain letter.
// The dictionary has no accents, so this serves the words people type
// (stripAccents) and what they cost against a plain candidate.
func unaccent(r rune) rune {
	const from, to = "àáâãäåçèéêëìíîïñòóôõöøùúûüý", "aaaaaaceeeeiiiinoooooouuuuy"
	if i := strings.IndexRune(from, r); i >= 0 {
		return rune(to[utf8.RuneCountInString(from[:i])])
	}
	return unicode.ToLower(r)
}

// keyRows is the QWERTY layout, for nearKeys.
var keyRows = [...]string{"qwertyuiop", "asdfghjkl", "zxcvbnm"}

// keyAt is each letter's row and column.
var keyAt = func() (at [26][2]int8) {
	for row, keys := range keyRows {
		for col, k := range keys {
			at[k-'a'] = [2]int8{int8(row), int8(col)}
		}
	}
	return
}()

// nearKeys reports whether two letters are neighbours on a QWERTY
// keyboard: next to each other in a row, or touching in adjacent rows
// (each row sits about half a key right of the one above).
func nearKeys(a, b rune) bool {
	if a < 'a' || a > 'z' || b < 'a' || b > 'z' {
		return false
	}
	ka, kb := keyAt[a-'a'], keyAt[b-'a']
	dr, dc := int(kb[0]-ka[0]), int(kb[1]-ka[1])
	switch dr {
	case 0:
		return dc == 1 || dc == -1
	case 1: // b is in the row below a
		return dc == 0 || dc == -1
	case -1:
		return dc == 0 || dc == 1
	}
	return false
}

// longer is the larger of two lengths (Suggest has a parameter named max).
func longer(a, b int) int {
	if a > b {
		return a
	}
	return b
}
