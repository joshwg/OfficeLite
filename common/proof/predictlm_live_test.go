//go:build !js

package proof

import (
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestLivePredict types a paragraph into PredictAsync with the real
// grammar model pack, as WordLite would, one key at a time, and reports
// how long each guess took, first with the grammar checker idle and then
// with it reading a queue of sentences (the model is shared, and
// prediction goes first). It needs the pack, so it runs only when asked:
//
//	OFFICELITE_PREDICT_PACK=~/.local/share/OfficeLite/grammar-model go test ./common/proof -run LivePredict -v
func TestLivePredict(t *testing.T) {
	pack := os.Getenv("OFFICELITE_PREDICT_PACK")
	if pack == "" {
		t.Skip("set OFFICELITE_PREDICT_PACK to a grammar model pack folder")
	}
	tempSettings(t)
	oldDir, oldNotify := ModelDir, OnModelResults
	ModelDir = func() string { return pack }
	OnModelResults = nil
	resetModel()
	resetPredictLM()
	t.Cleanup(func() {
		WaitPredict(30 * time.Second)
		WaitModel(5 * time.Minute)
		ModelDir, OnModelResults = oldDir, oldNotify
		resetModel()
		resetPredictLM()
	})
	t0 := time.Now()
	for PredictionStatus() == "" {
		PredictAsync("x", "")
		if time.Since(t0) > time.Minute {
			lmp.Lock()
			st := lmp.status
			lmp.Unlock()
			t.Fatalf("the model did not load: %s", st)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Logf("prediction model loaded in %v", time.Since(t0).Round(time.Millisecond))

	text := "Thank you for your letter of last week. I am writing to confirm that the committee will meet on Tuesday to discuss the budget for next year, and I hope you will be able to attend."
	pause := time.Duration(0)
	typeIt := func(label string) {
		var ms []float64
		shown := 0
		for i := 1; i <= len(text); i++ {
			before := text[:i]
			t1 := time.Now()
			got, pending := PredictAsync(before, "")
			for pending {
				WaitPredict(10 * time.Second)
				got, pending = PredictAsync(before, "")
			}
			ms = append(ms, float64(time.Since(t1).Microseconds())/1000)
			if got != "" {
				shown++
			}
			time.Sleep(pause)
		}
		sort.Float64s(ms)
		t.Logf("%s: %d keys, %d guesses shown; ms a guess: median %.1f, 90%% %.1f, worst %.1f",
			label, len(ms), shown, ms[len(ms)/2], ms[len(ms)*9/10], ms[len(ms)-1])
	}
	typeIt("grammar idle")

	// The grammar checker busy: a page of sentences to read.
	c, _ := Shared()
	if c == nil {
		t.Fatal("no checker")
	}
	s := CurrentSettings()
	s.Grammar = true
	ApplySettings(s)
	c, _ = Shared()
	var page []string
	for i := 0; i < 40; i++ {
		page = append(page, "Sentence number "+strconv.Itoa(i)+" are a long one that the model have to read with care before it answers.")
	}
	for _, p := range page {
		c.Check(p)
	}
	// Different text, so nothing is cached from the first run.
	text = strings.ReplaceAll(text, "Tuesday", "Thursday")
	text = strings.ReplaceAll(text, "letter", "message")
	typeIt("grammar busy")
	grammarRead := func() (read, left int) {
		model.Lock()
		defer model.Unlock()
		return model.read, len(model.queue)
	}
	read, left := grammarRead()
	t.Logf("grammar: %d sentences read meanwhile, %d still queued", read, left)

	// At a person's pace (about 7 keys a second), with sentences queued
	// again: the grammar checker reads in the gaps between keys.
	for i, p := range page {
		page[i] = strings.Replace(p, "Sentence", "Line", 1)
		c.Check(page[i])
	}
	text = strings.ReplaceAll(text, "Thursday", "Friday")
	text = strings.ReplaceAll(text, "message", "note")
	pause = 150 * time.Millisecond
	before, _ := grammarRead()
	typeIt("grammar busy, typing at 7 keys a second")
	after, left := grammarRead()
	t.Logf("grammar: %d sentences read meanwhile, %d still queued", after-before, left)
}
