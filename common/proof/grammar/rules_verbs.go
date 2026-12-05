// Rules about verbs: agreement with a pronoun subject, and the form a
// verb takes after a helper.
//
// All of them look for a pronoun that starts a clause (Sentence.
// ClauseStart): there it is the subject of the verb that follows. A
// pronoun elsewhere may end a clause the next word is no part of
// (everything he did went wrong; the dog we had ate everything).

package grammar

import (
	"strings"

	"officelite/common/proof/spell"
)

func init() {
	register(&Rule{
		Name: "pronoun-agreement", Title: "Verb and subject", Group: "Agreement",
		About: "A verb form that does not go with its pronoun subject: he don't, they was.",
		Check: pronounAgreement,
		Bad: [][2]string{
			{"He don't know.", "He doesn't know."},
			{"They was late.", "They were late."},
			{"She have a dog.", "She has a dog."},
			{"We was there.", "We were there."},
			{"I is happy.", "I am happy."},
			{"It don't matter.", "It doesn't matter."},
			{"You was right.", "You were right."},
			{"They has gone.", "They have gone."},
			{"He are my friend.", "He is my friend."},
			{"We wasn't ready, but they was.", "We weren't ready, but they were."},
		},
		Good: []string{
			"He doesn't know.", "They were late.", "If he were here, we would go.", "I wish she were here.",
			"Did he have time?", "Does she do it?", "My brother and I are here.", "You and he are friends.",
			"I suggest he have a look.", "They insisted she do it.", "What you see is what you get.",
			"Let him have it.", "The people around me are kind.", "Neither he nor I have it.", "All I have is this.",
			"Those of you who are here.", "He who does not work.", "It is they who have it.",
			"The book I gave you is red.", "Can he do it?", "So do I.", "Nor does he.",
			"Chapter I is short.", "World War I has been called the Great War.", "Here i is the imaginary unit.",
			"I'd rather he were honest.", "It is imperative he have access.", "The singular they is now accepted.",
			"Everything he did went wrong.", "Column i has the dates.", "In this equation, I is the current in amperes.",
			"I is the ninth letter of the alphabet.", "In the second case, I is negative.", "IT are looking into the outage.", "Everyone but you was invited.",
			"No one but you has the key.", "He, she, it are all third-person pronouns.",
		},
	})
	register(&Rule{
		Name: "verb-after-helper", Title: "Verb form", Group: "Verb forms",
		About: "A past or -s form after a helper that takes the base form: didn't went, can goes.",
		Check: verbAfterHelper,
		Bad: [][2]string{
			{"I didn't went there.", "I didn't go there."},
			{"He can goes now.", "He can go now."},
			{"She did not knew it.", "She did not know it."},
			{"We will walked home.", "We will walk home."},
			{"He doesn't likes it.", "He doesn't like it."},
			{"They could not came.", "They could not come."},
		},
		Good: []string{
			"I didn't go there.", "He can go now.", "I could cut it.", "They will read it.", "He must have gone.",
			"She will be seen.", "You can set it.", "He did his work.", "I can only hope.", "They do work hard.",
			"We will see.", "It may well be.", "Everything he did went wrong.", "What he did changed everything.",
			"We do repairs and alterations.", "It does wonders for the skin.", "They do used cars and vans.",
			"You can left-click the icon.", "I will saw the plank in half.", "He could fell a tree in minutes.",
			"It does bore me.", "They did found the company in 1990.", "The work they do helps people.",
			"You cannot left align text in this view.", "We must needs depart before dawn.", "They will cost more.",
		},
	})
	register(&Rule{
		Name: "past-participle", Title: "Verb form", Group: "Verb forms",
		About: "The past form where the participle belongs, and the other way: have went, I seen.",
		Check: pastParticiple,
		Bad: [][2]string{
			{"I have went there.", "I have gone there."},
			{"She has wrote a book.", "She has written a book."},
			{"They had ran away.", "They had run away."},
			{"We have not took it.", "We have not taken it."},
			{"I seen him yesterday.", "I saw him yesterday."},
			{"He done it again.", "He did it again."},
		},
		Good: []string{
			"I have gone there.", "She wrote a book.", "Have you seen it?", "What have they done?", "I had it done.",
			"The one I saw.", "He was seen.", "They have run.", "Having seen it, I left.", "We got it done.",
			"The work he has done is good.", "Well done.", "Have they gone?", "What is done is done.",
			"Everything we had went into the business.", "The money he had ran out.", "The dog we had ate everything.",
			"I have rose bushes in the garden.", "They have saw blades in stock.", "Am I done?", "Am I seen as weak?",
			"Have your sister and he seen it?", "All he had was a suitcase.", "I have Drew to thank for that.",
		},
	})
	register(&Rule{
		Name: "double-comparative", Title: "Double comparative", Group: "Verb forms",
		About: `"more" or "most" before a word that is already a comparative: more better.`,
		Check: doubleComparative,
		Bad: [][2]string{
			{"This is more better.", "This is better."},
			{"He is the most fastest runner.", "He is the fastest runner."},
			{"It is more easier now.", "It is easier now."},
		},
		Good: []string{
			"This is better.", "More older people came.", "He is the fastest.", "It is more easy to use.",
			"We need more bigger boxes.", "Most younger voters agree.", "More or less.", "The more the better.",
			"He is the most honest man I know.", "The show attracted the most interest.", "I'll explain more later.",
			"We need more better-trained staff.", "Most later regretted it.", "There are more lower down the page.",
			"The driver with the most fastest laps wins.", "Is more better?", "She has won the most best actress awards.",
			"There are far more poorer than richer families.", "We got more better players this year.",
		},
	})
}

