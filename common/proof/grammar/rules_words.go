// Rules about single words and pairs of words that are confused.

package grammar

import (
	"slices"
	"strings"
	"unicode"

	"officelite/common/proof/spell"
)

func init() {
	register(&Rule{
		Name: "repeated-word", Title: "Repeated word", Group: "Typing slips",
		About: "A small word typed twice in a row: the the, of of.",
		Check: repeatedWord,
		Bad: [][2]string{
			{"I went to the the shop.", "I went to the shop."},
			{"It is one of of the best.", "It is one of the best."},
			{"The The start.", "The start."},
			{"It is bigger than than the last one.", "It is bigger than the last one."},
		},
		Good: []string{
			"I had had enough.", "I know that that is true.", "It was very very good.", "No no no.",
			"Sirhan Sirhan was there.", "Ha ha.", "The shop, the shop on the corner.", "We do do that.",
			"What it is is a problem.", "She came in in a hurry.", "His will will be read on Friday.",
			"A fear of of-the-moment fashions.", "It was the the-more-the-merrier kind of party.", "Sing Sing prison is in New York.",
			"Whatever problems we have have nothing to do with it.", "The firm I worked for for ten years closed.",
			"What they are are symptoms.", "Use an OR or an AND gate.", "The people she lived with with time forgot her.",
			"The only crazy I was was when I married him.", "Twinkle twinkle little star.", "Those who can can do it.",
		},
	})
	register(&Rule{
		Name: "a-an", Title: "A or an", Group: "Articles",
		About: `"a" before a vowel sound, or "an" before a consonant sound.`,
		Check: aAn,
		Bad: [][2]string{
			{"I ate a apple.", "I ate an apple."},
			{"She is an teacher.", "She is a teacher."},
			{"It took a hour.", "It took an hour."},
			{"He is an unique man.", "He is a unique man."},
			{"A honest man.", "An honest man."},
			{"It was a FBI agent.", "It was an FBI agent."},
			{"We need an European view.", "We need a European view."},
			{"This is a important point.", "This is an important point."},
			{"A APPLE A DAY KEEPS HIM AWAY.", "AN APPLE A DAY KEEPS HIM AWAY."},
		},
		Good: []string{
			"A dog and an apple.", "An hour and a university.", "A unique one.", "An MRI and a UFO.", "A European.",
			"An honest man in a house.", "A user and an umbrella.", "An unimportant and an unintended thing.",
			"Vitamin A is good.", "Plan A or plan B.", "A 5 is a number.", "I got an A in maths.", "A one-off.",
			"A uniform and a unified plan.", "An unanswerable and a unanimous vote.", "A unilateral move.",
			"An heir and a hero.", "A eulogy.", "A zorblax.", "It was a HUGE number.",
			"He is a US citizen.", "A NASA mission and a NATO summit.", "An MP and an MA in history.", "A SQL query.",
			"A ukulele and a urine sample.", "A unidirectional antenna.", "An onerous task.", "A Ouija board.",
			"An Euler diagram.", "An homage and an heroic effort.", "A is for apple.", "Here a is the length.",
			"If a is odd, stop.", "A Utah native.", "An LA native.", "A unary operator.", "He described a utopia.",
			"It took a LOT of work.", "Connect a NAS drive.", "A NEW HOPE", "A FEW GOOD MEN", "The variable a appears in both.",
			"If a increases, b decreases.", "Note that a also divides the product.", "Answer part a only.", "A onetime ally.",
			"An IT team and a US citizen.",
		},
	})
	register(&Rule{
		Name: "should-of", Title: "Should have", Group: "Confused words",
		About: `"of" written for "have" after should, could, would, must or might.`,
		Check: shouldOf,
		Bad: [][2]string{
			{"I should of gone.", "I should have gone."},
			{"He could of been hurt.", "He could have been hurt."},
			{"You shouldn't of said that.", "You shouldn't have said that."},
			{"They must of known.", "They must have known."},
		},
		Good: []string{
			"I should, of course, go.", "It would of course be nice.", "I should have gone.",
			"The could of the matter.", "As much as I would of his.", "We ate what we could of cooked rice.",
			"He spoke as he would of beaten men.", "The grape must of crushed fruit is sweet.",
			"It should of course come first.", "He would of course run again.", "It must of course become law first.", "She saved what she could of left-over paint.",
		},
	})
	register(&Rule{
		Name: "their-there", Title: "Their or there", Group: "Confused words",
		About: `"their" where "there" is meant, and the other way.`,
		Check: theirThere,
		Bad: [][2]string{
			{"Their is a problem.", "There is a problem."},
			{"I think their are two.", "I think there are two."},
			{"Their was no time.", "There was no time."},
			{"They went on there own.", "They went on their own."},
		},
		Good: []string{
			"Their house is big.", "There is a house.", "Their being late is a problem.", "Is their dog there?",
			"They are over there on their own.", "There own goal was not given.", "It was done against their will.",
			"Their will was read on Friday.", "Their would-be rescuers arrived late.", "People from there own most of the land.",
			"Their has-been status hurt.", "Their is-it-or-isn't-it routine fooled nobody.",
			"The settlers who stayed on there own it all now.",
		},
	})
	register(&Rule{
		Name: "its-its", Title: "Its or it's", Group: "Confused words",
		About: `"its" where "it's" is meant, and the other way.`,
		Check: itsIts,
		Bad: [][2]string{
			{"Its a nice day.", "It's a nice day."},
			{"I think its an error.", "I think it's an error."},
			{"Its been a long time.", "It's been a long time."},
			{"The firm has rules of it's own.", "The firm has rules of its own."},
		},
		Good: []string{
			"Its tail is long.", "It's a nice day.", "The dog and its own bowl.", "It's own goal that hurts.",
			"Its not-so-secret plan.", "It's tail lights that fail.", "Its the firm's.", "I read that it's sickness.",
			"I think it's time.", "She says it's kind and gentle.", "If it's own brand, it's cheaper.",
			"It was sold at its going rate.", "It got its just deserts.", "Its a cappella group sang.",
			"The team brought its A game.", "Its not inconsiderable charm.", "Its always excellent service.",
			"The equation and its a and b terms are defined below.", "The piece returns to its a tempo marking.",
		},
	})
	register(&Rule{
		Name: "your-youre", Title: "Your or you're", Group: "Confused words",
		About: `"your" where "you're" is meant, and the other way.`,
		Check: yourYoure,
		Bad: [][2]string{
			{"Your welcome.", "You're welcome."},
			{"I think your a star.", "I think you're a star."},
			{"Your the best!", "You're the best!"},
			{"Do it on you're own.", "Do it on your own."},
		},
		Good: []string{
			"Your welcome was warm.", "Your dog is here.", "You're welcome.", "Your a-list friends.",
			"You're own worst enemy is a phrase.", "Your not being there hurt.", "Your going there was kind.",
			"Thank you for your welcome.", "Bring your A game.", "Your not-so-secret admirer called.",
			"Your a cappella group sang well.", "I appreciate your going to such trouble.", "Your not guilty plea stands.",
			"Your Welcome", "Your welcome", "Tune your a string a little higher.",
		},
	})
	register(&Rule{
		Name: "then-than", Title: "Then or than", Group: "Confused words",
		About: `"then" written for "than" in a comparison.`,
		Check: thenThan,
		Bad: [][2]string{
			{"He is taller then me.", "He is taller than me."},
			{"It costs more then ten pounds.", "It costs more than ten pounds."},
			{"She is better then her brother.", "She is better than her brother."},
		},
		Good: []string{
			"It was better then.", "We ate more, then left.", "He was taller then, but shrank.",
			"He is taller than me.", "If it is bigger then we will go.", "Do more then.", "It got worse then it stopped.",
			"If x is larger then the result is negative.", "If it costs more then the plan fails.",
			"Add the larger then the smaller pieces.", "They looked at each other then the door.",
			"It was rather then that I noticed him.", "Once you learn more then everything changes.",
			"Life was simpler then this happened.", "The wind grew stronger then the bell rang.", "It got darker then the storm hit.",
			"Things got worse then one day he snapped.", "Prices were lower then most people could afford a house.",
		},
	})
	register(&Rule{
		Name: "than-that", Title: "Than or that", Group: "Confused words",
		About: `"than" written for "that" before a clause, with nothing compared.`,
		Check: thanThat,
		Bad: [][2]string{
			{"Due to the fact than there are 31 comparators, it is slow.", "Due to the fact that there are 31 comparators, it is slow."},
			{"I think than we should go.", "I think that we should go."},
			{"The results show than the model works.", "The results show that the model works."},
			{"Make sure than it is closed.", "Make sure that it is closed."},
		},
		Good: []string{
			"I think more than we should.", "It is easier said than done.", "No sooner said than done.",
			"He knew better than to ask.", "I would rather think than talk.", "Nobody knows it better than they do.",
			"It shows nothing other than the date.", "They believe in it less than we do.", "The fact is that it works.",
			"It is more a fact than a theory.", "I am no more sure than you are.", "Hardly had he said it than she left.",
			"I think that we should go.", "He says more than he knows.", "It is truer than we think.", "It fell to a lesser extent than the control did.",
			"It was much clear than the last one is.", "The same is known than it was.", "It was noted than the control, which was larger, did.",
		},
	})
	register(&Rule{
		Name: "to-too", Title: "To or too", Group: "Confused words",
		About: `"to" written for "too" before "much".`,
		Check: toToo,
		Bad: [][2]string{
			{"It is to much.", "It is too much."},
			{"He ate to much cake.", "He ate too much cake."},
			{"That was way to much.", "That was way too much."},
		},
		Good: []string{
			"It is too much.", "To much of the world it is new.", "It came to much.", "Give it to many people.",
			"It amounts to much the same.", "They launched it to much fanfare.", "He put that to much better use.",
			"He has been to much bigger cities.", "It is to much larger firms that we look.",
			"This paved the way to much, much greater things.", "The cost to much of the industry will be severe.",
			"The money was spent to much effect.",
		},
	})
	register(&Rule{
		Name: "lose-loose", Title: "Lose or loose", Group: "Confused words",
		About: `"loose" written for the verb "lose".`,
		Check: loseLoose,
		Bad: [][2]string{
			{"I do not want to loose the game.", "I do not want to lose the game."},
			{"You will loose your keys.", "You will lose your keys."},
			{"She began to loose weight.", "She began to lose weight."},
			{"He is afraid to loose his job.", "He is afraid to lose his job."},
		},
		Good: []string{
			"The knot is loose.", "A loose tooth.", "Let it hang loose.", "They will lose it.", "On the loose again.",
			"He let the dogs loose.", "To loose is rare.", "The screw is not loose any more.",
			"He will loose the hounds at dawn.", "They were told to loose their arrows.", "He refused to loose his grip.",
			"Wine tends to loose his tongue.", "He threatened to loose it upon the world.",
		},
	})
	register(&Rule{
		Name: "affect-effect", Title: "Affect or effect", Group: "Confused words",
		About: `"affect" written for the noun "effect".`,
		Check: affectEffect,
		Bad: [][2]string{
			{"It had an affect on me.", "It had an effect on me."},
			{"The side affects are mild.", "The side effects are mild."},
			{"It has no affect on the result.", "It has no effect on the result."},
			{"It had a big affect on us.", "It had a big effect on us."},
		},
		Good: []string{
			"It will affect me.", "It had an effect.", "They affect the result.", "The effects are mild.",
			"It does affect us.", "Flat affect is a sign.", "The patient showed no affect.",
			"Neither side affects the outcome.", "The supply side affects demand.", "Do any affect you?",
			"Positive affect and negative affect are distinct.", "The patient showed no affect on examination.",
			"We measured positive affect on the standard scale.", "The buy side affects, of course, the sell side.",
			"Scores for the affect on Tuesday were lower.",
		},
	})
}

