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
			"At 5 p.m. we left.", "It cost 3.5 pounds.", "The U.S. economy grew.", "Wait... what?", "a copy of your passport or driving licence.",
			"for all values of n greater than two.", "the names of all directors and officers.", "the end.",
			"it is done.", "the value of f(x) is always positive here.",
			"It takes about 30 secs. the first time.", "Take 2 tabs. then one daily with food.",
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
			{"i think the point is clear.", "I think the point is clear."},
			{"So i have two cats.", "So I have two cats."},
			{"Yes, i think NASA is great.", "Yes, I think NASA is great."},
		},
		Good: []string{
			"Then I went home.", "See point (i) above.", "Let i be an integer.", "i.e. this one.", "Item i.", "i = 5",
			"When i reaches n, the loop ends.", "If i exceeds the length, stop.", "Row i contains the totals.",
			"The letter i has a dot.", "Press i again to insert.", "Note that i can be negative.",
			"So i goes from 0 to 9.", "Column i has the dates.", "Then i must be even.", "Ensure i never exceeds n.",
			"The vowel i was lengthened.", "The suffix -i can mark the plural.", "Swap them when j and i are out of order.",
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
			{"Pack your bags ,yet again.", "Pack your bags, yet again."},
			{"Hello there , world (again).", "Hello there, world (again)."},
		},
		Good: []string{
			"Hello, world.", "Wait ... what?", "He said: yes.", "A - B", "Use the . operator.", "It is 5 : 3.",
			"Bonjour !", "Type ? for help.", "Press the , key.", "SELECT name , age FROM people",
			"Call obj . Method to run it.", "The ; character ends a statement.", "Hello , world.",
			"To stage everything, run git add .", "Run the tests with go test .",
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
			"Use mode=rw,sync here.", "Plot the point (x1,y1) first.", "Enter your name as last,first in the box.",
			"The key,value pair is stored in a map.",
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
	// sentence: six words or more, ending in a full stop, with a verb of
	// the commonest kind or a subject pronoun in it (is, has, will, we: a
	// list item such as "a copy of your passport." has none), and starting with a word that
	// sentences start with and continuations seldom do. Words that as
	// often carry on from the line above (to, because; in which, at
	// which) are not among them.
	if s.First && n >= 7 && s.Is(n-1, ".") && !s.Touching(1) && s.Tokens[0].Text == s.Lower[0] && !s.Code() &&
		!s.Is(1, "and", "or", "which", "whom", "whose") &&
		s.Is(0, "the", "a", "an", "it", "this", "these", "those", "there", "if", "when", "my", "our", "their", "however", "what", "why", "how", "please", "now", "also", "you", "we", "they", "in", "on", "at", "for", "some", "many", "most", "every", "all", "after", "before", "one", "people", "first", "second", "today", "but", "so") &&
		s.plainVerb() {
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
		// A unit after a number is an abbreviation: 30 secs., 2 tabs.
		if s.HasTag(i-2, "CD") {
			continue
		}
		if len(prev) < 4 || prev != strings.ToLower(prev) || !s.Word(i-1) || strings.ContainsAny(prev, ".0123456789") || !s.dict.Has(prev) ||
			s.Is(i-1, "incl", "excl", "misc", "temp", "cent", "trans", "long", "mins", "vols", "approx", "abbr", "govt", "asst", "dept", "seq", "viz", "ibid", "chap", "secs", "tabs", "tbsp", "figs", "refs", "nos", "eqns", "appx") {
			continue
		}
		t := s.Tokens[i+1].Text
		r := []rune(t)
		report(Issue{Start: s.Tokens[i+1].Start, End: s.Tokens[i+1].End, Message: "Start the sentence with a capital letter.",
			Suggestions: []string{string(unicode.ToUpper(r[0])) + string(r[1:])}})
	}
}

// plainVerb reports whether the sentence has a form of be, have or do, a
// helper such as will or can, or a pronoun that can only be a subject.
func (s *Sentence) plainVerb() bool {
	for i := range s.Tokens {
		if s.HasTag(i, "MD") || s.Is(i, "he", "she", "we", "they") || s.Tokens[i].Text == "I" || s.Tokens[i].Text == "i" || s.Is(i, "is", "are", "was", "were", "am", "be", "been", "has", "have", "had", "do", "does", "did", "'re", "'ve", "'m") || s.Is(i, "'s") && s.HasTag(i, "VBZ") {
			return true
		}
	}
	return false
}