// The verb forms a pronoun subject must not take, with the right form,
// and the same with n't.
var (
	agreement = map[string]map[string]string{
		"I":    {"is": "am", "are": "am", "has": "have", "does": "do"},
		"he":   {"are": "is", "were": "was", "have": "has", "do": "does"},
		"she":  {"are": "is", "were": "was", "have": "has", "do": "does"},
		"it":   {"are": "is", "were": "was", "have": "has", "do": "does"},
		"we":   {"is": "are", "was": "were", "has": "have", "does": "do"},
		"you":  {"is": "are", "was": "were", "has": "have", "does": "do"},
		"they": {"is": "are", "was": "were", "has": "have", "does": "do"},
	}
	negative = map[string]string{
		"am": "am not", "is": "isn't", "are": "aren't", "was": "wasn't", "were": "weren't",
		"has": "hasn't", "have": "haven't", "does": "doesn't", "do": "don't",
	}
)

// mood are words after which "he have" or "she were" is right: a wish, a
// demand, a condition, or a helper that the subject follows in a
// question.
var mood = []string{
	"if", "wish", "wishes", "wished", "though", "whether", "unless", "lest", "suppose", "supposing", "rather", "sooner",
	"time", "suggest", "suggests", "suggested", "insist", "insists", "insisted", "demand", "demands", "demanded",
	"recommend", "recommends", "recommended", "require", "requires", "required", "request", "requested", "ask",
	"asks", "asked", "propose", "proposed", "important", "essential", "vital", "necessary", "imperative", "crucial",
	"better", "forbid", "dare", "that", "let", "make", "made", "see", "saw", "watch", "watched", "help", "helped",
	"do", "does", "did", "can", "could", "will", "would", "shall", "should", "may", "might", "must", "have", "has", "had",
}