// doubled are the small words that are typed twice by mistake and that
// good English never has twice in a row. Words that do follow
// themselves are left out: had had, that that, is is, in in, will will;
// verbs and prepositions that end one clause and start the next (what we
// have have, the firm I worked for for ten years); not not, my my, he he.
var doubled = map[string]bool{
	"the": true, "an": true, "of": true, "and": true, "or": true, "as": true, "but": true, "if": true, "this": true,
	"these": true, "those": true, "your": true, "their": true, "our": true, "its": true, "been": true, "we": true,
	"they": true, "she": true, "which": true, "into": true, "than": true, "because": true,
}

func repeatedWord(s *Sentence, report func(Issue)) {
	for i := 0; i+1 < s.Len(); i++ {
		w := s.Lower[i]
		if w != s.Lower[i+1] || !doubled[w] || s.Touching(i+1) {
			continue
		}
		// An abbreviation beside the word it looks like: an OR or an AND.
		if s.Abbreviation(i) != s.Abbreviation(i+1) {
			continue
		}
		// Not part of a hyphenated word: in in-house, to to-do.
		if s.Is(i+2, "-") && s.Touching(i+2) || i > 0 && s.Is(i-1, "-") && s.Touching(i) {
			continue
		}
		report(s.Replace(i, i+2, "The word \""+s.Tokens[i+1].Text+"\" is repeated.", s.Tokens[i].Text))
	}
}

