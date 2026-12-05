// Rules about capitals and the spaces around punctuation marks.

package grammar

import (
	"strings"
	"unicode"
)

func init() {
	register(&Rule{
		Name: "sentence-capital", Title: "Capital letter", Group: "Capitals",
		About: "A sentence that starts with a small letter.",
		Check: sentenceCapital,
		Bad: [][2]string{
			{"It rained. we stayed in.", "It rained. We stayed in."},
			{"He left early. then it rained.", "He left early. Then it rained."},
			{"The work is done. it was hard.", "The work is done. It was hard."},
			{"the meeting is on Tuesday at the main hall.", "The meeting is on Tuesday at the main hall."},
		},
		Good: []string{
			"It rained. We stayed in.", "See p. 5 for more.", "Use e.g. this one.", "iPhone sales rose.",
			"It was... well, odd.", "milk", "eggs and milk", "www.example.com is the site.", "He said \"no.\" and left.",
			"At 5 p.m. we left.", "It cost 3.5 pounds.", "The U.S. economy grew.", "Wait... what?",
			"So handsome! and his sisters are charming.", "Is it true? yes, it is.", "PRIDE. and PREJUDICE",
			"being gone to London only to get a large party.", "he said, and then left the room quietly.",
			"which means that the result is positive.", "and so on until the end is reached.",
			"We are open Mon. to Fri. only.", "Add 2 tbsp. sugar and 1 tsp. salt.", "It weighs 5 lbs. of flour.",
			"Warner Bros. films are old.", "See ibid. for the rest.", "It is esp. cold in winter.",
			"git is a version control system.", "where x is the distance and t is the time.",
		},
	})
	register(&Rule{
		Name: "lowercase-i", Title: "Capital I", Group: "Capitals",
		About: `The pronoun "I" written small.`,
		Check: lowercaseI,
		Bad: [][2]string{
			{"Then i went home.", "Then I went home."},
			{"He and i are friends.", "He and I are friends."},
			{"Yes, i'm sure.", "Yes, I'm sure."},
			{"I think i have seen it.", "I think I have seen it."},
		},
		Good: []string{
			"Then I went home.", "See point (i) above.", "Let i be an integer.", "i.e. this one.", "Item i.", "i = 5",
			"When i reaches n, the loop ends.", "If i exceeds the length, stop.", "Row i contains the totals.",
			"The letter i has a dot.", "Press i again to insert.", "Note that i can be negative.",
			"So i goes from 0 to 9.", "Column i has the dates.",
		},
	})
	register(&Rule{
		Name: "space-before-mark", Title: "Space before a mark", Group: "Punctuation",
		About: "A space before a comma or full stop.",
		Check: spaceBeforeMark,
		Bad: [][2]string{
			{"Hello there , world.", "Hello there, world."},
			{"It is true .", "It is true."},
			{"We came , we saw , we left .", "We came, we saw, we left."},
		},
		Good: []string{
			"Hello, world.", "Wait ... what?", "He said: yes.", "A - B", "Use the . operator.", "It is 5 : 3.",
			"Bonjour !", "Type ? for help.", "Press the , key.", "SELECT name , age FROM people",
			"Call obj . Method to run it.", "The ; character ends a statement.", "Hello , world.",
		},
	})
	register(&Rule{
		Name: "space-after-comma", Title: "Space after a comma", Group: "Punctuation",
		About: "No space after a comma.",
		Check: spaceAfterComma,
		Bad: [][2]string{
			{"Hello,world is what it said.", "Hello, world is what it said."},
			{"We bought red,green and blue paint.", "We bought red, green and blue paint."},
		},
		Good: []string{
			"Hello, world.", "It cost 1,000 pounds.", "\"Yes,\" he said.", "a,b,c",
			"Type SUM(A1,B2) in the cell.", "Enter the values as name,age,city.", "Call foo(bar,baz) first.",
			"Use mode=rw,sync here.", "Plot the point (x1,y1) first.",
		},
	})
}

// starters are words that start a sentence often and follow an
// abbreviation's period seldom, lower case.
var starters = []string{
	"the", "a", "an", "he", "she", "it", "we", "they", "i", "this", "that", "these", "those", "there", "but", "so",
	"if", "when", "you", "my", "our", "his", "her", "their", "however", "then", "what", "why", "how", "please", "now", "also",
}