func pronounAgreement(s *Sentence, report func(Issue)) {
	for i := 0; i+1 < s.Len(); i++ {
		// The pronoun as written: "I" in capitals only (not the
		// variable i, which ClauseStart would also pass).
		subject := s.Tokens[i].Text
		if subject != "I" {
			subject = s.Lower[i]
		}
		right, bad := agreement[subject][s.Lower[i+1]]
		if !bad || s.Touching(i+1) || !s.ClauseStart(i) || i > 0 && s.Is(i-1, ":", "(") {
			continue
		}
		// IT are looking into it: the department, not the pronoun. And
		// "he, she, it are pronouns": a list of them.
		if s.Abbreviation(i) || i >= 2 && s.Is(i-1, ",") && s.Is(i-2, "he", "she", "it", "you", "we", "they", "i") {
			continue
		}
		// "I is" only where the sentence starts with it and goes on as a
		// person would: a capital I is also a current, a matrix, a volume
		// and a letter (In this equation, I is the current).
		if subject == "I" && (i > 0 || s.HasTag(i+2, "DT", "VBN", "VBD") || s.Is(i+2, "worth", "for", "proportional", "equal", "also", "often", "always", "usually")) {
			continue
		}
		// "I is" only where "I" is the pronoun: not "Chapter I is" (not
		// a clause start) nor a list item "I is for ice".
		wished := false
		for k := 0; k < i; k++ {
			wished = wished || s.Is(k, mood...)
		}
		if wished || s.Is(i+2, "for") && subject == "I" {
			continue
		}
		if s.Is(i+2, "n't") && s.Touching(i+2) {
			report(s.Replace(i+1, i+3, "Use \""+negative[right]+"\" with \""+s.Tokens[i].Text+"\".", negative[right]))
			continue
		}
		report(s.Replace(i+1, i+2, "Use \""+right+"\" with \""+s.Tokens[i].Text+"\".", right))
	}
}

func verbAfterHelper(s *Sentence, report func(Issue)) {
	for i := 1; i+1 < s.Len(); i++ {
		// A pronoun that starts its clause, then the helper, so that
		// "can" and "will" are not nouns and the next word is the
		// helper's verb.
		modal := s.Is(i, "can", "could", "will", "would", "shall", "should", "may", "might", "must")
		do := s.Is(i, "do", "does", "did")
		if !modal && !do || !s.Is(i-1, "i", "you", "he", "she", "it", "we", "they") || !s.ClauseStart(i-1) {
			continue
		}
		v := i + 1
		negated := s.Is(v, "n't", "not")
		if negated {
			v++
		}
		// do, does and did take a noun as readily as a verb (we do
		// repairs), so only with "not": didn't went.
		if do && !negated || v >= s.Len() || !s.Word(v) || s.Is(v+1, "-") {
			continue
		}
		base, sure := s.baseForm(v)
		if !sure || base == s.Lower[v] || base == "be" {
			continue
		}
		// cannot left align, must needs go; and a name: I will Drew's way.
		if s.Is(v, "left", "right") && s.Is(v+1, "align", "click", "justify", "shift", "join", "pad", "trim") || s.Is(v, "needs") && s.Is(i, "must") ||
			v > 0 && s.capitalised(v) && !s.Shouted() {
			continue
		}
		// The word must be nothing but that form: not a base verb too
		// (saw, fell, found, left as in left-click, bore) nor a noun.
		f, _ := s.Forms(v)
		if f&spell.FormVerb != 0 || s.Is(v, "left", "felt", "rose", "lay", "bit", "wound", "ground", "bore", "saw", "fell", "found", "thought", "made", "met") && !negated {
			continue
		}
		report(s.Replace(v, v+1, "Use the base form \""+base+"\" after \""+s.Lower[i]+"\".", base))
	}
}

// plainPast are past forms that are nothing else: not also a noun or an
// adjective (rose, saw, spoke, stole, broke, fell, bore, wound, ground).
var plainPast = map[string]bool{
	"went": true, "did": true, "came": true, "ran": true, "ate": true, "took": true, "gave": true, "wrote": true,
	"drove": true, "flew": true, "knew": true, "grew": true, "threw": true, "began": true, "drank": true,
	"sang": true, "swam": true, "chose": true, "froze": true, "wore": true, "shook": true, "blew": true, "drew": true,
	"rode": true, "rang": true, "forgave": true, "became": true,
}

