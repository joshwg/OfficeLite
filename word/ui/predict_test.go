package ui

import (
	"strings"
	"testing"

	"gioui.org/io/key"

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
		case strings.HasSuffix(before, "for your"):
			return " letter"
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
	// Tab takes it; the next one shows at once, and Right Arrow takes that.
	h.press(key.NameTab, 0)
	if got := text(); got != "Thank you for your" {
		t.Fatalf("after Tab: %q", got)
	}
	if got := d.ghostShown(); got != " letter" {
		t.Fatalf("after Tab the prediction is %q", got)
	}
	h.frame()
	h.press(key.NameRightArrow, 0)
	if got := text(); got != "Thank you for your letter" {
		t.Fatalf("after Right Arrow: %q", got)
	}
	// One undo step each.
	d.ed.Undo()
	if got := text(); got != "Thank you for your" {
		t.Errorf("after Undo: %q", got)
	}
	if got := d.ghostShown(); got != "" {
		t.Errorf("a prediction shows after Undo: %q", got)
	}

	// With none showing, Tab types a tab and Right Arrow moves.
	h.press(key.NameTab, 0)
	if got := text(); got != "Thank you for your\t" {
		t.Errorf("Tab without a prediction: %q", got)
	}
	h.press(key.NameDeleteBackward, 0)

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
	if got := d.ghostShown(); got != "" {
		t.Errorf("after Backspace: %q", got)
	}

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
	if got := text(); got != "Thank you f\t" {
		t.Errorf("Tab with the prediction out of view: %q", got)
	}
	h.press(key.NameDeleteBackward, 0)

	// Turned off elsewhere (File, Info, or another window): the one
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