func sentenceCapital(s *Sentence, report func(Issue)) {
	n := s.Len()
	// The paragraph's first word, when the paragraph is plainly a
	// sentence (six words or more, ending in a full stop) and the word is
	// one that sentences start with and continuations seldom do.
	if s.First && n >= 7 && s.Is(n-1, ".") && !s.Touching(1) && s.Tokens[0].Text == s.Lower[0] && !s.Code() &&
		s.Is(0, "the", "a", "an", "it", "this", "these", "those", "there", "if", "when", "my", "our", "their", "however", "what", "why", "how", "please", "now", "also", "you", "we", "they", "in", "on", "at", "for", "some", "many", "most", "every", "all", "because", "after", "before", "so", "but", "to", "one", "people", "first", "second", "today") {
		r := []rune(s.Tokens[0].Text)
		report(Issue{Start: s.Tokens[0].Start, End: s.Tokens[0].End, Message: "Start the sentence with a capital letter.",
			Suggestions: []string{string(unicode.ToUpper(r[0])) + string(r[1:])}})
	}
	// A word after a full stop, both of them ordinary: the word before
	// the stop is a dictionary word of four letters or more in lower
	// case (not an abbreviation: tbsp., esp., Mon.), and the word after
	// is one that sentences start with. After ? and ! a small letter is
	// often meant, in speech and in older writing.
	for i := 1; i+1 < n; i++ {
		if !s.Is(i, ".") || !s.Touching(i) || s.Touching(i+1) || !s.Is(i+1, starters...) || s.Tokens[i+1].Text != s.Lower[i+1] {
			continue
		}
		prev := s.Tokens[i-1].Text
		if len(prev) < 4 || prev != strings.ToLower(prev) || !s.Word(i-1) || strings.ContainsAny(prev, ".0123456789") || !s.dict.Has(prev) ||
			s.Is(i-1, "incl", "excl", "misc", "temp", "cent", "trans", "long", "mins", "vols", "approx", "abbr", "govt", "asst", "dept", "seq", "viz", "ibid") {
			continue
		}
		t := s.Tokens[i+1].Text
		r := []rune(t)
		report(Issue{Start: s.Tokens[i+1].Start, End: s.Tokens[i+1].End, Message: "Start the sentence with a capital letter.",
			Suggestions: []string{string(unicode.ToUpper(r[0])) + string(r[1:])}})
	}
}

// pronounVerbs are verbs that follow "I" and seldom a variable called i.
var pronounVerbs = []string{
	"am", "was", "have", "had", "think", "know", "want", "need", "went", "do", "did", "love", "like", "hope", "feel",
	"believe", "guess", "mean", "saw", "got", "would", "will", "should", "could", "can", "must", "might", "said",
	"told", "thought", "tried", "used", "really", "just", "also", "never", "always", "still",
}

func lowercaseI(s *Sentence, report func(Issue)) {
	// A sentence about a variable, a letter or a key is left alone.
	if s.Code() {
		return
	}
	for k := 0; k < s.Len(); k++ {
		if s.HasTag(k, "CD") || s.Is(k, "loop", "index", "variable", "integer", "row", "column", "node", "element", "letter",
			"lowercase", "dot", "press", "type", "player", "firm", "let", "item", "point", "step", "case", "where", "note",
			"paragraph", "clause", "appendix", "imaginary", "unit", "value", "equals", "th") {
			return
		}
	}
	for i := 0; i < s.Len(); i++ {
		if s.Tokens[i].Text != "i" {
			continue
		}
		clitic := s.Is(i+1, "'m", "'ve", "'ll", "'d") && s.Touching(i+1)
		verb := s.Is(i+1, pronounVerbs...) && !s.Touching(i+1)
		joined := i > 0 && s.Is(i-1, "and") && s.Is(i+1, "are", "were", "have", "will", "can", "went", "did")
		if clitic || verb || joined {
			report(s.Replace(i, i+1, "The pronoun \"I\" is always a capital.", "I"))
		}
	}
}

func spaceBeforeMark(s *Sentence, report func(Issue)) {
	words := 0
	for i := 0; i < s.Len(); i++ {
		if s.Word(i) {
			words++
		}
	}
	if s.Code() || words < 3 {
		return
	}
	for i := 1; i < s.Len(); i++ {
		// One space, between an English word (not the, of or another
		// word that introduces the mark itself: "press the , key") and
		// a comma or full stop.
		if !s.Is(i, ",", ".") || s.Touching(i) || s.Tokens[i].Start-s.Tokens[i-1].End != 1 || !s.Word(i-1) ||
			len(s.Lower[i-1]) < 2 || !s.dict.Has(s.Lower[i-1]) && !s.dict.Has(s.Tokens[i-1].Text) || s.HasTag(i-1, "DT", "IN", "TO", "CC", "PRP$") {
			continue
		}
		// A full stop ends the sentence; a comma has a small-letter word
		// or the end after it.
		if s.Is(i, ".") && i+1 < s.Len() {
			continue
		}
		if s.Is(i, ",") && i+1 < s.Len() && (s.Touching(i+1) && !s.Word(i+1) || s.Is(i+1, "key", "character", "operator", "sign", "symbol")) {
			continue
		}
		report(Issue{Start: s.Tokens[i-1].End, End: s.Tokens[i].End, Message: "Leave no space before \"" + s.Lower[i] + "\".",
			Suggestions: []string{s.Tokens[i].Text}})
	}
}

func spaceAfterComma(s *Sentence, report func(Issue)) {
	if s.Code() {
		return
	}
	// Prose: several words, and no other comma without its space (a
	// list of values: name,age,city).
	words, tight := 0, 0
	for i := 0; i < s.Len(); i++ {
		if s.Word(i) {
			words++
		}
		if s.Is(i, ",") && s.Touching(i) && s.Touching(i+1) && i+1 < s.Len() {
			tight++
		}
	}
	if words < 5 || tight != 1 {
		return
	}
	for i := 1; i+1 < s.Len(); i++ {
		// A dictionary word of three letters or more on both sides.
		if s.Is(i, ",") && s.Touching(i) && s.Touching(i+1) && s.Word(i-1) && s.Word(i+1) && len(s.Lower[i-1]) > 2 && len(s.Lower[i+1]) > 2 &&
			s.dict.Has(s.Lower[i-1]) && s.dict.Has(s.Lower[i+1]) {
			report(Issue{Start: s.Tokens[i].Start, End: s.Tokens[i].End, Message: "Put a space after the comma.", Suggestions: []string{", "}})
		}
	}
}
