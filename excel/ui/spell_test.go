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

	h.typeText("Teh quartely totle")
	if !a.ed.active {
		t.Fatal("typing did not start an entry")
	}
	// The word being typed is found but not underlined, in the cell and
	// in the bar that mirrors it.
	if cell, bar := count(); cell != 3 || bar != 3 {
		t.Errorf("entry has %d misspellings in the cell, %d in the bar; want 3 and 3", cell, bar)
	}
	if cell, bar := a.ed.cellSpell.Marked(), a.ed.barSpell.Marked(); cell != 2 || bar != 2 {
		t.Errorf("underlined %d in the cell, %d in the bar; want 2 and 2", cell, bar)
	}
	h.typeText(" ")
	if cell, bar := a.ed.cellSpell.Marked(), a.ed.barSpell.Marked(); cell != 3 || bar != 3 {
		t.Errorf("after the word: underlined %d and %d; want 3 and 3", cell, bar)
	}
	h.press(key.NameReturn, 0)
	if cell, bar := count(); a.ed.active || cell != 0 || bar != 0 {
		t.Errorf("after Enter: active %v, marked %d and %d", a.ed.active, cell, bar)
	}

	// A right-click on a misspelled word of the entry opens its menu
	// and leaves the entry open (a right-click elsewhere in the grid
	// commits it and opens the grid's menu). Esc then closes the menu
	// and nothing else; a second Esc cancels the entry.
	menu := &a.ui.Spell
	h.typeText("Teh totals ")
	rc, _, _ := a.state().view.CellRect(a.ed.row, a.ed.col)
	inCell := f32.Pt(float32(rc.Min.X+12), float32(gridTop+rc.Max.Y-8))
	h.clickMods(inCell, pointer.ButtonSecondary, 0)
	if !a.ed.active || !a.ed.cellSpell.MenuOpen() {
		t.Fatalf("right-click on Teh: entry active %v, spelling menu open %v", a.ed.active, a.ed.cellSpell.MenuOpen())
	}
	h.press(key.NameEscape, 0)
	if !a.ed.active || menu.IsOpen() || a.ed.cell.Text() != "Teh totals " {
		t.Fatalf("Esc with the menu open: entry active %v, menu open %v, text %q", a.ed.active, menu.IsOpen(), a.ed.cell.Text())
	}
	// Choosing the first suggestion corrects the entry in both editors.
	h.clickMods(inCell, pointer.ButtonSecondary, 0)
	h.chooseSpelling(0)
	if got, bar := a.ed.cell.Text(), a.ed.bar.Text(); got != "The totals " || bar != got || !a.ed.active {
		t.Errorf("after the suggestion: cell %q, bar %q, active %v", got, bar, a.ed.active)
	}
	h.press(key.NameEscape, 0)
	if a.ed.active {
		t.Fatal("Esc did not cancel the entry")
	}

	// A correction asked for in the formula bar while the caret is in
	// the cell is kept: the bar becomes the editor being typed in.
	h.typeText("Teh totals ")
	h.barSpelling(0, 3)
	if !a.ed.barSpell.MenuOpen() {
		t.Fatal("no menu on Teh in the formula bar")
	}
	h.chooseSpelling(0)
	h.frame()
	if got, bar := a.ed.cell.Text(), a.ed.bar.Text(); got != "The totals " || bar != got {
		t.Errorf("corrected in the bar: cell %q, bar %q", got, bar)
	}
	h.press(key.NameReturn, 0)
	if got := h.cell("A2").Text; a.ed.active || got != "The totals " {
		t.Errorf("committed %q, active %v", got, a.ed.active)
	}

	// Formulas are not prose; what ExcelLite stores as text is checked,
	// but for a word with a symbol against it (=teh), which never is.
	for f, want := range map[string]int{
		"=SUMM(A1)+teh": 0, "=teh": 0, "+A1*teh": 0, "-SUM(teh)": 0, "=SUM(": 0,
		"- recieved item": 1, "+ teh": 1, " = teh": 1, "'= teh": 1, " =teh": 0,
	} {
		h.typeText(f + " ")
		if cell, bar := count(); cell != want || bar != want {
			t.Errorf("%q: %d found in the cell, %d in the bar, want %d", f, cell, bar, want)
		}
		h.press(key.NameEscape, 0)
	}
}

// chooseSpelling clicks item i of the open spelling menu.
func (h *harness) chooseSpelling(i int) {
	h.t.Helper()
	if !h.a.ui.Spell.IsOpen() {
		h.t.Fatal("no spelling menu is open")
	}
	h.a.ui.Spell.ClickItem(i)
	h.frame()
	h.frame()
}

// barSpelling right-clicks characters [a, b) of the entry in the formula
// bar: the bar is found by the place of its first character, probed along
// the row below the ribbon.
func (h *harness) barSpelling(a, b int) {
	h.t.Helper()
	for y := float32(40); y < float32(gridTop); y += 3 {
		for x := float32(60); x < 400; x += 6 {
			h.clickMods(f32.Pt(x, y), pointer.ButtonSecondary, 0)
			if h.a.ed.barSpell.MenuOpen() {
				return
			}
			if !h.a.ed.active {
				h.t.Fatalf("a right-click at %v,%v ended the entry", x, y)
			}
		}
	}
}
