// Tests of renaming a document that has never been saved by clicking its
// name in the title bar.

package ui

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// clickTitleName clicks the document's name in the title bar, found by
// trying points from the right end of the bar leftward (the name is the
// first thing there that takes a click), and reports whether the name's
// editor opened.
func (h *harness) clickTitleName() bool {
	for x := float32(1000); x > 60; x -= 10 {
		h.mouse(pointer.Press, f32.Pt(x, 18), 0)
		h.mouse(pointer.Release, f32.Pt(x, 18), 0)
		if h.d.nameEd.Active() {
			return true
		}
	}
	return false
}

// TestRenameUntitled checks that a click on a new document's name lets
// it be renamed, with the typing kept out of the document, that Esc
// keeps the old name, and that a saved document's name can't be clicked.
func TestRenameUntitled(t *testing.T) {
	h := newHarness(t)
	d := h.d
	before := h.text()
	if !h.clickTitleName() {
		t.Fatal("the name didn't open for editing")
	}
	h.frame()
	h.typeText("My Report")
	if got := h.text(); got != before {
		t.Errorf("typing reached the document: %q", got)
	}
	h.press(key.NameReturn, 0)
	if d.nameEd.Active() || d.doc.Name != "My Report" || d.baseName() != "My Report" {
		t.Errorf("after Enter: active %v, name %q", d.nameEd.Active(), d.doc.Name)
	}
	if d.title != "My Report - "+appName {
		t.Errorf("window title %q", d.title)
	}

	h.clickTitleName()
	h.frame()
	h.typeText("Other")
	h.press(key.NameEscape, 0)
	if d.nameEd.Active() || d.doc.Name != "My Report" {
		t.Errorf("after Esc: active %v, name %q", d.nameEd.Active(), d.doc.Name)
	}

	d.path = "/tmp/saved.docx"
	if h.clickTitleName() {
		t.Error("a saved document's name opened for editing")
	}
}
