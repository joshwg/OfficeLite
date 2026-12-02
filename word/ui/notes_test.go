// Tests for editing footnotes, endnotes and text boxes: Insert >
// Footnote moves into the new note's text, typing there changes the
// note, and clicks move between the body, notes and text boxes.

package ui

import (
	"strings"
	"testing"

	"gioui.org/io/key"

	"officelite/common/gui"
	"officelite/word/model"
)

// noteText is the text of a note's first paragraph after its mark.
func noteText(n *model.Note) string {
	return strings.TrimPrefix(n.Blocks[0].(*model.Paragraph).Text(), "￼")
}

// clickAt clicks page point (x, y) on page pg, scrolled into view.
func (h *harness) clickAt(pg int, x, y float64) {
	h.d.v.scrollY = max(h.d.eng.Pages[pg].Top+y-100, 0)
	h.frame()
	h.click(h.viewPoint(pg, x, y), 0)
}

// bodyClick clicks the body's first line, scrolled into view.
func (h *harness) bodyClick() {
	h.d.v.scrollY = 0
	h.frame()
	h.click(h.viewPoint(0, 150, 80), 0)
}

// TestInsertAndEditFootnote inserts a footnote, types its text, clicks
// back into the body and into the note again, and checks Ctrl+Alt+D
// adds an endnote.
func TestInsertAndEditFootnote(t *testing.T) {
	h := newHarness(t)
	d := h.d
	h.typeText("Body text")
	d.menuChosen(gui.MenuEvent{Menu: menuInsert, Item: insFootnote})
	h.frame()
	if !d.hf.on || d.hf.story != storyNote || d.hf.note == nil {
		t.Fatalf("not in the note: on %v story %d", d.hf.on, d.hf.story)
	}
	n := d.hf.note
	h.typeText("A source.")
	h.frame()
	if got := noteText(n); got != " A source." {
		t.Errorf("note text %q", got)
	}
	if got := h.d.bodyEd().Para(0).Text(); got != "Body text￼" {
		t.Errorf("body %q", got)
	}

	// A click in the body goes back to it; a click on the note edits it.
	h.bodyClick()
	if d.hf.on {
		t.Fatal("still in the note after a click in the body")
	}
	sp, ok := d.eng.NotePlace(n)
	if !ok {
		t.Fatal("the note isn't placed")
	}
	r := sp.Pieces[0].R
	h.clickAt(sp.Pieces[0].Page, r.X1-20, (r.Y0+r.Y1)/2)
	if !d.hf.on || d.hf.note != n {
		t.Fatal("a click on the note didn't edit it")
	}
	h.press(key.NameEnd, 0)
	h.typeText("!")
	h.frame()
	if got := noteText(n); got != " A source.!" {
		t.Errorf("note text after the click %q", got)
	}

	h.bodyClick()
	h.press(key.NameEnd, 0)
	h.press("D", key.ModShortcut|key.ModAlt)
	if !d.hf.on || d.hf.note == nil || !d.hf.note.Endnote {
		t.Fatal("Ctrl+Alt+D didn't move into a new endnote")
	}
	if got := noteText(d.hf.note); got != " " {
		t.Errorf("endnote text %q", got)
	}
}

// TestEditTextBox clicks into a text box, types there and clicks out.
func TestEditTextBox(t *testing.T) {
	h := newHarness(t)
	d := h.d
	h.typeText("Anchor")
	box := &model.Floating{W: 200, H: 80, X: 50, Y: 120, Inset: [4]float64{7, 3, 7, 3},
		Blocks: []model.Block{&model.Paragraph{Runs: []model.Run{{Text: "Box"}}}}}
	p := d.ed.Para(0)
	p.Runs = append(p.Runs, model.Run{Kind: model.RunOpaque, Opaque: &model.Opaque{Float: box}})
	d.eng.Invalidate([]*model.Paragraph{p}, true)
	d.ed.Version++
	d.edited()
	h.frame()
	sp, ok := d.eng.TextBoxPlace(box)
	if !ok {
		t.Fatal("the text box isn't placed")
	}
	r := sp.Pieces[0].R
	h.clickAt(sp.Pieces[0].Page, r.X0+60, r.Y0+8)
	if !d.hf.on || d.hf.story != storyBox || d.hf.box != box {
		t.Fatalf("not in the text box: on %v story %d", d.hf.on, d.hf.story)
	}
	h.press(key.NameEnd, 0)
	h.typeText(" text")
	h.frame()
	if got := box.Blocks[0].(*model.Paragraph).Text(); got != "Box text" {
		t.Errorf("box text %q", got)
	}
	h.clickAt(0, 300, 400)
	if d.hf.on {
		t.Error("still in the box after a click outside it")
	}
}
