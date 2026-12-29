package ui

import (
	"strings"
	"testing"

	"gioui.org/io/key"

	"officelite/common/gui"
	"officelite/common/proof"
)

// TestPrediction checks the grey text after the caret: it shows after
// typing at the end of a paragraph, Tab and Right Arrow put it in, and
// any other change of the text or the caret takes it away; without one,
// Tab and Right Arrow do what they always did.
func TestPrediction(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	proof.Predictor = func(before string) string {
		switch {
		case strings.Contains(before, "Thank you f") && !strings.Contains(before, "for"):
			return "or your"
		case strings.HasSuffix(before, "for your "):
			return "letter"
		}
		return ""
	}
	t.Cleanup(func() { proof.Predictor = nil })
	text := func() string { return d.ed.Para(d.ed.Sel.Caret.Para).Text() }

	h.typeText("Thank you ")
	if got := d.ghostShown(); got != "" {
		t.Errorf("after \"Thank you \": %q", got)
	}
	h.typeText("f")
	if got := d.ghostShown(); got != "or your" {
		t.Fatalf("after \"Thank you f\": %q", got)
	}
	h.frame()
	if !d.ghost.drawn {
		t.Fatal("the prediction was not drawn")
	}
	// Tab takes it, with a space; the next one shows at once, and Right
	// Arrow takes that, without one.
	h.press(key.NameTab, 0)
	if got := text(); got != "Thank you for your " {
		t.Fatalf("after Tab: %q", got)
	}
	if got := d.ghostShown(); got != "letter" {
		t.Fatalf("after Tab the prediction is %q", got)
	}
	h.frame()
	h.press(key.NameRightArrow, 0)
	if got := text(); got != "Thank you for your letter" {
		t.Fatalf("after Right Arrow: %q", got)
	}
	// One undo step each.
	d.ed.Undo()
	if got := text(); got != "Thank you for your " {
		t.Errorf("after Undo: %q", got)
	}
	if got := d.ghostShown(); got != "" {
		t.Errorf("a prediction shows after Undo: %q", got)
	}

	// With none showing, Tab after text does nothing (TestTabWithoutPrediction)
	// and Right Arrow moves.
	h.press(key.NameTab, 0)
	if got := text(); got != "Thank you for your " {
		t.Errorf("Tab without a prediction: %q", got)
	}

	// Moving the caret, or Backspace, takes the prediction away, and Tab
	// then is a tab again.
	h.press(key.NameReturn, 0)
	h.typeText("Thank you f")
	h.frame()
	h.press(key.NameLeftArrow, 0)
	if got := d.ghostShown(); got != "" {
		t.Errorf("after Left Arrow: %q", got)
	}
	h.press(key.NameRightArrow, 0)
	if got := d.ghostShown(); got != "" || text() != "Thank you f" {
		t.Errorf("back at the end: prediction %q, text %q", got, text())
	}
	h.typeText(" f")
	h.press(key.NameDeleteBackward, 0)
	h.press(key.NameDeleteBackward, 0)

	// Not inside a paragraph: only at its end.
	h.press(key.NameReturn, 0)
	h.typeText("x")
	h.press(key.NameHome, 0)
	h.typeText("Thank you f")
	if got := d.ghostShown(); got != "" {
		t.Errorf("inside a paragraph: %q", got)
	}

	// With a selection the typed text replaces it, and the prediction
	// follows as usual.
	h.press(key.NameReturn, 0)
	h.press(key.NameEnd, key.ModShortcut)
	h.press(key.NameReturn, 0)
	h.typeText("Thank you f")
	if got := d.ghostShown(); got != "or your" {
		t.Errorf("in a new last paragraph: %q", got)
	}

	// Shift+Tab and Ctrl+Right do not take it.
	h.frame()
	h.press(key.NameTab, key.ModShift)
	h.press(key.NameRightArrow, key.ModShortcut)
	if got := text(); got != "Thank you f" {
		t.Errorf("after Shift+Tab and Ctrl+Right: %q", got)
	}

	// A prediction scrolled out of view is not taken: Tab types a tab.
	h.press(key.NameDeleteBackward, 0)
	h.typeText("f")
	h.frame()
	if !d.ghost.drawn {
		t.Fatal("the prediction was not drawn before scrolling")
	}
	d.v.scrollY += 5000
	h.frame()
	if d.ghost.drawn {
		t.Error("a prediction scrolled out of view counts as drawn")
	}
	h.press(key.NameTab, 0)
	if got := text(); got != "Thank you f" {
		t.Errorf("Tab with the prediction out of view: %q", got)
	}

	// Turned off elsewhere (the settings page, or another window): the one
	// showing goes at once.
	h.press(key.NameDeleteBackward, 0)
	h.typeText("f")
	h.frame()
	off := proof.CurrentSettings()
	off.Predict = false
	proof.ApplySettings(off)
	h.frame()
	h.press(key.NameTab, 0)
	if got := text(); got != "Thank you f\t" {
		t.Errorf("Tab after predictions were turned off elsewhere: %q", got)
	}
	h.press(key.NameDeleteBackward, 0)
	off.Predict = true
	proof.ApplySettings(off)

	// The Review menu turns it off for every window, and saves that.
	if !d.reviewMenu().Items[revPredict].Checked {
		t.Error("Show Text Predictions is not checked")
	}
	d.reviewChosen(revPredict)
	h.saved()
	h.typeText(" Thank you f")
	if got := d.ghostShown(); got != "" {
		t.Errorf("with predictions off: %q", got)
	}
	if proof.Reload(); proof.CurrentSettings().Predict {
		t.Error("the setting was not saved")
	}
}