// Words that start with a vowel letter and a consonant sound, and the
// other way, by their first letters. A word that fits neither list is
// judged by its first letter, except for words starting with u, whose
// sound cannot be told from the spelling and so needs a list.
var (
	consonantStart = []string{"uni", "unani", "unary", "use", "usa", "usu", "uti", "ute", "uto", "ura", "uri", "ure", "uro", "ubi", "eu", "ew"}
	vowelStartUni  = []string{"unin", "unim", "unident", "unimp", "uniss"} // un + i...: uninformed, unimportant, unissued
	// Words with uni (you-nee) before letters that vowelStartUni takes as
	// un + i: unimodal, unimodular, unimolecular, unimorph.
	consonantUnim = []string{"unimod", "unimol", "unimorph"}
	vowelStartU   = []string{"un", "up", "um", "ug", "ul", "ud", "urb", "urg", "urn", "ush", "ut", "ult"}
	vowelStartH   = []string{"hour", "honest", "honor", "honour", "heir"}
	// Words of which both are said, or of which the spelling misleads.
	eitherSound = []string{"herb", "histor", "hotel", "homage", "heroic", "habitual", "houri", "onerous", "uku", "uv", "ux"}
	// Letters whose names start with a vowel sound, for words spelled out.
	vowelLetters = "AEFHILMNORSX"
	// Short words in capitals that are said as words, not spelled out.
	saidAsWords = []string{"LAN", "WAN", "RAM", "ROM", "PIN", "SIM", "VAT", "GIF", "ZIP", "MAC", "DOS", "SAT", "SQL", "NAT", "FAQ", "LED", "SUV", "ASAP", "AWOL"}
)

