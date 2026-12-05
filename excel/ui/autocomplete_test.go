package ui

import (
	"path/filepath"
	"testing"

	"gioui.org/io/key"

	"officelite/common/autorecover"
	"officelite/common/proof"
	"officelite/excel/model"
)

// TestAutoComplete checks Excel's AutoComplete: the rest of the one
// entry in the column that starts as typed shows selected, typing on
// replaces it, Enter takes it with the old entry's capitals, Backspace
// drops it, and two candidates, a number, a formula or a gap in the
// column offer nothing.
func TestAutoComplete(t *testing.T) {
	settings := filepath.Join(t.TempDir(), "settings.json")
	old := autorecover.SettingsPath
	autorecover.SettingsPath = func() string { return settings }
	proof.Reload()
	t.Cleanup(func() { proof.Wait(); autorecover.SettingsPath = old; proof.Reload() })

	h := newHarness(t)
	a := h.a
	h.enter("A1", "Region")
	h.enter("A2", "North West")
	h.enter("A3", "Northern Isles")
	h.enter("A4", "South")
	h.enter("A5", "1250")
	h.enter("A6", "=1+1")
	entry := func() (text string, selected string) {
		text = a.ed.cell.Text()
		return text, a.ed.cell.SelectedText()
	}

	// A7 follows the block: "s" is South's start, and no other's.
	h.typeText("s")
	if text, sel := entry(); text != "south" || sel != "outh" {
		t.Fatalf("after s: %q with %q selected, want south with outh", text, sel)
	}
	if bar := a.ed.bar.Text(); bar != "south" {
		t.Errorf("the formula bar shows %q", bar)
	}
	// Typing on replaces the offer; what fits still gets one.
	h.typeText("o")
	if text, sel := entry(); text != "south" || sel != "uth" {
		t.Errorf("after so: %q with %q selected", text, sel)
	}
	// Enter takes it, written as the entry it came from.
	h.press(key.NameReturn, 0)
	h.expect("after Enter", map[string]string{"A7": "South"})

	// Two entries start with "north": nothing until one is left.
	h.typeText("north")
	if text, sel := entry(); text != "north" || sel != "" {
		t.Errorf("after north: %q with %q selected, want no offer", text, sel)
	}
	h.typeText(" ")
	if text, sel := entry(); text != "north West" || sel != "West" {
		t.Errorf("after the space: %q with %q selected", text, sel)
	}
	// Backspace drops the offer and brings none back; typing does.
	h.press(key.NameDeleteBackward, 0)
	if text, sel := entry(); text != "north " || sel != "" {
		t.Errorf("after Backspace: %q with %q selected", text, sel)
	}
	h.typeText("x")
	h.press(key.NameReturn, 0)
	h.expect("typed past the offer", map[string]string{"A8": "north x"})

	// Typed in full in other capitals: stored as the entry is written.
	h.typeText("south")
	if text, sel := entry(); text != "south" || sel != "" {
		t.Errorf("after south: %q with %q selected", text, sel)
	}
	h.press(key.NameReturn, 0)
	h.expect("typed in full", map[string]string{"A9": "South"})
	h.press(key.NameUpArrow, 0)
	h.press(key.NameDeleteForward, 0)
	if got := h.cell("A9").Text; got != "" {
		t.Fatalf("A9 after Delete: %q", got)
	}

	// Not for a number or a formula, nor from one: "1" is not the start
	// of the text "1st quarter", "=" not the start of "=sum" typed as
	// text, and "t" is not completed from a formula whose value is text.
	h.enter("A9", "1st quarter")
	h.enter("A10", "'=sum")
	h.enter("A11", `="to"&"tal"`)
	if got := h.cell("A11").Text; got != "total" {
		t.Fatalf("the formula's value is %q", got)
	}
	h.typeText("1")
	if text, sel := entry(); text != "1" || sel != "" {
		t.Errorf("after 1: %q with %q selected", text, sel)
	}
	h.press(key.NameEscape, 0)
	h.typeText("=")
	if text, sel := entry(); text != "=" || sel != "" {
		t.Errorf("after =: %q with %q selected", text, sel)
	}
	h.press(key.NameEscape, 0)
	h.typeText("t")
	if text, sel := entry(); text != "t" || sel != "" {
		t.Errorf("after t: %q with %q selected (from a formula?)", text, sel)
	}
	h.press(key.NameEscape, 0)
	for _, ref := range []string{"A9", "A10", "A11"} {
		r, c := refPos(ref)
		a.selectRange(a.active, model.Range{R1: r, C1: c, R2: r, C2: c})
		h.frame()
		h.press(key.NameDeleteForward, 0)
	}

	// An entry below the cell counts too, and an arrow key takes the
	// offer as Enter does.
	h.enter("A10", "Quarterly")
	r, c := refPos("A9")
	a.selectRange(a.active, model.Range{R1: r, C1: c, R2: r, C2: c})
	h.frame()
	h.typeText("q")
	if text, sel := entry(); text != "quarterly" || sel != "uarterly" {
		t.Errorf("from the entry below: %q with %q selected", text, sel)
	}
	h.press(key.NameDownArrow, 0)
	h.expect("taken by an arrow", map[string]string{"A9": "Quarterly"})
	// Undo takes the entry out in one step.
	h.press("Z", key.ModShortcut)
	if got := h.cell("A9").Text; got != "" {
		t.Errorf("after Undo A9 is %q", got)
	}

	// An accent or vowel sign that belongs to the letter typed is no
	// place to start an offer.
	h.enter("A9", "e\u0301clair")
	h.enter("A11", "x")
	r, c = refPos("A12")
	a.selectRange(a.active, model.Range{R1: r, C1: c, R2: r, C2: c})
	h.frame()
	h.typeText("e")
	if text, sel := entry(); text != "e" || sel != "" {
		t.Errorf("before a combining accent: %q with %q selected", text, sel)
	}
	h.press(key.NameEscape, 0)

	// Two characters typed before the editor has the focus: the second
	// goes after the first, not after the offer.
	r, c = refPos("A12")
	a.selectRange(a.active, model.Range{R1: r, C1: c, R2: r, C2: c})
	h.frame()
	h.r.Queue(key.EditEvent{Text: "s"}, key.EditEvent{Text: "x"})
	h.frame()
	h.frame()
	if text, _ := entry(); text != "sx" {
		t.Errorf("two characters in one frame: %q", text)
	}
	h.press(key.NameEscape, 0)
	for _, ref := range []string{"A9", "A10", "A11"} {
		r, c := refPos(ref)
		a.selectRange(a.active, model.Range{R1: r, C1: c, R2: r, C2: c})
		h.frame()
		h.press(key.NameDeleteForward, 0)
	}

	// Not across an empty cell: A11 is cut off from the block by A10.
	h.enter("A9", "West")
	r, c = refPos("A11")
	a.selectRange(a.active, model.Range{R1: r, C1: c, R2: r, C2: c})
	h.frame()
	h.typeText("w")
	if text, sel := entry(); text != "w" || sel != "" {
		t.Errorf("below a gap: %q with %q selected", text, sel)
	}
	h.press(key.NameEscape, 0)

	// Off with the predictions setting.
	s := proof.CurrentSettings()
	s.Predict = false
	proof.ApplySettings(s)
	r, c = refPos("A10")
	a.selectRange(a.active, model.Range{R1: r, C1: c, R2: r, C2: c})
	h.frame()
	h.typeText("w")
	if text, sel := entry(); text != "w" || sel != "" {
		t.Errorf("with predictions off: %q with %q selected", text, sel)
	}
}