// TestPredictionKeptWhileTyped: typing what the grey text shows keeps
// the rest of it without asking again; typing something else drops it
// and asks.
func TestPredictionKeptWhileTyped(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	var asked []string
	proof.Predictor = func(before string) string {
		asked = append(asked, before)
		if strings.HasSuffix(before, "Thank you f") {
			return "or"
		}
		return ""
	}
	t.Cleanup(func() { proof.Predictor = nil })

	h.typeText("Thank you f")
	if got := d.ghostShown(); got != "or" {
		t.Fatalf("after \"Thank you f\": %q", got)
	}
	asked = nil
	h.typeText("o")
	if got := d.ghostShown(); got != "r" {
		t.Errorf("typing the prediction's first letter: %q, want r", got)
	}
	if len(asked) != 0 {
		t.Errorf("asked again for %q while typing the prediction", asked)
	}
	// Typed to its end: nothing left, so it asks.
	h.typeText("r")
	if len(asked) != 1 {
		t.Errorf("asked %d times after finishing the prediction, want once", len(asked))
	}
	// Another letter than the one shown: asks.
	h.press(key.NameReturn, 0)
	h.typeText("Thank you f")
	asked = nil
	h.typeText("x")
	if got := d.ghostShown(); got != "" || len(asked) != 1 {
		t.Errorf("after a letter not shown: %q, asked %d times", got, len(asked))
	}
}

// TestPredictionArrivesLater: with the grammar model the guess comes a
// moment after the key; the window shows it when it draws next, and not
// if the caret moved or the text changed meanwhile.
func TestPredictionArrivesLater(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	ready := map[string]bool{}
	proof.AsyncPredictor = func(before string) (string, bool) {
		if !strings.HasSuffix(before, "Thank you f") {
			return "", false
		}
		if !ready[before] {
			return "", true
		}
		return "or", false
	}
	t.Cleanup(func() { proof.AsyncPredictor = nil })

	h.typeText("Thank you f")
	if got := d.ghostShown(); got != "" {
		t.Fatalf("before the guess is known: %q", got)
	}
	ready["Thank you f"] = true
	h.frame()
	if got := d.ghostShown(); got != "or" || !d.ghost.drawn {
		t.Fatalf("after the guess is known: %q drawn=%v", got, d.ghost.drawn)
	}
	h.press(key.NameTab, 0)
	if got := d.ed.Para(d.ed.Sel.Caret.Para).Text(); got != "Thank you for " {
		t.Errorf("after Tab: %q", got)
	}

	// The caret moved before the guess came: it is not shown.
	h.press(key.NameReturn, 0)
	h.typeText("Thank you f")
	h.press(key.NameLeftArrow, 0)
	ready["Thank you f"] = true
	h.press(key.NameRightArrow, 0)
	h.frame()
	if got := d.ghostShown(); got != "" {
		t.Errorf("after the caret moved: %q", got)
	}
}

