// The tagger. It has no trained model: it gives each token a part of
// speech from lists of the words whose part of speech never changes (the,
// of, he, can, is), from what the spelling dictionary says a word can be
// (spell.Forms), and from the tag just before. On running text it is
// right about four words in five (cmd/proofeval -tagger measures it on a
// treebank), which is enough for grammar rules that are written to trust
// word lists first and tags second: a tagger trained on a treebank, 15
// points more accurate, changed nothing those rules found, and was taken
// out again.

package tag

import (
	"strings"
	"sync"
	"unicode"

	"officelite/common/proof/spell"
)

// Tag is a part of speech: an index into the tagger's tags, by the Penn
// Treebank's names (NN, NNS, VB, VBZ, JJ and so on). The zero Tag is no
// tag.
type Tag uint8

// Lexical is the tagger. It may be used from several goroutines.
type Lexical struct {
	tags   []string
	byName map[string]Tag
	dict   *spell.Dict
}

// lexicalTags are the tags a Lexical gives, the Penn Treebank's.
var lexicalTags = []string{"", "NN", "NNS", "NNP", "VB", "VBP", "VBZ", "VBD", "VBN", "VBG", "JJ", "JJR", "JJS",
	"RB", "RBR", "DT", "IN", "PRP", "PRP$", "MD", "CC", "CD", "TO", "EX", "WDT", "WP", "WRB", "UH", "POS",
	".", ",", ":", "HYPH", "-LRB-", "-RRB-", "``", "''", "SYM"}

// closed gives the tag of words that have one, lower case.
var closed = map[string]string{}

func init() {
	for tag, words := range map[string]string{
		"DT":   "the a an this that these those each every some any no all both another either neither such",
		"PRP":  "i you he she it we they me him us them myself yourself himself herself itself ourselves themselves",
		"PRP$": "my your his her its our their",
		"IN": "of in on at by for with from about into over after before under between through during without against " +
			"than as if because while although since until unless whether upon among within across behind beyond per like",
		"CC":  "and or but nor yet",
		"MD":  "can could will would shall should may might must",
		"VBZ": "is has does 's",
		"VBP": "are am have do 're 've 'm",
		"VBD": "was were had did",
		"VB":  "be",
		"VBN": "been",
		"VBG": "being",
		"RB":  "not n't very too also just only never always often then here now so quite rather almost already still even again ever soon once perhaps maybe really",
		"EX":  "there",
		"TO":  "to",
		"WDT": "which",
		"WP":  "who whom what whose",
		"WRB": "when where why how",
		"CD":  "one two three four five six seven eight nine ten hundred thousand million billion",
		"UH":  "yes oh hello hi",
		"JJR": "better worse",
		"JJS": "best worst",
		"MD2": "'ll 'd",
	} {
		if tag == "MD2" {
			tag = "MD"
		}
		for _, w := range strings.Fields(words) {
			closed[w] = tag
		}
	}
}

// irregularForms gives the tag of the commonest irregular verb forms.
var irregularForms = func() map[string]string {
	m := map[string]string{}
	for _, v := range [][3]string{
		{"go", "went", "gone"}, {"see", "saw", "seen"}, {"take", "took", "taken"}, {"give", "gave", "given"},
		{"come", "came", "come"}, {"know", "knew", "known"}, {"write", "wrote", "written"}, {"eat", "ate", "eaten"},
		{"run", "ran", "run"}, {"begin", "began", "begun"}, {"speak", "spoke", "spoken"}, {"break", "broke", "broken"},
		{"choose", "chose", "chosen"}, {"drive", "drove", "driven"}, {"fall", "fell", "fallen"}, {"fly", "flew", "flown"},
		{"grow", "grew", "grown"}, {"throw", "threw", "thrown"}, {"wear", "wore", "worn"}, {"drink", "drank", "drunk"},
		{"sing", "sang", "sung"}, {"swim", "swam", "swum"}, {"get", "got", "got"}, {"make", "made", "made"},
		{"say", "said", "said"}, {"think", "thought", "thought"}, {"tell", "told", "told"}, {"find", "found", "found"},
		{"leave", "left", "left"}, {"feel", "felt", "felt"}, {"bring", "brought", "brought"}, {"buy", "bought", "bought"},
		{"keep", "kept", "kept"}, {"hold", "held", "held"}, {"hear", "heard", "heard"}, {"meet", "met", "met"},
		{"pay", "paid", "paid"}, {"sell", "sold", "sold"}, {"send", "sent", "sent"}, {"sit", "sat", "sat"},
		{"stand", "stood", "stood"}, {"lose", "lost", "lost"}, {"mean", "meant", "meant"}, {"build", "built", "built"},
		{"forget", "forgot", "forgotten"}, {"rise", "rose", "risen"}, {"ride", "rode", "ridden"}, {"steal", "stole", "stolen"},
		{"ring", "rang", "rung"}, {"strike", "struck", "struck"}, {"draw", "drew", "drawn"}, {"blow", "blew", "blown"},
		{"shake", "shook", "shaken"}, {"freeze", "froze", "frozen"}, {"become", "became", "become"}, {"catch", "caught", "caught"},
		{"teach", "taught", "taught"}, {"fight", "fought", "fought"}, {"sleep", "slept", "slept"}, {"spend", "spent", "spent"},
		{"win", "won", "won"}, {"understand", "understood", "understood"}, {"lead", "led", "led"}, {"hang", "hung", "hung"},
		{"stick", "stuck", "stuck"}, {"sink", "sank", "sunk"}, {"hide", "hid", "hidden"}, {"wake", "woke", "woken"},
		{"tear", "tore", "torn"}, {"swear", "swore", "sworn"}, {"lay", "laid", "laid"}, {"deal", "dealt", "dealt"},
		{"feed", "fed", "fed"}, {"flee", "fled", "fled"}, {"sweep", "swept", "swept"}, {"seek", "sought", "sought"},
		{"shrink", "shrank", "shrunk"}, {"spring", "sprang", "sprung"}, {"arise", "arose", "arisen"}, {"lend", "lent", "lent"},
	} {
		m[v[1]] = "VBD"
		if v[2] != v[1] && v[2] != v[0] {
			m[v[2]] = "VBN"
		}
	}
	return m
}()

