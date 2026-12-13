// Agreement between a noun subject and its verb, the rule that leans
// hardest on the tagger: it has to know a noun from a verb, and a
// singular from a plural.

package grammar

import (
	"strings"

	"officelite/common/proof/spell"
)

func init() {
	register(&Rule{
		Name: "noun-agreement", Title: "Verb and subject", Group: "Agreement",
		About: "A verb form that does not go with the noun before it: the dogs is, this list are.",
		Check: nounAgreement,
		Bad: [][2]string{
			{"The dogs is hungry.", "The dogs are hungry."},
			{"This list are long.", "This list is long."},
			{"My friends was late.", "My friends were late."},
			{"This book have many pages.", "This book has many pages."},
			{"These students does not study.", "These students do not study."},
		},
		Good: []string{
			"The dogs are hungry.", "The list is long.", "The police are here.", "The news is bad.", "The series is long.",
			"The people are kind.", "The staff are on strike.", "The data are clear.", "The list of items is long.",
			"The man with the dogs is here.", "The fish are biting.", "Mathematics is hard.", "The United States is large.",
			"What the dogs want is food.", "The children are asleep.", "My glasses are broken.", "The sheep are grazing.",
			"The team are playing well.", "The species is rare.", "The means are there.", "One of the dogs is sick.",
			"The physics is sound.", "The gas is off.", "The Times is published in London.", "The club are delighted.",
			"The bacteria are resistant.", "A handful are missing.", "The unemployed are offered training.",
			"This sometimes is the case.", "The summons was served on Monday.", "The latter probably are older.",
		},
	})
}

// Nouns whose number their ending does not show, or that take either
// verb.
var (
	eitherNumber = []string{
		"police", "staff", "people", "data", "fish", "sheep", "deer", "team", "family", "government", "committee",
		"company", "band", "crowd", "class", "group", "public", "party", "board", "media", "majority", "number", "couple", "pair", "rest",
		"audience", "jury", "council", "crew", "press", "series", "species", "means", "news", "headquarters", "aircraft",
		"lot", "bunch", "variety", "range", "set", "kind", "sort", "type", "half", "none", "all", "most", "some", "any",
		"handful", "dozen", "total", "minority", "third", "quarter", "fraction", "proportion", "percentage", "host", "score",
	}
	// Singular nouns that end in -s. Words in -ics, -ss, -us and -is are
	// left alone without a list.
	singularInS = []string{
		"news", "series", "species", "states", "nations", "this", "thus", "gas", "bus", "summons", "crossroads", "barracks",
		"works", "headquarters", "gallows", "innings", "lens", "corps", "chassis", "diabetes", "measles", "mumps", "rabies",
		"shingles", "billiards", "darts", "dominoes", "whereabouts", "savings", "means", "shambles", "kudos", "chaos",
		"sometimes", "towards", "besides", "afterwards", "always", "perhaps", "upstairs", "downstairs", "indoors", "outdoors",
	}
)

func nounAgreement(s *Sentence, report func(Issue)) {
	// The subject is the noun phrase that starts the sentence: a
	// determiner, any adjectives, one noun in small letters (not a name:
	// The Times is), and then the verb at once. Anything longer (the list
	// of items, the man with the dogs) has a head this rule cannot find.
	if s.Len() < 3 || !s.Is(0, "the", "this", "that", "these", "those", "my", "your", "his", "her", "our", "their", "a", "an") {
		return
	}
	n := 1
	for n < s.Len() && s.HasTag(n, "JJ", "JJR", "JJS") {
		n++
	}
	if n >= s.Len()-1 || !s.HasTag(n, "NN", "NNS") || !s.Word(n) || s.Touching(n+1) || s.Tokens[n].Text != s.Lower[n] && !s.Shouted() {
		return
	}
	noun := s.Lower[n]
	f, known := s.Forms(n)
	if !known || s.Is(n, eitherNumber...) {
		return
	}
	right := ""
	switch {
	// A plural in -s that the dictionary makes from its singular: the
	// dogs is.
	case f&spell.FormS != 0 && strings.HasSuffix(noun, "s") && s.HasTag(n, "NNS") && !s.Is(n, singularInS...) &&
		!strings.HasSuffix(noun, "ics") && !strings.HasSuffix(noun, "ss") && !strings.HasSuffix(noun, "us") && !strings.HasSuffix(noun, "is"):
		right = map[string]string{"is": "are", "was": "were", "has": "have", "does": "do"}[s.Lower[n+1]]
	// A singular, only after a word that says so (this book have, a dog
	// are) and when the dictionary has its plural in -s, so that it is a
	// noun that counts: after "the" or "my" a singular noun for a body of
	// people takes either verb (the club are, the cast are), and no list
	// of them is complete.
	case f&spell.FormS == 0 && !strings.HasSuffix(noun, "s") && s.HasTag(n, "NN") && s.Is(0, "this", "a", "an") && s.hasPlural(noun):
		right = map[string]string{"are": "is", "were": "was", "have": "has", "do": "does"}[s.Lower[n+1]]
	}
	if right == "" {
		return
	}
	report(s.Replace(n+1, n+2, "Use \""+right+"\" with \""+s.Tokens[n].Text+"\".", right))
}

// hasPlural reports whether the dictionary has noun's plural in -s or
// -es.
func (s *Sentence) hasPlural(noun string) bool {
	for _, p := range []string{noun + "s", noun + "es"} {
		if f, ok := s.dict.Forms(p); ok && f&spell.FormS != 0 {
			return true
		}
	}
	return false
}
