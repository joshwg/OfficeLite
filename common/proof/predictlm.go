//go:build !js

// Text prediction by the grammar model, when it is installed: the model
// run as a next-word model (package lmpredict) guesses the rest of the
// word being typed. It saves about three times the keys the n-gram does
// (spike, 2026-12-27: 18% against 5.5% at the same gate), but a guess
// takes 10 to 100 ms, too slow for a window's frame. So PredictAsync
// answers at once from what is known and leaves the rest to a goroutine
// that guesses the latest text asked about (an older request is dropped
// unanswered) and calls OnModelResults when it has an answer; the window
// asks again when it draws.
//
// The model is the grammar checker's, loaded once for both (the engine
// shares the weights) and run in the foreground: a guess goes ahead of
// the grammar checker's sentences (engine.Foreground). Until the model
// has loaded, or if it is not installed or fails, the n-gram predicts.

package proof

import (
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"officelite/common/proof/engine"
	"officelite/common/proof/llm"
	"officelite/common/proof/lmpredict"
	"officelite/common/proof/spell"
)

// What a guess must be to be shown: the model's confidence at least
// predictGate, at least predictMinChars characters, and one word (a phrase
// added almost nothing in the spike). The gate is low on purpose: a wrong
// guess costs the user nothing (typing on ignores it), so it is set for
// the most keys saved. Typing six texts (2026-12-27, Tab adding the space
// after the word): gate 0.8 saved 23% of keys, 0.5 35%, 0.3 41%, 0.2
// 43% with a guess after most keys, about half of them right (Jeff,
// 2026-12-27: "80% is much too high. Wrong guesses cost the user
// nothing"); Jeff then set 0.1 (2026-12-28).
//
// With almost nothing to go on (the first words of a document, after
// nothing or a short heading) the model guesses poorly: in a blank
// document "The " gets "following" at 0.16, "Our " "goal" at 0.13. So
// until predictStartWords words come before the caret (the paragraph
// before counted too), the gate is predictStartGate, which still lets
// "Thank you" (0.78), "We are" (0.66), "I have" (0.47), "It is" (0.43)
// and "In the" (0.37) through (Jeff, 2026-12-28: "Higher cut-off for the
// first few words only").
//
// A one-letter guess is shown too: Tab types it and the space after it,
// so it saves a key, and it is what brings the guess back when the last
// letter of a word is backspaced over ("tonigh" + "t"; Jeff,
// 2026-12-28). Typing the six texts at gate 0.1 with Tab's space, one
// letter at least saved 1 to 2 points more than two letters on every
// text (IEEE paper 48.2% against 47.2%, held-out books 51.1 / 50.1,
// Gatsby 35.7 / 33.6) and was right a little more often
// (spikes/predict-llm/sim-floor005.txt).
const (
	predictStartGate  = 0.3
	predictStartWords = 4
	predictGate       = 0.1
	predictMinChars   = 1
	predictCacheMax   = 256 // answers kept, by text
)

// guesser is a loaded model's guessing, for one text before the caret,
// with correct deciding which words may be offered.
type guesser func(before string, correct func(string) bool) ([]lmpredict.Guess, error)

// loadGuesser loads the model in pack dir for guessing. Tests replace it.
var loadGuesser = func(dir string) (guesser, error) {
	threads := min(max(runtime.NumCPU()/2, 1), 8) // as the grammar model
	s, err := engine.LoadStream(filepath.Join(dir, llm.LibDir), filepath.Join(dir, llm.ModelFile), threads, 0)
	if err != nil {
		return nil, err
	}
	p := &lmpredict.Predictor{S: s, MaxWords: 1, Floor: predictGate}
	return func(before string, correct func(string) bool) (gs []lmpredict.Guess, err error) {
		p.Correct = correct
		engine.Foreground(func() { gs, err = p.Predict(before) })
		return gs, err
	}, nil
}

var lmp struct {
	sync.Mutex
	started bool
	guess   guesser // nil until loaded, or if it failed
	status  string  // "loading", "in use", or why not
	want    string  // the latest text asked about and not answered
	pending bool
	wake    chan struct{}
	cache   map[string]string // answers by text ("" for nothing to show)
	order   []string          // cache's keys, oldest first
	epoch   int               // raised by resetPredictLM: an older loop stops
	busy    bool
	// The dictionary for the language last used.
	lang    Lang
	correct func(string) bool
	// How long guesses took, for the settings page.
	made  int
	spent time.Duration
}

// predictLM answers for the model: the guess for before if it is known,
// else pending (the goroutine is asked). ok is false when the model
// cannot answer (not installed, loading, failed): the n-gram should.
func predictLM(before string) (text string, pending, ok bool) {
	model.Lock()
	dir := packDir()
	model.Unlock()
	lmp.Lock()
	defer lmp.Unlock()
	if !lmp.started {
		if dir == "" {
			return "", false, false
		}
		lmp.started = true
		lmp.status = "loading"
		lmp.cache = map[string]string{}
		lmp.wake = make(chan struct{}, 1)
		go predictLoop(dir, lmp.epoch, lmp.wake)
	}
	if lmp.guess == nil {
		return "", false, false // loading, or it failed
	}
	if t, done := lmp.cache[before]; done {
		return t, false, true
	}
	lmp.want, lmp.pending = before, true
	select {
	case lmp.wake <- struct{}{}:
	default:
	}
	return "", true, true
}