var english struct {
	once   sync.Once
	tagger *Lexical
	err    error
}

// English returns the tagger for English, over the embedded dictionary.
func English() (*Lexical, error) {
	english.once.Do(func() {
		d, err := spell.English()
		if err != nil {
			english.err = err
			return
		}
		l := &Lexical{tags: lexicalTags, byName: map[string]Tag{}, dict: d}
		for i, t := range l.tags {
			l.byName[t] = Tag(i)
		}
		english.tagger = l
	})
	return english.tagger, english.err
}

// TagOf returns the Tag named name (NN, VBZ), or 0 if there is none.
func (l *Lexical) TagOf(name string) Tag { return l.byName[name] }

// Name returns a Tag's name.
func (l *Lexical) Name(t Tag) string {
	if int(t) < len(l.tags) {
		return l.tags[t]
	}
	return ""
}

// Tag sets the Tag of every token of one sentence.
func (l *Lexical) Tag(sentence []Token) {
	prev := ""
	for i := range sentence {
		t := l.tagOf(sentence, i, prev)
		sentence[i].Tag = l.byName[t]
		prev = t
	}
}

func (l *Lexical) tagOf(sentence []Token, i int, prev string) string {
	text := strings.ReplaceAll(sentence[i].Text, "’", "'")
	w := strings.ToLower(text)
	r := []rune(text)
	if len(r) == 0 {
		return "SYM"
	}
	switch {
	case !unicode.IsLetter(r[0]) && !unicode.IsDigit(r[0]) && r[0] != '\'':
		switch text {
		case ",":
			return ","
		case ";", ":", "--", "...":
			return ":"
		case "-":
			return "HYPH"
		case "(", "[", "{":
			return "-LRB-"
		case ")", "]", "}":
			return "-RRB-"
		case `"`, "“", "‘":
			return "``"
		case "”":
			return "''"
		}
		if strings.Trim(text, ".!?") == "" {
			return "."
		}
		return "SYM"
	case unicode.IsDigit(r[0]):
		return "CD"
	case w == "'s":
		// is or has after a pronoun, the possessive after a noun.
		if prev == "PRP" || prev == "EX" || prev == "WP" || prev == "DT" {
			return "VBZ"
		}
		return "POS"
	case w == "that":
		if i+1 < len(sentence) && unicode.IsLower([]rune(sentence[i+1].Text + " ")[0]) && prev != "VBD" && prev != "VBZ" && prev != "VBP" {
			return "DT"
		}
		return "IN"
	case w == "her":
		if i+1 < len(sentence) && unicode.IsLetter([]rune(sentence[i+1].Text + " ")[0]) {
			return "PRP$"
		}
		return "PRP"
	}
	if t, ok := closed[w]; ok {
		return t
	}
	if t, ok := fixed[w]; ok {
		return t
	}
	if irregularPlurals[w] {
		return "NNS"
	}
	if t, ok := irregularForms[w]; ok {
		if t == "VBD" && helper(prev, sentence, i) {
			return "VBN" // had said, was told
		}
		return t
	}
	forms, known := l.dict.Forms(text)
	capital := unicode.IsUpper(r[0])
	if capital && i > 0 && (!known || forms == 0) {
		return "NNP"
	}
	// An adverb the affix rules did not make from its adjective (easily,
	// probably): the dictionary has it, with no form.
	if known && forms == 0 && len(w) > 4 && strings.HasSuffix(w, "ly") {
		return "RB"
	}
	if !known {
		switch {
		case capital:
			return "NNP"
		case strings.HasSuffix(w, "ly"):
			return "RB"
		case strings.HasSuffix(w, "ing"):
			return "VBG"
		case strings.HasSuffix(w, "ed"):
			return "VBD"
		case strings.HasSuffix(w, "s"):
			return "NNS"
		}
		return "NN"
	}
	nounBefore := prev == "DT" || prev == "JJ" || prev == "PRP$" || prev == "CD" || prev == "IN" || prev == "POS" || prev == "JJR" || prev == "JJS"
	subjectBefore := prev == "PRP" || prev == "NN" || prev == "NNS" || prev == "NNP" || prev == "WP" || prev == "WDT" || prev == "RB"
	switch {
	case forms&spell.FormLy != 0:
		return "RB"
	case forms&spell.FormDegree != 0:
		if strings.HasSuffix(w, "est") {
			return "JJS"
		}
		return "JJR"
	case forms&spell.FormIng != 0:
		return "VBG"
	case forms&spell.FormEd != 0:
		if helper(prev, sentence, i) {
			return "VBN"
		}
		if nounBefore {
			return "JJ"
		}
		return "VBD"
	case forms&spell.FormVerbS != 0:
		if subjectBefore && !nounBefore {
			return "VBZ"
		}
		return "NNS"
	case forms&spell.FormS != 0:
		return "NNS"
	case forms&spell.FormVerb != 0:
		switch {
		case prev == "TO" || prev == "MD":
			return "VB"
		case i > 0 && (strings.EqualFold(sentence[i-1].Text, "n't") || strings.EqualFold(sentence[i-1].Text, "not")):
			return "VB" // do not want
		case nounBefore:
			if forms&spell.FormAdj != 0 && i+1 < len(sentence) && unicode.IsLetter([]rune(sentence[i+1].Text + " ")[0]) {
				return "JJ"
			}
			return "NN"
		case prev == "PRP" || prev == "NNS":
			return "VBP"
		case i == 0:
			return "VB"
		}
		if forms&spell.FormAdj != 0 {
			return "JJ"
		}
		return "NN"
	case forms&spell.FormAdj != 0:
		// A word that only takes -ly or -ness is an adjective before
		// another word, and may be a noun where the phrase ends (an
		// hour, by the hour).
		if nounBefore && (i+1 >= len(sentence) || !unicode.IsLetter([]rune(sentence[i+1].Text + " ")[0])) {
			return "NN"
		}
		return "JJ"
	}
	return "NN"
}

