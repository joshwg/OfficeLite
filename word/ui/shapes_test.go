// Tests for the remaining gaps' commands: Insert ▸ Text Box and Shapes
// (a shape selected by a click, a text box by its edge), the Borders and
// Shading dialog on cells and paragraphs, and the Table tab's styles and
// Style Options.

package ui

import (
	"strings"
	"testing"

	"officelite/common/gui"
	"officelite/word/model"
)

// floatsIn lists the document's floating objects.
func floatsIn(d *window) []*model.Floating {
	var out []*model.Floating
	model.Floats(d.doc.Body, func(_ *model.Paragraph, _ int, f *model.Floating) { out = append(out, f) })
	return out
}

// TestInsertShapes inserts a text box, types in it, inserts an oval and
// selects it with a click, and selects the text box by its edge.
func TestInsertShapes(t *testing.T) {
	h := newHarness(t)
	d := h.d
	h.typeText("Anchor paragraph")
	d.insertChosen(insTextBox)
	h.frame()
	if !d.hf.on || d.hf.story != storyBox {
		t.Fatal("not editing the new text box")
	}
	h.typeText("Hello")
	h.frame()
	fs := floatsIn(d)
	if len(fs) != 1 || !fs[0].IsTextBox() || fs[0].Name != "Text Box 1" {
		t.Fatalf("floats %+v", fs)
	}
	if got := fs[0].Blocks[0].(*model.Paragraph).Text(); got != "Hello" {
		t.Errorf("text box text %q", got)
	}
	h.clickAt(0, 450, 300) // the box is at the top left of the text
	if d.hf.on {
		t.Fatal("still in the text box")
	}
	d.insertChosen(insShape + 2) // Oval
	h.frame()
	fs = floatsIn(d)
	var oval, box *model.Floating
	for _, f := range fs {
		switch {
		case f.Shape == "ellipse":
			oval = f
		case f.IsTextBox():
			box = f
		}
	}
	if oval == nil || oval.Name != "Oval 1" || oval.Fill == "" {
		t.Fatalf("oval %+v", oval)
	}
	if d.ed.Undo(); len(floatsIn(d)) != 1 {
		t.Fatal("undo left the oval")
	}
	d.ed.Redo()
	h.frame()
	for _, f := range floatsIn(d) { // undo and redo swapped in copies
		switch {
		case f.Shape == "ellipse":
			oval = f
		case f.IsTextBox():
			box = f
		}
	}
	pg, fb, ok := d.eng.FloatRect(anchorOf(d, oval))
	if !ok {
		t.Fatal("the oval isn't placed")
	}
	h.clickAt(pg, (fb.R.X0+fb.R.X1)/2, fb.R.Y1-8) // below the text box, which it overlaps
	if r := d.ed.SelectedPictureObj(); r == nil || r.Opaque.Float != oval {
		t.Fatal("a click didn't select the oval")
	}
	sp, ok := d.eng.TextBoxPlace(box)
	if !ok {
		t.Fatal("the text box isn't placed")
	}
	r := sp.Pieces[0].R
	h.clickAt(sp.Pieces[0].Page, (r.X0+r.X1)/2, r.Y0+1)
	if d.hf.on {
		t.Fatal("a press on the text box's edge edits its text")
	}
	if r := d.ed.SelectedPictureObj(); r == nil || r.Opaque.Float != box {
		t.Error("a press on the text box's edge didn't select it")
	}
}

// anchorOf is the position of floating object f's anchor run.
func anchorOf(d *window, f *model.Floating) model.Pos {
	for i := 0; i < d.ed.NumParas(); i++ {
		for off := 0; off < d.ed.Para(i).Len(); off++ {
			pos := model.Pos{Para: i, Off: off}
			if r := d.ed.PictureObjAt(pos); r != nil && r.Opaque.Float == f {
				return pos
			}
		}
	}
	return model.Pos{}
}

// TestBordersDialog opens Borders and Shading in a table and on a
// paragraph, draws it, and applies a red box with shading.
func TestBordersDialog(t *testing.T) {
	h := newHarness(t)
	d := h.d
	h.typeText("Boxed text")
	d.openBorders()
	h.frame()
	b := &d.bdr
	if !b.open || b.cells {
		t.Fatalf("open %v, cells %v", b.open, b.cells)
	}
	for _, e := range []int{model.EdgeTop, model.EdgeLeft, model.EdgeBottom, model.EdgeRight} {
		b.edges[e].Value = true
	}
	b.width, b.line, b.shade = 1.5, colorChoice("C00000"), colorChoice("FFF2CC")
	d.applyBorders()
	d.closeDialog(&b.open)
	h.frame()
	p := h.para(0)
	if br := p.Props.Borders[model.EdgeLeft]; br == nil || br.Width != 1.5 || br.Color != "C00000" || p.Props.Shading != "FFF2CC" {
		t.Errorf("paragraph borders %+v shading %q", br, p.Props.Shading)
	}

	h.press("End", 0)
	h.press("Return", 0)
	d.ed.InsertTable(2, 2)
	h.frame()
	d.openBorders()
	h.frame()
	if !b.cells {
		t.Fatal("in a table, but not for cells")
	}
	b.whole.Value = true
	d.loadBorders()
	for e := range b.edges {
		b.edges[e].Value = true
	}
	b.width, b.line, b.shade = 0.75, colorChoice("2E75B6"), colorChoice("")
	d.applyBorders()
	h.frame()
	var tb *model.Table
	for _, blk := range d.doc.Body {
		if x, ok := blk.(*model.Table); ok {
			tb = x
		}
	}
	if br := tb.Rows[1].Cells[1].Borders[model.EdgeTop]; br == nil || br.Width != 0.75 || br.Color != "2E75B6" {
		t.Errorf("inside border %+v", br)
	}
	if got := d.homeExtraItems(); !strings.HasPrefix(got[len(got)-1].Label, "Borders and Shading") {
		t.Errorf("Home menu ends with %q", got[len(got)-1].Label)
	}
}

// TestTableStylesTab gives a table a style and turns Total Row on from
// the Table menu.
func TestTableStylesTab(t *testing.T) {
	h := newHarness(t)
	d := h.d
	d.ed.InsertTable(3, 3)
	h.frame()
	choose := func(label string) {
		d.menuChosen(gui.MenuEvent{Menu: menuTable, Item: tableItem(t, d, label)})
		h.frame()
	}
	choose("Grid Table 5 Dark Accent 1")
	tb := d.doc.Body[0].(*model.Table)
	if st := d.doc.Styles.Find(tb.Style); st == nil || st.Name != "Grid Table 5 Dark Accent 1" {
		t.Fatalf("style %q", tb.Style)
	}
	if !d.menus()[menuTable].Items[tableItem(t, d, "Grid Table 5 Dark Accent 1")].Checked {
		t.Error("the style isn't checked")
	}
	choose("Total Row")
	if tb := d.doc.Body[0].(*model.Table); tb.Look&model.LookLastRow == 0 {
		t.Errorf("look %x", tb.Look)
	}
}