// TestPredictionSpace: Tab puts a space after the word it takes;
// closing punctuation typed next takes the space's place, anything else
// (a letter, an opening bracket, or after the caret moved) leaves it.
func TestPredictionSpace(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	proof.Predictor = func(before string) string {
		if strings.HasSuffix(before, "Thank you f") {
			return "or"
		}
		return ""
	}
	t.Cleanup(func() { proof.Predictor = nil })
	text := func() string { return d.ed.Para(d.ed.Sel.Caret.Para).Text() }
	take := func() {
		t.Helper()
		h.typeText("Thank you f")
		h.frame()
		h.press(key.NameTab, 0)
		if got := text(); !strings.HasSuffix(got, "Thank you for ") {
			t.Fatalf("after Tab: %q", got)
		}
	}
	for _, c := range []struct{ typed, want string }{
		{",", "Thank you for,"},
		{".", "Thank you for."},
		{"?", "Thank you for?"},
		{")", "Thank you for)"},
		{"y", "Thank you for y"},
		{"(", "Thank you for ("},
	} {
		take()
		h.typeText(c.typed)
		if got := text(); got != c.want {
			t.Errorf("typing %q after Tab: %q, want %q", c.typed, got, c.want)
		}
		h.press(key.NameReturn, 0)
	}
	// Only straight after it: a second mark keeps the first's place.
	take()
	h.typeText(".")
	h.typeText(".")
	if got := text(); got != "Thank you for.." {
		t.Errorf("two marks: %q", got)
	}
	h.press(key.NameReturn, 0)
	// The caret moved away and back: the space stays.
	take()
	h.press(key.NameLeftArrow, 0)
	h.press(key.NameRightArrow, 0)
	h.typeText(",")
	if got := text(); got != "Thank you for ," {
		t.Errorf("after the caret moved: %q", got)
	}
}

// TestPredictionContext: the model reads the paragraph before as well.
func TestPredictionContext(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	var ctx []string
	proof.AsyncPredictor = func(before string) (string, bool) { return "", false }
	t.Cleanup(func() { proof.AsyncPredictor = nil })
	h.typeText("The committee met on Tuesday.")
	h.press(key.NameReturn, 0)
	h.typeText("It voted")
	ctx = append(ctx, d.ghost.context)
	if ctx[0] != "The committee met on Tuesday." {
		t.Errorf("context %q", ctx[0])
	}
}

// TestPredictionAfterBackspace: backing up while typing at the end of a
// paragraph asks again for the shorter text, so the prediction stays
// and changes with it (Jeff's example: "...bright t" shows "onight",
// "to" shows "night", Backspace brings "onight" back).
func TestPredictionAfterBackspace(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	proof.Predictor = func(before string) string {
		switch {
		case strings.HasSuffix(before, "bright "):
			return "and"
		case strings.HasSuffix(before, "bright t"):
			return "onight"
		case strings.HasSuffix(before, "bright"):
			return " and"
		}
		return ""
	}
	t.Cleanup(func() { proof.Predictor = nil })
	h.typeText("The stars are particularly bright ")
	if got := d.ghostShown(); got != "and" {
		t.Fatalf("after the space: %q", got)
	}
	h.typeText("t")
	if got := d.ghostShown(); got != "onight" {
		t.Fatalf("after t: %q", got)
	}
	h.typeText("o")
	if got := d.ghostShown(); got != "night" {
		t.Fatalf("after to: %q", got)
	}
	h.press(key.NameDeleteBackward, 0)
	if got := d.ghostShown(); got != "onight" {
		t.Errorf("after Backspace: %q, want onight", got)
	}
	h.press(key.NameDeleteBackward, 0)
	if got := d.ghostShown(); got != "and" {
		t.Errorf("after a second Backspace: %q, want and", got)
	}
	h.press(key.NameDeleteBackward, 0)
	if got := d.ghostShown(); got != " and" {
		t.Errorf("after a third Backspace: %q, want \" and\"", got)
	}
	// Tab still takes one shown after Backspace.
	h.frame()
	h.press(key.NameTab, 0)
	if got := d.ed.Para(d.ed.Sel.Caret.Para).Text(); got != "The stars are particularly bright and " {
		t.Errorf("Tab after Backspace: %q", got)
	}
}

