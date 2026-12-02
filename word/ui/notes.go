// Editing footnotes, endnotes and text boxes, as in Word: a click in a
// note's text at the bottom of its page (or after the text, for an
// endnote) or in a text box edits it, and a click in the body goes back.
// Insert > Footnote (Ctrl+Alt+F) and Endnote (Ctrl+Alt+D) add a note at
// the caret and move into its text. While one is edited d.ed is an
// editor over its blocks and d.hf.view lays them out where they show (see
// hdrftr.go, which edits headers the same way).

package ui

import (
	"gioui.org/f32"

	"officelite/word"
	wl "officelite/word/layout"
	"officelite/word/model"
)

// enterNote starts editing note n's text, reporting false when the note
// isn't on any page.
func (d *window) enterNote(n *model.Note) bool {
	if d.hf.on {
		d.exitHF()
	}
	sp, ok := d.eng.NotePlace(n)
	if !ok {
		return false
	}
	d.enterStory(storyNote, n, &n.Blocks, sp.Pieces[0].Page)
	d.hf.note = n
	d.edited()
	return true
}

// enterTextBox starts editing text box f's text, reporting false when it
// isn't on any page.
func (d *window) enterTextBox(f *model.Floating) bool {
	if d.hf.on {
		d.exitHF()
	}
	sp, ok := d.eng.TextBoxPlace(f)
	if !ok || !f.IsTextBox() {
		return false
	}
	d.enterStory(storyBox, f, &f.Blocks, sp.Pieces[0].Page)
	d.hf.box = f
	d.edited()
	return true
}

// storyAfterLayout lays the edited note or text box out where it shows
// again; when it no longer shows, editing goes back to the body.
func (d *window) storyAfterLayout() {
	var sp wl.StoryPlace
	ok := false
	switch d.hf.story {
	case storyNote:
		sp, ok = d.eng.NotePlace(d.hf.note)
	case storyBox:
		sp, ok = d.eng.TextBoxPlace(d.hf.box)
	}
	if !ok {
		d.exitHF()
		return
	}
	d.hf.page = sp.Pieces[0].Page
	d.hf.view = d.eng.StoryView(d.ed.Doc, sp, d.hf.page)
}

// storyAt returns the note or text box at page point (x, y) on page pg,
// as the key enterStory takes, or nil.
func (d *window) storyAt(page int, x, y float64) any {
	if n, ok := d.eng.NoteAt(page, x, y); ok {
		return n
	}
	if b, ok := d.eng.TextBoxAt(page, x, y); ok {
		g := word.UIFloatEdgeGrab / d.v.scale
		if r := b.R; x-r.X0 < g || r.X1-x < g || y-r.Y0 < g || r.Y1-y < g {
			return nil // on its edge: the box itself is selected, to move it
		}
		return b.F
	}
	return nil
}

// storyPress handles a primary press in the page view for notes and text
// boxes: it starts editing the one under the pointer, and while one is
// edited a press elsewhere goes back to the body (or into the note or box
// it is on). handled reports whether the press was for a story (the
// header logic then leaves it alone) and consumed whether nothing else
// should handle it; a press that only switched stories goes on to place
// the caret in the story it is now in. Headers and footers, edited apart,
// are left to hfPress.
func (d *window) storyPress(p f32.Point) (consumed, handled bool) {
	if d.editingHF() {
		return false, false
	}
	pg, x, y, ok := d.pointerPage(p)
	if !ok {
		return false, false
	}
	at := d.storyAt(pg, x, y)
	if d.hf.on {
		cur := any(d.hf.note)
		if d.hf.story == storyBox {
			cur = d.hf.box
		}
		if at == cur {
			return false, true // in the story being edited: place the caret there
		}
		d.exitHF()
		d.relayout()
		if at == nil {
			return false, false // back in the body: the press goes on as there
		}
	}
	switch s := at.(type) {
	case *model.Note:
		return false, d.enterNote(s)
	case *model.Floating:
		return false, d.enterTextBox(s)
	}
	return false, false
}

// insertNote inserts a footnote (or endnote) at the caret and moves into
// its text after the mark, as Word does. Notes go in the body only.
func (d *window) insertNote(endnote bool) {
	if d.hf.on {
		d.notice = "Footnotes and endnotes can only be inserted in the body of the document."
		return
	}
	n := d.ed.InsertNote(endnote)
	d.edited()
	if n != nil && d.enterNote(n) {
		locs := d.ed.Doc.Locate()
		last := len(locs) - 1
		d.ed.SetCaret(model.Pos{Para: last, Off: locs[last].P.Len()}, false)
		d.edited()
	}
}