// vowelSound reports whether a word starts with a vowel sound, and
// whether that is known well enough to speak.
func (s *Sentence) vowelSound(i int) (vowel, sure bool) {
	text, w := s.Tokens[i].Text, s.Lower[i]
	if !s.Word(i) || len(w) < 2 || strings.ContainsAny(text, "0123456789") || w[0] >= 0x80 {
		return false, false
	}
	hasPrefix := func(list []string) bool {
		for _, p := range list {
			if strings.HasPrefix(w, p) {
				return true
			}
		}
		return false
	}
	// In capitals, in a sentence that is not all capitals: an
	// abbreviation. One with no vowel letter is spelled out (an FBI
	// agent, a CD); one with vowels may be said as a word (NASA) or not
	// (UFO), which cannot be told, bar a word in capitals for loudness (a
	// HUGE number). A short one that is also a word (a LOT of work, a NOR
	// gate, but an IT team, a US citizen) cannot be told either, nor one
	// that can be said (a NAS drive).
	if text == strings.ToUpper(text) && !s.Shouted() {
		_, isWord := s.dict.Forms(w)
		switch {
		case slices.Contains(saidAsWords, text), isWord && len(text) <= 3 && strings.ContainsAny(text, "AEIOUY"),
			len(text) == 3 && !strings.ContainsAny(text[:1]+text[2:], "AEIOU") && strings.ContainsAny(text[1:2], "AEIOU"):
			// NAS, RAM, PIN: a consonant, a vowel, a consonant can be said.
			return false, false
		case len(text) <= 3, len(text) <= 5 && !strings.ContainsAny(text, "AEIOUY"):
			// Spelled out, letter by letter: an FBI agent, a UFO, an
			// MP, a US citizen, an HTML page.
			return strings.IndexByte(vowelLetters, text[0]) >= 0, true
		case !isWord:
			return false, false // NASA, UNESCO: said as a word, however it sounds
		}
	}
	// A name, or any word the dictionary has only with a capital, may be
	// said in ways the spelling does not show (Yves, Ouija, Utah):
	// Europe apart.
	if !s.dict.Has(w) {
		if strings.HasPrefix(w, "europe") {
			return false, true
		}
		return false, false
	}
	switch {
	case hasPrefix(eitherSound):
		return false, false
	case hasPrefix(consonantUnim):
		return false, true
	case hasPrefix(vowelStartH), hasPrefix(vowelStartUni):
		return true, true
	case w == "one" || w == "once" || w == "ones" || w == "oneself" || w == "onetime" || w == "oneness" || strings.HasPrefix(w, "one-"):
		return false, true
	case hasPrefix(consonantStart):
		return false, true
	case w[0] == 'u':
		return true, hasPrefix(vowelStartU)
	}
	return strings.IndexByte("aeio", w[0]) >= 0, true
}