// predictLoop loads the model, then guesses what is asked for as long
// as the program runs.
func predictLoop(dir string, epoch int, wake chan struct{}) {
	t0 := time.Now()
	g, err := loadGuesser(dir)
	lmp.Lock()
	if lmp.epoch != epoch {
		lmp.Unlock()
		return
	}
	if err != nil {
		lmp.status = "could not be loaded: " + err.Error()
		lmp.Unlock()
		log.Printf("text prediction model: %v", err)
		return
	}
	lmp.guess, lmp.status = g, "in use"
	lmp.Unlock()
	log.Printf("text prediction: the model loaded from %s in %v", dir, time.Since(t0).Round(time.Millisecond))
	for {
		lmp.Lock()
		if lmp.epoch != epoch {
			lmp.Unlock()
			return
		}
		if !lmp.pending {
			lmp.busy = false
			lmp.Unlock()
			<-wake
			continue
		}
		lmp.busy = true
		before := lmp.want
		lmp.pending = false
		if _, done := lmp.cache[before]; done { // asked again while it was being made
			lmp.Unlock()
			continue
		}
		lmp.Unlock()

		correct := predictDictionary()
		t1 := time.Now()
		gs, err := guessSafely(g, before, correct)
		took := time.Since(t1)
		if _, crashed := err.(modelPanic); crashed {
			lmp.Lock()
			if lmp.epoch == epoch {
				lmp.guess, lmp.status = nil, "stopped: "+err.Error()
				lmp.busy = false
			}
			lmp.Unlock()
			log.Printf("text prediction model: %v", err)
			return
		}
		if err != nil {
			log.Printf("text prediction model: %v", err)
		}
		text := ""
		if len(gs) > 0 && gs[0].Conf >= gateFor(before) && utf8.RuneCountInString(gs[0].Text) >= predictMinChars {
			text = gs[0].Text
		}
		lmp.Lock()
		if lmp.epoch != epoch {
			lmp.Unlock()
			return
		}
		lmp.made++
		lmp.spent += took
		if len(lmp.order) >= predictCacheMax {
			delete(lmp.cache, lmp.order[0])
			lmp.order = lmp.order[1:]
		}
		if _, had := lmp.cache[before]; !had {
			lmp.order = append(lmp.order, before)
		}
		lmp.cache[before] = text
		lmp.Unlock()
		if f := OnModelResults; f != nil {
			f() // the window asks again when it draws
		}
	}
}

// gateFor returns the gate for a guess after before (the paragraph
// before and the text up to the caret): higher with fewer than
// predictStartWords words to go on.
func gateFor(before string) float64 {
	if len(strings.Fields(before)) < predictStartWords {
		return predictStartGate
	}
	return predictGate
}

// guessSafely makes one guess; a panic in the model stops the model,
// not the program.
func guessSafely(g guesser, before string, correct func(string) bool) (gs []lmpredict.Guess, err error) {
	defer func() {
		if r := recover(); r != nil {
			gs, err = nil, modelPanic{r}
		}
	}()
	return g(before, correct)
}

// predictDictionary returns the words a guess may offer: right in the
// language chosen for spelling, the user's own words included. It is
// made again only when the language changes (the user's words are read
// as they are).
func predictDictionary() func(string) bool {
	shared.Lock()
	load()
	lang, user := shared.settings.Lang, shared.user
	shared.Unlock()
	lmp.Lock()
	defer lmp.Unlock()
	if lmp.correct != nil && lmp.lang == lang {
		return lmp.correct
	}
	variant, ok := variantOf(lang)
	if !ok {
		return func(string) bool { return false }
	}
	sp, err := spell.New(variant, user)
	if err != nil {
		return func(string) bool { return false }
	}
	lmp.lang, lmp.correct = lang, sp.Correct
	return sp.Correct
}

// PredictionStatus says, for the settings page, what makes the
// predictions: "" when it is the n-gram.
func PredictionStatus() string {
	lmp.Lock()
	defer lmp.Unlock()
	switch {
	case !lmp.started:
		return ""
	case lmp.guess != nil && lmp.made > 0:
		return fmt.Sprintf("the grammar model (%.0f ms a guess)", float64(lmp.spent.Microseconds())/1000/float64(lmp.made))
	case lmp.guess != nil:
		return "the grammar model"
	}
	return "" // loading or failed: the n-gram
}

// WaitPredict returns when no guess is asked for or being made, or after
// timeout: for tests.
func WaitPredict(timeout time.Duration) bool {
	end := time.Now().Add(timeout)
	for time.Now().Before(end) {
		lmp.Lock()
		idle := !lmp.started || (lmp.status != "loading" && !lmp.pending && !lmp.busy)
		lmp.Unlock()
		if idle {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

// resetPredictLM forgets the model's prediction, for tests.
func resetPredictLM() {
	lmp.Lock()
	defer lmp.Unlock()
	if lmp.wake != nil {
		close(lmp.wake)
	}
	lmp.epoch++
	lmp.wake = nil
	lmp.started, lmp.guess, lmp.status = false, nil, ""
	lmp.want, lmp.pending, lmp.busy = "", false, false
	lmp.cache, lmp.order = nil, nil
	lmp.correct, lmp.made, lmp.spent = nil, 0, 0
}
