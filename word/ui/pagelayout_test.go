// Tests for the Layout tab: switching ribbons, the Margins gallery's
// presets and the Custom Margins dialog.

package ui

import (
	"testing"

	"gioui.org/io/key"

	"officelite/common/gui"
	"officelite/word/model"
)

// TestLayoutTabMargins switches to the Layout ribbon, applies the Narrow
// preset undoably, and sets custom margins from the dialog, which rejects
// a non-length and margins wider than the page.
func TestLayoutTabMargins(t *testing.T) {
	h := newHarness(t)
	d := h.d
	h.typeText("Body")
	d.menuChosen(gui.MenuEvent{Menu: menuLayout, Item: gui.MenuTab})
	h.frame()
	if ms := d.menus(); d.tab != tabLayout || !ms[menuLayout].Selected || ms[menuHome].Selected {
		t.Fatalf("tab %d after clicking Layout", d.tab)
	}

	narrow := model.MarginPresets[1]
	d.menuChosen(gui.MenuEvent{Menu: menuLayout, Item: 1})
	h.frame()
	if got := d.doc.Page.Margins(); got != narrow.Margins {
		t.Fatalf("after Narrow: %+v", got)
	}
	if got := d.ed.UndoLabels(); len(got) == 0 || got[0] != "Margins" {
		t.Errorf("undo labels %q", got)
	}
	d.ed.Undo()
	d.edited()
	h.frame()
	if got := d.doc.Page.Margins(); got != model.LetterPage().Margins() {
		t.Fatalf("after undo: %+v", got)
	}

	d.menuChosen(gui.MenuEvent{Menu: menuLayout, Item: marginCustom})
	m := &d.margins
	if !m.open || m.top.Text() != `1"` || m.left.Text() != `1"` || m.multi {
		t.Fatalf("dialog: open %v top %q left %q multi %v", m.open, m.top.Text(), m.left.Text(), m.multi)
	}
	h.frame()
	m.left.SetText("wide")
	if d.applyMarginsDialog() || m.err == "" {
		t.Fatal("a non-length was taken")
	}
	m.left.SetText("5")
	m.right.SetText("4") // 9" of an 8.5" page
	if d.applyMarginsDialog() || m.err == "" {
		t.Fatal("margins wider than the page were taken")
	}
	m.left.SetText("2.54 cm")
	m.right.SetText("1.5")
	if !d.applyMarginsDialog() {
		t.Fatalf("apply: %s", m.err)
	}
	if pg := d.doc.Page; pg.MarginLeft < 71.99 || pg.MarginLeft > 72.01 || pg.MarginRight != 108 {
		t.Errorf("custom margins: left %v right %v", pg.MarginLeft, pg.MarginRight)
	}
	if got := d.ed.UndoLabels(); len(got) == 0 || got[0] != "Custom Margins" {
		t.Errorf("undo labels %q", got)
	}

	d.menuChosen(gui.MenuEvent{Menu: menuHome, Item: gui.MenuTab})
	h.frame()
	if d.tab != tabHome {
		t.Error("Home didn't switch back")
	}
}

// TestEscapeClosesMargins closes the Custom Margins dialog with Esc,
// changing nothing.
func TestEscapeClosesMargins(t *testing.T) {
	h := newHarness(t)
	d := h.d
	d.openMargins()
	h.frame()
	d.margins.top.SetText("3")
	h.press(key.NameEscape, 0)
	if d.margins.open {
		t.Fatal("Esc left the dialog open")
	}
	if d.doc.Page.MarginTop != 72 {
		t.Errorf("top margin %v after Esc", d.doc.Page.MarginTop)
	}
}
