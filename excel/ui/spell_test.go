package ui

import (
	"path/filepath"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"officelite/common/autorecover"
	"officelite/common/proof"
)

// TestCellSpelling checks that an entry being typed is checked in the
// cell and in the formula bar, that a formula is not, and that nothing
// is marked once the entry is committed.
func TestCellSpelling(t *testing.T) {
	settings := filepath.Join(t.TempDir(), "settings.json")
	old := autorecover.SettingsPath
	autorecover.SettingsPath = func() string { return settings }
	proof.Reload()
	t.Cleanup(func() { proof.Wait(); autorecover.SettingsPath = old; proof.Reload() })

	h := newHarness(t)
	a := h.a
	count := func() (cell, bar int) { return len(a.ed.cellSpell.Issues()), len(a.ed.barSpell.Issues()) }

	h.typeText("Teh quartely totals ")
	if !a.ed.active {
		t.Fatal("typing did not start an entry")
	}
	if cell, bar := count(); cell != 2 || bar != 2 {
		t.Errorf("entry marked %d in the cell, %d in the bar; want 2 and 2", cell, bar)
	}
	h.press(key.NameReturn, 0)
	if cell, bar := count(); a.ed.active || cell != 0 || bar != 0 {
		t.Errorf("after Enter: active %v, marked %d and %d", a.ed.active, cell, bar)
	}

	// A right-click on a misspelled word of the entry opens its menu
	// and leaves the entry open (a right-click elsewhere in the grid
	// commits it and opens the grid's menu).
	h.typeText("Teh totals ")
	rc, _, _ := a.state().view.CellRect(a.ed.row, a.ed.col)
	h.clickMods(f32.Pt(float32(rc.Min.X+12), float32(gridTop+rc.Max.Y-8)), pointer.ButtonSecondary, 0)
	if !a.ed.active || !a.ed.cellSpell.MenuOpen() {
		t.Errorf("right-click on Teh: entry active %v, spelling menu open %v", a.ed.active, a.ed.cellSpell.MenuOpen())
	}
	h.press(key.NameEscape, 0)
	h.press(key.NameEscape, 0)
	if a.ed.active {
		t.Fatal("Esc did not cancel the entry")
	}

	// Formulas are not prose, however they start.
	for _, f := range []string{"=SUMM(A1)+teh", "+teh", "-teh*2", " =teh"} {
		h.typeText(f)
		if cell, bar := count(); cell != 0 || bar != 0 {
			t.Errorf("%q marked %d in the cell, %d in the bar", f, cell, bar)
		}
		h.press(key.NameEscape, 0)
	}
	for s, want := range map[string]bool{"": false, "teh": false, "=a": true, "  +1": true, "-x": true, "a=b": false} {
		if got := isFormulaEntry(s); got != want {
			t.Errorf("isFormulaEntry(%q) = %v", s, got)
		}
	}
}