func pastParticiple(s *Sentence, report func(Issue)) {
	for i := 0; i+1 < s.Len(); i++ {
		if !s.Is(i, "i", "you", "he", "she", "it", "we", "they") || !s.ClauseStart(i) {
			continue
		}
		// I have went: a pronoun subject, have, and a past form.
		if s.Is(i+1, "have", "has", "had", "'ve") {
			v := i + 2
			if s.Is(v, "n't", "not", "never", "just", "already", "always") {
				v++
			}
			// Not a name: I have Drew to thank.
			if v < s.Len() && plainPast[s.Lower[v]] && (!s.capitalised(v) || s.Shouted()) {
				part := participleOfPast[s.Lower[v]]
				report(s.Replace(v, v+1, "Use the participle \""+part+"\" after \""+s.Lower[i+1]+"\".", part))
			}
			continue
		}
		// I seen, he done: a participle with no helper anywhere before
		// it in the sentence (not "Am I done?", "Have you and he seen").
		if s.Is(i, "i", "he", "she", "we", "they") && s.Is(i+1, "seen", "done") && !s.Touching(i+1) && !s.Is(i+2, "by", "with", "as", "?") {
			helped := false
			for k := 0; k < i; k++ {
				helped = helped || s.Is(k, "have", "has", "had", "'ve", "is", "are", "was", "were", "am", "be", "been", "being", "having", "get", "got", "gets", "'s", "'d", "'re", "'m")
			}
			if !helped && !s.Is(s.Len()-1, "?") {
				past := pastOfParticiple[s.Lower[i+1]]
				report(s.Replace(i+1, i+2, "Use the past form \""+past+"\", or add \"have\".", past))
			}
		}
	}
}

func doubleComparative(s *Sentence, report func(Issue)) {
	for i := 1; i+1 < s.Len(); i++ {
		if !s.Is(i, "more", "most") || s.Touching(i+1) {
			continue
		}
		// The next word is a comparative: irregular, or an -er or -est
		// form, and nothing else, of an adjective the dictionary has (not
		// honest or interest, which are words in their own right, nor
		// later).
		w := s.Lower[i+1]
		f, _ := s.Forms(i + 1)
		degree := s.Is(i+1, "better", "worse", "best", "worst") || f == spell.FormDegree && s.adjectiveBase(w) &&
			!s.Is(i+1, "later", "earlier", "lower", "higher", "further", "upper", "inner", "outer", "former", "latter", "elder")
		if !degree || s.Is(i+2, "-") {
			continue
		}
		// "the most fastest laps": the greatest number of them, when a
		// plural follows. "Is more better?": more of it. "More poorer
		// than richer families": more of the one than of the other.
		plural := false
		for k := i + 2; k < s.Len() && k <= i+4 && s.Word(k); k++ {
			f, _ := s.Forms(k)
			plural = plural || f&spell.FormS != 0
		}
		if plural || s.Is(i-1, "is", "are", "was", "were") && (i == 1 || s.Is(i-2, ",")) && s.Is(s.Len()-1, "?") || s.Is(i+2, "than") && s.HasTag(i+3, "JJR") {
			continue
		}
		// "more better" after a verb of being, "the most fastest". Not
		// "more older people", "most younger voters": more, or most, of
		// them.
		most := s.Is(i, "most") && s.Is(i-1, "the") && (strings.HasSuffix(w, "est") || w == "best" || w == "worst")
		more := s.Is(i, "more") && s.Is(i-1, "is", "are", "was", "were", "be", "been", "'s", "much", "even", "far", "and", "become", "becomes", "became", "get", "gets", "got", "seems", "seem", "looks", "feels", "information") &&
			!strings.HasSuffix(w, "est") && !s.HasTag(i+2, "NN", "NNS", "NNP", "NNPS", "JJ")
		if most || more {
			report(s.Replace(i, i+2, "\""+w+"\" is already a comparative: leave out \""+s.Lower[i]+"\".", s.Tokens[i+1].Text))
		}
	}
}

// adjectiveBase reports whether w is an -er or -est form whose base the
// dictionary has as an adjective: bigger of big, easier of easy.
func (s *Sentence) adjectiveBase(w string) bool {
	for _, suffix := range []string{"est", "er"} {
		b, ok := strings.CutSuffix(w, suffix)
		if !ok || len(b) < 2 {
			continue
		}
		bases := []string{b, b + "e"}
		if n := len(b); b[n-1] == b[n-2] {
			bases = append(bases, b[:n-1])
		}
		if strings.HasSuffix(b, "i") {
			bases = append(bases, b[:len(b)-1]+"y")
		}
		for _, base := range bases {
			if f, ok := s.dict.Forms(base); ok && f&spell.FormAdj != 0 {
				return true
			}
		}
	}
	return false
}
