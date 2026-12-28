package proof

import (
	"officelite/common/proof/ngram"
	"officelite/common/proof/spell"
)

// Predict returns the text likely to follow before, the text of a
// paragraph up to the caret, for a window to show after the caret and put
// in when the user takes it: the rest of the word being typed, perhaps
// with a word or two more, or a space and the next word. It is "" when
// nothing is likely enough (most of the time), and while Settings.Predict
// is off.
//
// The words come from package ngram's model. Only words that are right
// in the language chosen for spelling are offered (color or colour), and
// the user's own words count as right.
func Predict(before string) string {
	shared.Lock()
	load()
	on, allowed, gen := shared.settings.Predict, shared.allowed, shared.gen
	if shared.allowedGen != gen {
		allowed = nil // the language or the user's words changed since
	}
	lang, user := shared.settings.Lang, shared.user
	shared.Unlock()
	if !on {
		return ""
	}
	if Predictor != nil {
		return Predictor(before)
	}
	m, err := ngram.English()
	if err != nil {
		return ""
	}
	dict, err := spell.English()
	if err != nil {
		return ""
	}
	if allowed == nil {
		// Once per language chosen and per change of the user's
		// dictionary: which of the model's words are right.
		variant, ok := variantOf(lang)
		if !ok {
			return ""
		}
		sp, err := spell.New(variant, user)
		if err != nil {
			return ""
		}
		allowed = m.Allowed(sp.Correct)
		shared.Lock()
		if shared.gen == gen { // nothing changed meanwhile
			shared.allowed, shared.allowedGen = allowed, gen
		}
		shared.Unlock()
	}
	return m.Predict(before, ngram.Options{Allowed: allowed, Others: dict.CountPrefix})
}

// PredictAsync is Predict for a window, which cannot wait: with the
// grammar model installed and loaded, the model guesses (predictlm.go),
// and when its guess for before is not known yet, PredictAsync returns
// pending, asks for it, and calls OnModelResults once it is known; the
// window then asks again with the same text. Otherwise, and while the
// model loads, it is Predict (the n-gram), never pending.
//
// context is the text before the paragraph (the paragraph before it, say),
// for the model to read too; the n-gram does not use it.
func PredictAsync(before, context string) (text string, pending bool) {
	shared.Lock()
	load()
	on := shared.settings.Predict
	shared.Unlock()
	if !on {
		return "", false
	}
	if AsyncPredictor != nil {
		return AsyncPredictor(before)
	}
	if Predictor != nil {
		return Predictor(before), false
	}
	lmBefore := before
	if context != "" {
		lmBefore = context + "\n" + before
	}
	if t, p, ok := predictLM(lmBefore); ok {
		return t, p
	}
	return Predict(before), false
}

// AsyncPredictor, if set, answers PredictAsync in place of the models
// while predictions are on: tests of the windows set it to have a guess
// arrive later.
var AsyncPredictor func(before string) (text string, pending bool)

// Predictor, if set, predicts in place of the model while predictions
// are on. Tests of the windows set it, to know what will be offered.
var Predictor func(before string) string

// variantOf returns the dictionary's spelling variant for a language.
func variantOf(l Lang) (spell.Variant, bool) {
	switch l {
	case EnglishUS:
		return spell.US, true
	case EnglishGB:
		return spell.GBIse, true
	case EnglishGBOxford:
		return spell.GBIze, true
	}
	return 0, false
}