func aAn(s *Sentence, report func(Issue)) {
	for i := 0; i+1 < s.Len(); i++ {
		// The article, not the letter: in lower case, or "A" or "An"
		// starting the sentence, and with a noun, adjective or adverb
		// after it (not "a is the length", "A is for apple"). Not the
		// letter as a label (part a, the variable a), and not before an
		// -s form, which no article goes with but a variable does (if a
		// increases, a exceeds b).
		t := s.Tokens[i].Text
		if !(t == "a" || t == "an" || i == 0 && (t == "A" || t == "An") || s.Shouted() && (t == "A" || t == "AN")) || s.Touching(i+1) ||
			!s.HasTag(i+1, "NN*", "JJ*", "RB*", "VBG", "VBN", "CD") || s.Is(i+1, "is", "are", "was", "and", "or", "equals", "has", "also") {
			continue
		}
		if f, _ := s.Forms(i + 1); f&(spell.FormS|spell.FormVerbS) != 0 && s.Tokens[i+1].Text == s.Lower[i+1] ||
			i > 0 && s.Is(i-1, "part", "variable", "letter", "point", "option", "section", "step", "case", "type", "class", "grade", "vitamin",
				"plan", "item", "figure", "exhibit", "appendix", "column", "row", "note", "group", "constant", "coefficient", "parameter", "value", "let") {
			continue
		}
		vowel, sure := s.vowelSound(i + 1)
		if !sure {
			continue
		}
		switch {
		case s.Is(i, "a") && vowel:
			is := s.Replace(i, i+1, "Use \"an\" before a vowel sound.", "an")
			if s.Shouted() {
				is.Suggestions[0] = "AN" // one letter does not show that all are capitals
			}
			report(is)
		case s.Is(i, "an") && !vowel:
			report(s.Replace(i, i+1, "Use \"a\" before a consonant sound.", "a"))
		}
	}
}

func shouldOf(s *Sentence, report func(Issue)) {
	for i := 1; i+1 < s.Len(); i++ {
		if !s.Is(i, "of") || s.Is(i+1, "course") {
			continue
		}
		m := i - 1
		if s.Is(m, "n't", "not") {
			m--
		}
		if !s.Is(m, "should", "could", "would", "must", "might") || m > 0 && s.Is(m-1, "the", "a") {
			continue
		}
		// "what she could of the paint", "such use as he would of it":
		// as much of it as could be.
		what := false
		for k := max(0, m-4); k < m; k++ {
			what = what || s.Is(k, "what", "whatever", "as", "use", "much", "all")
		}
		if what {
			continue
		}
		// A participle after it, and no noun after that (what we could
		// of cooked rice).
		_, irregular := baseOfParticiple[s.Lower[i+1]]
		if !(irregular || s.HasTag(i+1, "VBN", "VBD") || s.Is(i+1, "been", "had")) ||
			s.HasTag(i+2, "NN", "NNS", "NNP") && !s.Is(i+1, "been", "had", "gone", "done", "said", "seen", "come", "got", "made", "told", "given", "taken") {
			continue
		}
		report(s.Replace(i, i+1, "Use \"have\" after \""+s.Lower[m]+"\", not \"of\".", "have"))
	}
}

func theirThere(s *Sentence, report func(Issue)) {
	for i := 0; i < s.Len(); i++ {
		switch {
		case s.Is(i, "their") && s.Is(i+1, "is", "are", "was", "were") && !s.Touching(i+1) && !(s.Is(i+2, "-") && s.Touching(i+2)):
			report(s.Replace(i, i+1, "Use \"there\" here; \"their\" means belonging to them.", "there"))
		case s.Is(i, "there") && s.Is(i+1, "own") && i > 0 && s.Is(i-1, "on") && !s.HasTag(i+2, "NN", "NNS", "DT", "JJ", "CD", "PRP") && !s.Is(i+2, "-"):
			report(s.Replace(i, i+1, "Use \"their\" for belonging to them.", "their"))
		}
	}
}