// TestPredictionBackToLastLetter: the whole predicted word typed, then
// its last letter backspaced over, brings the one-letter guess back
// (Jeff, 2026-12-28: "the suggestion does not come back").
func TestPredictionBackToLastLetter(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	proof.Predictor = func(before string) string {
		switch {
		case strings.HasSuffix(before, "bright "):
			return "tonight"
		case strings.HasSuffix(before, "bright tonigh"):
			return "t"
		}
		return ""
	}
	t.Cleanup(func() { proof.Predictor = nil })
	h.typeText("The stars are bright ")
	h.typeText("tonight")
	if got := d.ghostShown(); got != "" {
		t.Fatalf("after the whole word: %q", got)
	}
	h.press(key.NameDeleteBackward, 0)
	if got := d.ghostShown(); got != "t" {
		t.Errorf("after Backspace: %q, want t", got)
	}
	h.frame()
	h.press(key.NameTab, 0)
	if got := d.ed.Para(d.ed.Sel.Caret.Para).Text(); got != "The stars are bright tonight " {
		t.Errorf("Tab: %q", got)
	}
}

// TestTabWithoutPrediction: with predictions on, Tab after text with no
// prediction showing does nothing, before any text it types a tab, and
// Ctrl+Tab always does; with predictions off Tab types a tab anywhere.
func TestTabWithoutPrediction(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	proof.Predictor = func(string) string { return "" }
	t.Cleanup(func() { proof.Predictor = nil })
	text := func() string { return d.ed.Para(d.ed.Sel.Caret.Para).Text() }
	h.press(key.NameTab, 0)
	h.press(key.NameTab, 0)
	if got := text(); got != "\t\t" {
		t.Errorf("Tab at the start: %q", got)
	}
	h.typeText("Hello world")
	h.press(key.NameTab, 0)
	if got := text(); got != "\t\tHello world" {
		t.Errorf("Tab after text, nothing predicted: %q", got)
	}
	h.press(key.NameTab, key.ModShortcut)
	if got := text(); got != "\t\tHello world\t" {
		t.Errorf("Ctrl+Tab after text: %q", got)
	}
	// After a line break, as at the start of the paragraph.
	h.press(key.NameReturn, key.ModShift)
	h.press(key.NameTab, 0)
	if got := text(); got != "\t\tHello world\t\n\t" {
		t.Errorf("Tab after a line break: %q", got)
	}
	h.typeText("xy")
	// A selection that starts after text: nothing either.
	d.ed.Move(-1, false, true)
	h.press(key.NameTab, 0)
	if got := text(); got != "\t\tHello world\t\n\txy" {
		t.Errorf("Tab over a selection after text: %q", got)
	}
	d.ed.Move(1, false, false)
	off := proof.CurrentSettings()
	off.Predict = false
	proof.ApplySettings(off)
	h.frame()
	h.press(key.NameTab, 0)
	if got := text(); got != "\t\tHello world\t\n\txy\t" {
		t.Errorf("Tab with predictions off: %q", got)
	}
}

// TestLiteralTabRequest: a tab asked for from outside Gio (Ctrl+Tab or
// Option+Tab on a Mac, gui.RequestLiteralTab) goes into the focused
// window, after text and with predictions on.
func TestLiteralTabRequest(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	proof.Predictor = func(string) string { return "" }
	t.Cleanup(func() { proof.Predictor = nil })
	h.typeText("Name")
	if !d.v.focused {
		t.Fatal("the harness window has no focus")
	}
	gui.RequestLiteralTab()
	h.frame()
	h.typeText("Date")
	if got := d.ed.Para(d.ed.Sel.Caret.Para).Text(); got != "Name\tDate" {
		t.Errorf("after the request: %q", got)
	}
	// Without the focus, a request is not taken, and it does not wait.
	d.v.focused = false
	gui.RequestLiteralTab()
	h.frame()
	if got := gui.TakeLiteralTabs(); got != 1 {
		t.Errorf("an unfocused window took the request (%d left)", got)
	}
}
