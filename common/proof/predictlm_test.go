//go:build !js

package proof

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"officelite/common/proof/lmpredict"
)

// withFakeGuesser makes the grammar model "installed" for one test, its
// guessing done by guess, and returns how many times the windows were
// told to look again.
func withFakeGuesser(t *testing.T, guess guesser, loadErr error) *atomic.Int32 {
	t.Helper()
	dir := t.TempDir()
	oldDir, oldLoad, oldNotify := ModelDir, loadGuesser, OnModelResults
	var notified atomic.Int32
	ModelDir = func() string { return dir }
	loadGuesser = func(string) (guesser, error) { return guess, loadErr }
	OnModelResults = func() { notified.Add(1) }
	resetModel()
	resetPredictLM()
	t.Cleanup(func() {
		WaitPredict(5 * time.Second)
		ModelDir, loadGuesser, OnModelResults = oldDir, oldLoad, oldNotify
		resetModel()
		resetPredictLM()
	})
	return &notified
}

// waitLoaded asks until the model has loaded (the first ask starts it).
func waitLoaded(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		lmp.Lock()
		ok := lmp.guess != nil || (lmp.started && lmp.status != "loading")
		lmp.Unlock()
		if ok {
			return
		}
		PredictAsync("x", "")
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the model did not load")
}

// TestPredictAsync: with the model, a guess is pending at first, then
// known (and the windows are told), and kept: asking again does not
// guess again.
func TestPredictAsync(t *testing.T) {
	tempSettings(t)
	var calls atomic.Int32
	notified := withFakeGuesser(t, func(before string, correct func(string) bool) ([]lmpredict.Guess, error) {
		calls.Add(1)
		if before == "It rel" {
			return []lmpredict.Guess{{Text: "ies", Conf: 0.95}}, nil
		}
		return nil, nil
	}, nil)
	waitLoaded(t)
	WaitPredict(5 * time.Second)
	calls.Store(0)
	notified.Store(0)

	if text, pending := PredictAsync("It rel", ""); text != "" || !pending {
		t.Fatalf("first ask: %q pending=%v, want pending", text, pending)
	}
	if !WaitPredict(5 * time.Second) {
		t.Fatal("no answer")
	}
	if notified.Load() == 0 {
		t.Error("the windows were not told")
	}
	if text, pending := PredictAsync("It rel", ""); text != "ies" || pending {
		t.Fatalf("second ask: %q pending=%v, want ies", text, pending)
	}
	PredictAsync("It rel", "")
	WaitPredict(5 * time.Second)
	if n := calls.Load(); n != 1 {
		t.Errorf("guessed %d times, want once", n)
	}
	if st := PredictionStatus(); st == "" {
		t.Error("the settings page does not say the model predicts")
	}
}

// TestPredictAsyncGate: a guess below the gate, or of one letter, is
// not shown; with fewer than predictStartWords words to go on the gate
// is predictStartGate.
func TestPredictAsyncGate(t *testing.T) {
	tempSettings(t)
	const long = "The committee met on Tuesday and "
	withFakeGuesser(t, func(before string, correct func(string) bool) ([]lmpredict.Guess, error) {
		switch {
		case strings.HasSuffix(before, "unsure"):
			return []lmpredict.Guess{{Text: "word", Conf: predictGate - 0.01}}, nil
		case strings.HasSuffix(before, "short"):
			return []lmpredict.Guess{{Text: "s", Conf: 0.99}}, nil
		case strings.HasSuffix(before, "empty"):
			return []lmpredict.Guess{{Text: "", Conf: 0.99}}, nil
		case strings.HasSuffix(before, "The ") || strings.HasSuffix(before, "Thank "):
			return []lmpredict.Guess{{Text: map[bool]string{true: "following", false: "you"}[strings.HasSuffix(before, "The ")],
				Conf: map[bool]float64{true: 0.16, false: 0.78}[strings.HasSuffix(before, "The ")]}}, nil
		}
		return []lmpredict.Guess{{Text: "fine", Conf: predictGate}}, nil
	}, nil)
	waitLoaded(t)
	for before, want := range map[string]string{
		long + "unsure":       "",
		long + "short":        "s", // one letter: Tab types it and the space
		long + "empty":        "",
		long + "other":        "fine",
		"other":               "", // one word to go on: the start gate
		"The ":                "", // 0.16, in a blank document
		long + "The ":         "following",
		"Thank ":              "you", // sure enough even at the start
		"one two three ":      "",
		"one two three four ": "fine",
	} {
		PredictAsync(before, "")
		WaitPredict(5 * time.Second)
		if text, pending := PredictAsync(before, ""); text != want || pending {
			t.Errorf("%q: %q pending=%v, want %q", before, text, pending, want)
		}
	}
	// The paragraph before counts towards the words.
	PredictAsync("other", "The committee met on Tuesday.")
	WaitPredict(5 * time.Second)
	if text, _ := PredictAsync("other", "The committee met on Tuesday."); text != "fine" {
		t.Errorf("with the paragraph before: %q, want fine", text)
	}
}

// TestPredictAsyncFallback: without the model, or if it fails to load,
// or while predictions are off, nothing is ever pending: the n-gram (or
// nothing) answers at once.
func TestPredictAsyncFallback(t *testing.T) {
	tempSettings(t)
	// Not installed.
	oldDir := ModelDir
	ModelDir = func() string { return "" }
	resetModel()
	resetPredictLM()
	if _, pending := PredictAsync("Thank you f", ""); pending {
		t.Error("pending with no model")
	}
	ModelDir = oldDir
	// Fails to load.
	withFakeGuesser(t, nil, errors.New("broken"))
	PredictAsync("Thank you f", "")
	WaitPredict(5 * time.Second)
	if _, pending := PredictAsync("Thank you f", ""); pending {
		t.Error("pending with a model that failed")
	}
	// Off.
	s := CurrentSettings()
	s.Predict = false
	ApplySettings(s)
	if text, pending := PredictAsync("Thank you f", ""); text != "" || pending {
		t.Errorf("off: %q pending=%v", text, pending)
	}
}

// TestPredictAsyncLatest: while a guess is being made, only the latest
// text asked about waits; the ones in between are dropped.
func TestPredictAsyncLatest(t *testing.T) {
	tempSettings(t)
	release := make(chan struct{})
	var seen []string
	withFakeGuesser(t, func(before string, correct func(string) bool) ([]lmpredict.Guess, error) {
		if before == "a" {
			<-release
		}
		seen = append(seen, before)
		return nil, nil
	}, nil)
	waitLoaded(t)
	WaitPredict(5 * time.Second)
	seen = nil
	PredictAsync("a", "")
	time.Sleep(20 * time.Millisecond) // the loop takes "a" and waits in it
	PredictAsync("ab", "")
	PredictAsync("abc", "")
	close(release)
	WaitPredict(5 * time.Second)
	if len(seen) != 2 || seen[0] != "a" || seen[1] != "abc" {
		t.Errorf("guessed %q, want [a abc]", seen)
	}
}