// irregularPlurals are plural nouns that do not end in -s.
var irregularPlurals = map[string]bool{
	"children": true, "men": true, "women": true, "people": true, "teeth": true, "feet": true, "mice": true,
	"geese": true, "oxen": true, "lice": true, "criteria": true, "phenomena": true, "police": true, "cattle": true,
	"bacteria": true, "alumni": true, "fungi": true, "vertebrae": true, "dice": true, "personnel": true,
	"salespeople": true, "townspeople": true, "clergy": true, "larvae": true, "nuclei": true, "stimuli": true,
}

// fixed gives the tag of words that the dictionary's forms mislead
// about: the word lists' affix rules make "thing" an -ing form (of
// "the"), "number" a comparative (of "numb"), "sometimes" a plural, and
// give some common words no form at all.
var fixed = func() map[string]string {
	m := map[string]string{}
	for tag, words := range map[string]string{
		"NN": "thing morning evening number interest news species physics series something anything nothing everything " +
			"family belly lily jelly folly holly assembly monopoly anomaly butterfly gully",
		"JJ": "honest modest earnest rugged wicked early friendly lovely likely unlikely lonely costly lively ugly silly " +
			"holy elderly deadly daily weekly monthly yearly orderly timely",
		"RB":  "sometimes afterwards besides always perhaps kindly",
		"IN":  "towards",
		"JJR": "longer",
	} {
		for _, w := range strings.Fields(words) {
			m[w] = tag
		}
	}
	return m
}()

// helper reports whether the word before token i is a form of have or
// be, so that a past form after it is a participle.
func helper(prev string, sentence []Token, i int) bool {
	for k := i - 1; k >= 0 && k >= i-2; k-- {
		switch strings.ToLower(sentence[k].Text) {
		case "have", "has", "had", "'ve", "is", "are", "was", "were", "be", "been", "being", "am", "'s", "'re", "get", "got", "gets":
			return true
		case "not", "n't", "never", "just", "already", "also", "always":
			continue
		}
		return false
	}
	return false
}