// Words after a small "i" that show it is the pronoun. personVerbs are
// what a person does and a variable does not (i think, i went); after
// them the rule speaks whatever else the sentence holds. otherVerbs
// follow a variable or a letter as readily (i was, i will, i never), so
// they count only in a sentence with no sign of either.
var (
	personVerbs = []string{
		"am", "think", "know", "want", "need", "went", "love", "like", "hope", "feel", "believe", "guess", "mean", "saw",
		"got", "said", "told", "thought", "tried", "wish", "live", "hate", "agree", "remember", "understand",
	}
	otherVerbs = []string{
		"was", "have", "had", "do", "did", "would", "will", "should", "could", "can", "must", "might", "used", "really",
		"just", "also", "never", "always", "still",
	}
	// notPronoun are words of sentences about a variable, a letter or a
	// numbered part.
	notPronoun = []string{
		"loop", "index", "variable", "integer", "row", "column", "node", "element", "letter", "lowercase", "dot", "press",
		"type", "player", "firm", "let", "item", "point", "step", "case", "where", "note", "paragraph", "clause", "appendix",
		"imaginary", "unit", "value", "equals", "th", "even", "odd", "less", "greater", "exceed", "exceeds", "equal",
		"vowel", "consonant", "suffix", "prefix", "latin", "greek", "part", "parts", "swap", "incremented", "iteration",
		"array", "counter", "sum", "matrix", "subscript", "subscripts", "overflow", "divide", "divides", "assume",
		"suppose", "position", "points", "pass", "manuscripts", "generality", "entry", "bit", "bits", "byte", "defined",
		"root", "recall",
	}
)

func lowercaseI(s *Sentence, report func(Issue)) {
	if s.Code() {
		return
	}
	// Signs of a variable, a letter or a numbered part: a number in
	// figures, another single letter, or a word such sentences use.
	technical := false
	for k := 0; k < s.Len(); k++ {
		t := s.Tokens[k].Text
		digit := t[0] >= '0' && t[0] <= '9'
		letter := len(t) == 1 && s.Word(k) && !s.Is(k, "a", "i")
		technical = technical || digit || letter || s.Is(k, notPronoun...)
	}
	for i := 0; i < s.Len(); i++ {
		// Not after a hyphen: the suffix -i.
		if s.Tokens[i].Text != "i" || i > 0 && s.Touching(i) {
			continue
		}
		clitic := s.Is(i+1, "'m", "'ve", "'ll", "'d") && s.Touching(i+1)
		person := s.Is(i+1, personVerbs...) && !s.Touching(i+1)
		other := s.Is(i+1, otherVerbs...) && !s.Touching(i+1)
		joined := i > 0 && s.Is(i-1, "and") && s.Is(i+1, "are", "were", "have", "will", "can", "went", "did")
		if clitic || person || (other || joined) && !technical {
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
	command := false
	for i := 0; i < s.Len(); i++ {
		command = command || s.Is(i, "git", "docker", "pip", "npm", "yarn", "cargo", "sudo", "cd", "ls", "cp", "mv", "rm", "grep", "run", "command", "typing", "type", "directory", "folder")
	}
	for i := 1; i < s.Len(); i++ {
		// One space, between an English word (not the, of or another
		// word that introduces the mark itself: "press the , key") and
		// a comma or full stop.
		if !s.Is(i, ",", ".") || s.Touching(i) || s.Tokens[i].Start-s.Tokens[i-1].End != 1 || !s.Word(i-1) ||
			len(s.Lower[i-1]) < 2 || !s.dict.Has(s.Lower[i-1]) && !s.dict.Has(s.Tokens[i-1].Text) || s.HasTag(i-1, "DT", "IN", "TO", "CC", "PRP$") {
			continue
		}
		// A full stop ends the sentence, and is not the "." of a command
		// (run git add .); a comma has a small-letter word or the end
		// after it.
		if s.Is(i, ".") && (i+1 < s.Len() || command || s.Is(i-1, "single", "lone", "trailing", "final", "dot", "period")) {
			continue
		}
		if s.Is(i, ",") && i+1 < s.Len() && (s.Touching(i+1) && !s.Word(i+1) || s.Is(i+1, "key", "character", "operator", "sign", "symbol")) {
			continue
		}
		// "bags ,yet": the space belongs after the comma.
		fix := s.Tokens[i].Text
		if s.Is(i, ",") && i+1 < s.Len() && s.Touching(i+1) {
			fix += " "
		}
		report(Issue{Start: s.Tokens[i-1].End, End: s.Tokens[i].End, Message: "Leave no space before \"" + s.Lower[i] + "\".",
			Suggestions: []string{fix}})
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
	// A sentence that says how to write a value (enter your name as
	// last,first; the key,value pair) means its comma as written.
	for i := 0; i < s.Len(); i++ {
		if s.Is(i, "format", "field", "flag", "flags", "tag", "term", "pair", "pairs", "list", "sort", "typed", "type", "enter",
			"write", "written", "pass", "value", "values", "key", "column", "command", "search", "spaces") {
			return
		}
	}
	for i := 1; i+1 < s.Len(); i++ {
		// A dictionary word of three letters or more on both sides, and
		// not a pair in brackets: (row,col).
		if s.Is(i-2, "(") || s.Is(i+2, ")") {
			continue
		}
		if s.Is(i, ",") && s.Touching(i) && s.Touching(i+1) && s.Word(i-1) && s.Word(i+1) && len(s.Lower[i-1]) > 2 && len(s.Lower[i+1]) > 2 &&
			s.dict.Has(s.Lower[i-1]) && s.dict.Has(s.Lower[i+1]) {
			report(Issue{Start: s.Tokens[i].Start, End: s.Tokens[i].End, Message: "Put a space after the comma.", Suggestions: []string{", "}})
		}
	}
}