// notArticle are words after "a" that show it is not the article: its a
// cappella group.
var notArticle = []string{"cappella", "priori", "posteriori", "fortiori", "la", "level", "game", "list", "tempo", "contrario", "string", "and", "or", "vowel", "minor", "major", "flat", "sharp"}

func itsIts(s *Sentence, report func(Issue)) {
	for i := 0; i < s.Len(); i++ {
		switch {
		// its a nice day, its an error: the article in lower case.
		case s.Is(i, "its") && i+1 < s.Len() && (s.Tokens[i+1].Text == "a" || s.Tokens[i+1].Text == "an") &&
			!s.Is(i+2, notArticle...) && !s.Is(i+2, "-") && !(i+2 < s.Len() && s.Touching(i+2)),
			s.Is(i, "its") && s.Is(i+1, "been") && !s.Is(i+2, "-"):
			report(s.Replace(i, i+1, "Use \"it's\" for \"it is\" or \"it has\".", "it's"))
		// of it's own: after a preposition, where "it is" cannot start.
		case s.Is(i, "it") && s.Is(i+1, "'s") && s.Touching(i+1) && s.Is(i+2, "own") && i > 0 &&
			s.Is(i-1, "of", "on", "in", "with", "by", "for", "from", "at", "into"):
			report(s.Replace(i, i+2, "Use \"its\" for belonging to it; \"it's\" means \"it is\".", "its"))
		}
	}
}

func yourYoure(s *Sentence, report func(Issue)) {
	for i := 0; i < s.Len(); i++ {
		switch {
		// "Your welcome." as the whole sentence.
		case i == 0 && s.Is(i, "your") && s.Tokens[1].Text == "welcome" && s.Len() == 3 && s.Is(2, ".", "!"),
			// your a star, your the best.
			s.Is(i, "your") && i+2 < s.Len() && (s.Tokens[i+1].Text == "a" || s.Tokens[i+1].Text == "an" || s.Tokens[i+1].Text == "the") &&
				!s.Is(i+2, notArticle...) && !s.Is(i+2, "-") && !s.Touching(i+2) && !s.Is(i+2, "and", "or"):
			report(s.Replace(i, i+1, "Use \"you're\" for \"you are\".", "you're"))
		case s.Is(i, "you") && s.Is(i+1, "'re") && s.Touching(i+1) && s.Is(i+2, "own") && i > 0 &&
			s.Is(i-1, "of", "on", "in", "with", "by", "for", "from", "at"):
			report(s.Replace(i, i+2, "Use \"your\" for belonging to you; \"you're\" means \"you are\".", "your"))
		}
	}
}

func thenThan(s *Sentence, report func(Issue)) {
	for i := 1; i+1 < s.Len(); i++ {
		if !s.Is(i, "then") {
			continue
		}
		// A comparative just before, and what is compared with just
		// after: a pronoun in the object form, a number, or a noun
		// phrase that ends the sentence.
		comparative := s.Is(i-1, "more", "less", "better", "worse", "fewer") || s.HasTag(i-1, "JJR", "RBR") && strings.HasSuffix(s.Lower[i-1], "er")
		if !comparative || i >= 2 && s.Is(i-2, "the", "each") {
			continue
		}
		// "If it is bigger then we go", "once you learn more then ...":
		// a condition, where "then" is right.
		conditional := false
		for k := 0; k < i; k++ {
			conditional = conditional || s.Is(k, "if", "when", "once", "whenever", "unless", "first", "after")
		}
		if conditional {
			continue
		}
		target := s.Is(i+1, "me", "him", "us", "them", "ever", "usual", "expected", "before", "anyone", "anything") ||
			(s.HasTag(i+1, "CD", "PRP$", "DT") || s.Is(i+1, "most")) && s.clauseEnds(i+2)
		if !target {
			continue
		}
		report(s.Replace(i, i+1, "Use \"than\" in a comparison; \"then\" is about time.", "than"))
	}
}

