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
		About: "A verb form that does not go with the noun before it: the dogs is, the list are.",
		Check: nounAgreement,
		Bad: [][2]string{
			{"The dogs is hungry.", "The dogs are hungry."},
			{"The list are long.", "The list is long."},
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
	}
	singularInS = []string{"news", "series", "species", "mathematics", "physics", "economics", "politics", "ethics", "athletics", "gymnastics", "states", "nations", "this", "thus", "gas", "bus", "class", "glass", "boss", "process", "business", "address", "success", "access", "progress", "analysis", "basis", "crisis", "thesis"}
)

func nounAgreement(s *Sentence, report func(Issue)) {
	// The subject is the noun phrase that starts the sentence: a
	// determiner, any adjectives, one noun, and then the verb at once.
	// Anything longer (the list of items, the man with the dogs) has a
	// head this rule cannot find.
	if s.Len() < 3 || !s.Is(0, "the", "this", "that", "these", "those", "my", "your", "his", "her", "our", "their", "a", "an") {
		return
	}
	n := 1
	for n < s.Len() && s.HasTag(n, "JJ", "JJR", "JJS") {
		n++
	}
	if n >= s.Len()-1 || !s.HasTag(n, "NN", "NNS") || !s.Word(n) || s.Touching(n+1) {
		return
	}
	noun := s.Lower[n]
	f, known := s.Forms(n)
	if !known || s.Is(n, eitherNumber...) {
		return
	}
	plural := f&spell.FormS != 0 && strings.HasSuffix(noun, "s") && !s.Is(n, singularInS...) && s.HasTag(n, "NNS")
	singular := f&spell.FormS == 0 && !strings.HasSuffix(noun, "s") && s.HasTag(n, "NN") && !s.Is(0, "these", "those")
	right := ""
	switch {
	case plural:
		right = map[string]string{"is": "are", "was": "were", "has": "have", "does": "do"}[s.Lower[n+1]]
	case singular:
		right = map[string]string{"are": "is", "were": "was", "have": "has", "do": "does"}[s.Lower[n+1]]
	}
	if right == "" {
		return
	}
	report(s.Replace(n+1, n+2, "Use \""+right+"\" with \""+s.Tokens[n].Text+"\".", right))
}
