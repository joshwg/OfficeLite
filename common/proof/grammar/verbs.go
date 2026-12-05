// Irregular verbs, and finding a verb's base form.

package grammar

import (
	"strings"

	"officelite/common/proof/spell"
)

// irregular lists verbs whose past or participle is not the base with
// -ed: base, past, participle. Verbs whose three forms are alike (cut,
// put, set) are left out: nothing can be said about them.
var irregular = [][3]string{
	{"be", "was", "been"}, {"bear", "bore", "borne"}, {"beat", "beat", "beaten"}, {"become", "became", "become"},
	{"begin", "began", "begun"}, {"bite", "bit", "bitten"}, {"blow", "blew", "blown"}, {"break", "broke", "broken"},
	{"bring", "brought", "brought"}, {"build", "built", "built"}, {"buy", "bought", "bought"},
	{"catch", "caught", "caught"}, {"choose", "chose", "chosen"}, {"come", "came", "come"},
	{"do", "did", "done"}, {"draw", "drew", "drawn"}, {"drink", "drank", "drunk"}, {"drive", "drove", "driven"},
	{"eat", "ate", "eaten"}, {"fall", "fell", "fallen"}, {"feel", "felt", "felt"}, {"fight", "fought", "fought"},
	{"find", "found", "found"}, {"fly", "flew", "flown"}, {"forget", "forgot", "forgotten"},
	{"forgive", "forgave", "forgiven"}, {"freeze", "froze", "frozen"}, {"get", "got", "got"},
	{"give", "gave", "given"}, {"go", "went", "gone"}, {"grow", "grew", "grown"}, {"have", "had", "had"},
	{"hear", "heard", "heard"}, {"hide", "hid", "hidden"}, {"hold", "held", "held"}, {"keep", "kept", "kept"},
	{"know", "knew", "known"}, {"leave", "left", "left"}, {"lose", "lost", "lost"}, {"make", "made", "made"},
	{"mean", "meant", "meant"}, {"meet", "met", "met"}, {"pay", "paid", "paid"}, {"ride", "rode", "ridden"},
	{"ring", "rang", "rung"}, {"rise", "rose", "risen"}, {"run", "ran", "run"}, {"say", "said", "said"},
	{"see", "saw", "seen"}, {"sell", "sold", "sold"}, {"send", "sent", "sent"}, {"shake", "shook", "shaken"},
	{"sing", "sang", "sung"}, {"sink", "sank", "sunk"}, {"sit", "sat", "sat"}, {"sleep", "slept", "slept"},
	{"speak", "spoke", "spoken"}, {"spend", "spent", "spent"}, {"stand", "stood", "stood"},
	{"steal", "stole", "stolen"}, {"swim", "swam", "swum"}, {"take", "took", "taken"},
	{"teach", "taught", "taught"}, {"tear", "tore", "torn"}, {"tell", "told", "told"},
	{"think", "thought", "thought"}, {"throw", "threw", "thrown"}, {"understand", "understood", "understood"},
	{"wake", "woke", "woken"}, {"wear", "wore", "worn"}, {"win", "won", "won"}, {"write", "wrote", "written"},
}

var (
	baseOfPast       = map[string]string{} // went → go
	baseOfParticiple = map[string]string{} // gone → go
	participleOfPast = map[string]string{} // went → gone, where they differ
	pastOfParticiple = map[string]string{} // gone → went, where they differ
)

func init() {
	for _, v := range irregular {
		if v[1] != v[0] {
			baseOfPast[v[1]] = v[0]
		}
		if v[2] != v[0] {
			baseOfParticiple[v[2]] = v[0]
		}
		if v[1] != v[2] {
			participleOfPast[v[1]] = v[2]
			pastOfParticiple[v[2]] = v[1]
		}
	}
	baseOfPast["were"] = "be"
}

// baseForm returns the base form of a verb in the past, the participle
// or the -s form (went, gone, goes, walked, walks give go, walk), and
// whether it is sure: the form must be irregular, or one the dictionary
// derives from a verb that is itself in the dictionary.
func (s *Sentence) baseForm(i int) (string, bool) {
	w := s.Lower[i]
	if b, ok := baseOfPast[w]; ok {
		return b, true
	}
	if b, ok := baseOfParticiple[w]; ok {
		return b, true
	}
	switch w {
	case "has":
		return "have", true
	case "does":
		return "do", true
	case "goes":
		return "go", true
	case "is", "are", "am":
		return "be", true
	}
	forms, ok := s.dict.Forms(w)
	if !ok {
		return "", false
	}
	var stems []string
	switch {
	case forms&spell.FormEd != 0:
		if t, ok := strings.CutSuffix(w, "ied"); ok {
			stems = append(stems, t+"y")
		}
		if t, ok := strings.CutSuffix(w, "ed"); ok {
			stems = append(stems, t, t+"e")
		}
	case forms&spell.FormVerbS != 0:
		if t, ok := strings.CutSuffix(w, "ies"); ok {
			stems = append(stems, t+"y")
		}
		if t, ok := strings.CutSuffix(w, "es"); ok {
			stems = append(stems, t)
		}
		if t, ok := strings.CutSuffix(w, "s"); ok {
			stems = append(stems, t)
		}
	}
	for _, stem := range stems {
		if f, ok := s.dict.Forms(stem); ok && f&spell.FormVerb != 0 {
			return stem, true
		}
	}
	return "", false
}