// thatClause are the words that "that" follows before a clause: the
// fact that, I think that, make sure that. "Than" right after one of them
// is a slip for "that" unless something earlier in the sentence is being
// compared (more said than done, rather think than talk).
var thatClause = []string{
	"fact", "idea", "belief", "hope", "sense", "evidence", "assumption", "claim", "notion", "possibility", "proof", "news",
	"such",
	"think", "thinks", "thought", "believe", "believes", "believed", "know", "knows", "knew", "known",
	"say", "says", "said", "show", "shows", "showed", "shown", "ensure", "ensures", "ensured", "mean", "means", "meant",
	"note", "notes", "noted", "find", "finds", "found", "suggest", "suggests", "suggested", "indicate", "indicates", "indicated",
	"realise", "realised", "realize", "realized", "assume", "assumed", "hoped", "demonstrate", "demonstrates", "demonstrated",
	"confirm", "confirms", "confirmed", "sure", "clear", "certain", "aware", "glad", "likely", "true",
}

// compared are words that set up a comparison which "than" may finish
// later in the sentence, beside the -er words.
var compared = []string{
	"more", "less", "fewer", "rather", "other", "otherwise", "else", "different", "differently", "sooner", "prefer",
	"prefers", "preferred", "preferable", "superior", "inferior", "hardly", "scarcely", "barely", "twice", "lesser",
	"another", "same", "similar", "similarly",
}

func thanThat(s *Sentence, report func(Issue)) {
	for i := 1; i+2 < s.Len(); i++ {
		if !s.Is(i, "than") || !s.Is(i-1, thatClause...) {
			continue
		}
		// "much clear than": a comparison with its "more" left out.
		if s.Is(i-2, "much", "far", "even", "so", "as", "no") {
			continue
		}
		comparison := false
		for k := 0; k < i && !comparison; k++ {
			f, _ := s.Forms(k)
			comparison = s.Is(k, compared...) || s.HasTag(k, "JJR", "RBR") || f&spell.FormDegree != 0
		}
		if comparison {
			continue
		}
		// A clause follows: a subject, then its verb, close by and before
		// any comma (not "was noted than the control, which ...").
		if !s.HasTag(i+1, "PRP", "EX", "DT", "PRP$", "CD", "NNP", "NNPS") {
			continue
		}
		verb := false
		for k := i + 2; k < s.Len() && k <= i+8 && !verb && !s.Is(k, ",", ";", ":", "(", "."); k++ {
			verb = s.HasTag(k, "VB*", "MD")
		}
		if verb {
			report(s.Replace(i, i+1, "Use \"that\" before a clause; \"than\" makes a comparison.", "that"))
		}
	}
}

// clauseEnds reports whether the words from token i to the end of the
// sentence are a noun phrase and nothing more: no verb among them, by its
// tag, by an -ed ending where a noun would be (then this happened), or by
// being a verb whose past is the same word (then the storm hit).
func (s *Sentence) clauseEnds(i int) bool {
	for k := i; k < s.Len(); k++ {
		if s.HasTag(k, "VB", "VBD", "VBZ", "VBP", "MD") || s.Is(k, "is", "are", "was", "were", "will") {
			return false
		}
		last := k+1 >= s.Len() || !s.Word(k+1)
		if f, _ := s.Forms(k); last && (f&spell.FormEd != 0 || s.Is(k, "hit", "shut", "quit", "burst", "split", "spread", "cut", "set", "put")) {
			return false
		}
	}
	return true
}

func toToo(s *Sentence, report func(Issue)) {
	for i := 1; i+1 < s.Len(); i++ {
		if !s.Is(i, "to") || !s.Is(i+1, "much") {
			continue
		}
		// "is to much", "way to much" with nothing after, or "ate to
		// much cake": after a verb of taking in or paying out.
		// Not "the way to much greater things", "the cost to much of the
		// industry", "spent to much effect".
		be := s.Is(i-1, "is", "are", "was", "were", "'s", "far", "way") && (i+2 >= s.Len() || s.Is(i+2, ".", "!", "for", "?")) &&
			!(s.Is(i-1, "way") && i >= 2 && s.HasTag(i-2, "DT", "PRP$"))
		take := s.Is(i-1, "ate", "eat", "eats", "eaten", "drank", "drink", "drinks", "cost", "costs", "paid", "pay", "pays", "spent", "spend", "spends") &&
			!s.HasTag(i+2, "JJR", "RBR") && !(i >= 2 && s.HasTag(i-2, "DT", "PRP$")) &&
			!s.Is(i+2, "of", "effect", "acclaim", "applause", "fanfare", "surprise", "grumbling", "criticism", "laughter", "praise", "the")
		if be || take {
			report(s.Replace(i, i+1, "Use \"too\" for \"more than enough\".", "too"))
		}
	}
}

