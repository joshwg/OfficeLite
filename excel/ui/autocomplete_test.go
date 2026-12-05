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

	// Not for a number or a formula, nor from one.
	h.typeText("1")
	if text, sel := entry(); text != "1" || sel != "" {
		t.Errorf("after 1: %q with %q selected", text, sel)
	}
	h.press(key.NameEscape, 0)
	h.typeText("=")
	if text, _ := entry(); text != "=" {
		t.Errorf("after =: %q", text)
	}
	h.press(key.NameEscape, 0)

	// Not across an empty cell: A11 is cut off from the block by A10.
	h.enter("A9", "West")
	r, c := refPos("A11")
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
