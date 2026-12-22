// Tests of renaming a workbook that has never been saved by clicking its
// name in the title bar.

package ui

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// clickTitleName clicks the workbook's name in the title bar, found by
// trying points from the right end of the bar leftward (the name is the
// first thing there that takes a click), and reports whether the name's
// editor opened.
func (h *harness) clickTitleName() bool {
	for x := float32(900); x > 60; x -= 10 {
		h.clickMods(f32.Pt(x, 18), pointer.ButtonPrimary, 0)
		if h.a.title.Active() {
			return true
		}
	}
	return false
}

// typeTitle types s over the selection of the focused editor.
func (h *harness) typeTitle(s string) {
	h.r.Queue(key.EditEvent{Range: h.r.EditorState().Selection.Range, Text: s})
	h.frame()
}

// TestRenameUntitled checks that a click on a new workbook's name lets it
// be renamed (Enter takes it, Esc keeps the old one, a bad name keeps the
// editor open), that the grid's keys leave it alone, and that a saved
// workbook's name can't be clicked.
func TestRenameUntitled(t *testing.T) {
	h := newHarness(t)
	a := h.a
	old := a.wb.Name
	if !h.clickTitleName() {
		t.Fatal("the name didn't open for editing")
	}
	h.frame()
	h.typeTitle("MyFavoriteSheet")
	if !a.title.Active() || a.wb.Name != old {
		t.Fatalf("typing: active %v, name %q", a.title.Active(), a.wb.Name)
	}
	if a.ed.active || h.cell("A1").Text != "" {
		t.Errorf("typing reached the grid: editing %v, A1 %+v", a.ed.active, h.cell("A1"))
	}
	h.press(key.NameReturn, 0)
	if a.title.Active() || a.wb.Name != "MyFavoriteSheet" || a.baseName() != "MyFavoriteSheet" {
		t.Errorf("after Enter: active %v, name %q", a.title.Active(), a.wb.Name)
	}

	h.clickTitleName()
	h.frame()
	h.typeTitle("Other")
	h.press(key.NameEscape, 0)
	if a.title.Active() || a.wb.Name != "MyFavoriteSheet" {
		t.Errorf("after Esc: active %v, name %q", a.title.Active(), a.wb.Name)
	}

	h.clickTitleName()
	h.frame()
	h.typeTitle("a/b")
	h.press(key.NameReturn, 0)
	if !a.title.Active() || a.wb.Name != "MyFavoriteSheet" {
		t.Errorf("bad name: active %v, name %q", a.title.Active(), a.wb.Name)
	}
	h.press(key.NameEscape, 0)

	a.path = "/tmp/saved.xlsx"
	if h.clickTitleName() {
		t.Error("a saved workbook's name opened for editing")
	}
}