// lost are things of one's own that are lost and not let loose.
var lost = []string{
	"job", "jobs", "keys", "key", "way", "mind", "minds", "temper", "life", "lives", "money", "balance", "patience", "focus",
	"place", "voice", "sight", "memory", "confidence", "faith", "interest", "home", "homes", "phone", "wallet", "cool",
	"licence", "license", "identity", "culture", "value", "meaning", "ability", "chance", "right", "rights", "freedom",
	"position", "customers", "friends", "friend", "appetite", "shape", "edge", "charm", "head", "weight", "time", "health",
	"reputation", "seat", "seats", "lead", "share", "savings", "house", "family", "children", "parents", "business",
	"power", "status", "trust", "respect", "own", "sense", "self", "nerve", "footing", "bearings", "passport", "luggage",
}

func loseLoose(s *Sentence, report func(Issue)) {
	for i := 1; i+1 < s.Len(); i++ {
		// to loose, will loose: then one's own thing, or a thing people
		// lose and do not let loose.
		// One's own thing only when it is a thing people lose: a man may
		// loose his grip, his arrow or his tongue.
		if s.Is(i, "loose") && (s.Is(i-1, "to") || s.HasTag(i-1, "MD")) &&
			(s.Is(i+1, "weight", "money", "time", "sight", "track", "control", "touch", "hope", "interest", "everything") ||
				s.Is(i+1, "it") && !s.Is(i+2, "upon", "on", "against") ||
				s.Is(i+1, "my", "your", "his", "her", "our", "its", "their") && s.Is(i+2, lost...) ||
				s.Is(i+1, "the", "a", "this", "that") && s.Is(i+2, "game", "match", "election", "job", "war", "battle", "race", "lead", "plot", "ability", "right", "chance", "keys", "case", "bet", "argument", "vote")) {
			report(s.Replace(i, i+1, "Use \"lose\" for the verb; \"loose\" means not tight.", "lose"))
		}
	}
}

func affectEffect(s *Sentence, report func(Issue)) {
	for i := 1; i < s.Len(); i++ {
		// an affect on, no affect on: the noun, by the "on" after it.
		// With an article: "positive affect" and "no affect" alone are
		// what a psychologist measures and a patient shows.
		adjective := s.Is(i-1, "little", "big", "great", "profound", "lasting", "positive", "negative", "adverse", "huge", "major", "bad", "good", "direct", "real")
		noun := s.Is(i, "affect") && s.Is(i+1, "on", "upon") &&
			(s.Is(i-1, "an", "any") || s.Is(i-1, "the") && s.Is(i+2, "the", "our", "my", "your", "their", "society", "people", "children", "me", "us", "them", "you") ||
				s.Is(i-1, "no") && !s.Is(i+2, "examination", "exam", "assessment", "admission", "presentation") ||
				adjective && i >= 2 && s.Is(i-2, "a", "an", "the", "no", "any", "some"))
		// side affects are ...: not "the supply side affects demand".
		side := s.Is(i, "affects") && s.Is(i-1, "side") && (i+1 >= s.Len() || s.Is(i+1, "are", "were", "include", "may", "of", "from", ".")) &&
			(i == 1 || s.Is(i-2, "the", "any", "no", "some", "its", "their", "serious", "common", "few", "many", "bad", "nasty", "possible", "potential", "known", "unwanted", "have", "has", "had", "with", "without", "of", "and", "these", "those", "mild", "severe"))
		if noun || side {
			report(s.Replace(i, i+1, "Use \"effect\" for the noun; \"affect\" is the verb.", "e"+s.Lower[i][1:]))
		}
	}
}

// capitalised reports whether token i starts with a capital letter.
func (s *Sentence) capitalised(i int) bool {
	if i < 0 || i >= s.Len() {
		return false
	}
	return unicode.IsUpper([]rune(s.Tokens[i].Text)[0])
}
