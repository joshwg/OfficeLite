// Tests for pictures in the window: inserting one at the active cell,
// selecting it with a click, moving it, sizing it by a corner (keeping its
// proportions), deleting it undoably, copying and pasting it, its menu
// commands, and rows inserted above it.

package ui

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"officelite/excel"
	"officelite/excel/model"
	"officelite/excel/render"
)

// pngData is a w × h PNG image.
func pngData(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// picturePt is a point inside a picture (window coordinates): its middle,
// or its bottom-right corner (on the sizing handle).
func (h *harness) picturePt(p *model.Picture, corner bool) f32.Point {
	h.t.Helper()
	rc, ok := h.a.state().view.PictureRect(p)
	if !ok {
		h.t.Fatalf("picture %s not on screen", p.Name)
	}
	if corner {
		return f32.Pt(float32(rc.Max.X-1), float32(gridTop+rc.Max.Y-1))
	}
	return f32.Pt(float32(rc.Min.X+rc.Max.X)/2, float32(gridTop+(rc.Min.Y+rc.Max.Y)/2))
}

// pictureHarness is a harness with a 120 × 60 picture inserted at B2.
func pictureHarness(t *testing.T) *harness {
	h := newHarness(t)
	h.frame()
	h.clickMods(h.cellPt("B2"), pointer.ButtonPrimary, 0)
	h.a.insertPictureData("logo.png", pngData(t, 120, 60), nil)
	h.frame()
	return h
}

// TestInsertPicture: a picture goes in at the active cell at its natural
// size, selected, moving but not sizing with the cells; a file that isn't
// a picture is refused.
func TestInsertPicture(t *testing.T) {
	h := pictureHarness(t)
	a := h.a
	v := &a.state().view
	sh := v.Sheet
	if len(sh.Pictures) != 1 {
		t.Fatalf("%d pictures", len(sh.Pictures))
	}
	p := sh.Pictures[0]
	if p.Name != "Picture 1" || v.SelPicture != p || p.Anchor.From.Row != 1 || p.Anchor.From.Col != 1 || p.Anchor.EditAs != "oneCell" {
		t.Fatalf("inserted %+v, selected %v", p, v.SelPicture == p)
	}
	x0, y0, x1, y1 := render.PictureBox(p, v.Geo)
	if math.Abs(x1-x0-120) > 1 || math.Abs(y1-y0-60) > 1 {
		t.Errorf("size %v × %v, want 120 × 60", x1-x0, y1-y0)
	}
	if !a.modified {
		t.Error("inserting a picture isn't a change")
	}
	a.insertPictureData("notes.txt", []byte("not a picture"), nil)
	if len(sh.Pictures) != 1 || !a.dialog.Visible {
		t.Errorf("a text file: %d pictures, message %v", len(sh.Pictures), a.dialog.Visible)
	}
}

// TestPictureSelectMoveDelete: a click selects a picture, not the cell
// under it; a drag moves it; a corner drag sizes it keeping its
// proportions; Delete deletes it and undo brings it back, still selected.
func TestPictureSelectMoveDelete(t *testing.T) {
	h := pictureHarness(t)
	a := h.a
	v := &a.state().view
	sh := v.Sheet

	h.clickMods(h.cellPt("H20"), pointer.ButtonPrimary, 0)
	if v.SelPicture != nil {
		t.Fatal("a cell click kept the picture selected")
	}
	before := h.active()
	h.clickMods(h.picturePt(sh.Pictures[0], false), pointer.ButtonPrimary, 0)
	if v.SelPicture != sh.Pictures[0] || h.active() != before {
		t.Fatalf("click: selected %v, active %s (was %s)", v.SelPicture != nil, h.active(), before)
	}

	// Move.
	g := v.Geo
	ox0, oy0, ox1, oy1 := render.PictureBox(sh.Pictures[0], g)
	mid := h.picturePt(sh.Pictures[0], false)
	h.dragMods(mid, mid.Add(f32.Pt(50, 30)), 0)
	x0, y0, x1, y1 := render.PictureBox(sh.Pictures[0], g)
	if math.Abs(x0-ox0-50) > 1 || math.Abs(y0-oy0-30) > 1 || math.Abs((x1-x0)-(ox1-ox0)) > 1 {
		t.Fatalf("moved to %v,%v-%v,%v from %v,%v-%v,%v", x0, y0, x1, y1, ox0, oy0, ox1, oy1)
	}
	if v.SelPicture != sh.Pictures[0] {
		t.Error("the moved picture isn't selected")
	}

	// A corner keeps the proportions (2:1) without Shift.
	corner := h.picturePt(sh.Pictures[0], true)
	h.dragMods(corner, corner.Add(f32.Pt(60, 0)), 0)
	x0, y0, x1, y1 = render.PictureBox(sh.Pictures[0], g)
	if w, ht := x1-x0, y1-y0; math.Abs(w-180) > 2 || math.Abs(ht-90) > 2 {
		t.Fatalf("sized to %v × %v, want 180 × 90", w, ht)
	}

	// Arrow keys nudge it.
	x0, _, _, _ = render.PictureBox(sh.Pictures[0], g)
	h.press(key.NameRightArrow, 0)
	if nx, _, _, _ := render.PictureBox(sh.Pictures[0], g); math.Abs(nx-x0-1) > 0.01 {
		t.Errorf("nudged from %v to %v", x0, nx)
	}

	// Delete, undo, redo.
	h.press(key.NameDeleteForward, 0)
	if len(sh.Pictures) != 0 || v.SelPicture != nil {
		t.Fatalf("delete: %d pictures", len(sh.Pictures))
	}
	h.press("Z", key.ModShortcut)
	if len(sh.Pictures) != 1 {
		t.Fatalf("undo: %d pictures", len(sh.Pictures))
	}
	h.press("Y", key.ModShortcut)
	if len(sh.Pictures) != 0 {
		t.Fatalf("redo: %d pictures", len(sh.Pictures))
	}
}

// TestPictureCopyPasteMenu: Ctrl+C and Ctrl+V paste a copy offset from
// the original; the menu's Send to Back and Reset Picture Size work.
func TestPictureCopyPasteMenu(t *testing.T) {
	h := pictureHarness(t)
	a := h.a
	v := &a.state().view
	sh := v.Sheet
	first := sh.Pictures[0]
	h.press("C", key.ModShortcut)
	if a.ch.picClip == nil {
		t.Fatal("nothing copied")
	}
	a.paste(a.ch.picClipText)
	h.frame()
	if len(sh.Pictures) != 2 || sh.Pictures[1].Name != "Picture 2" || v.SelPicture != sh.Pictures[1] {
		t.Fatalf("paste: %d pictures, selected %v", len(sh.Pictures), v.SelPicture)
	}
	ax, ay, _, _ := render.PictureBox(sh.Pictures[0], v.Geo)
	bx, by, _, _ := render.PictureBox(sh.Pictures[1], v.Geo)
	if math.Abs(bx-ax-20) > 1 || math.Abs(by-ay-20) > 1 {
		t.Errorf("pasted at %v,%v, original at %v,%v", bx, by, ax, ay)
	}

	// Send the copy to the back.
	a.reorderPicture(0)
	if sh.Pictures[0].Name != "Picture 2" || sh.Pictures[1].Name != first.Name || v.SelPicture != sh.Pictures[0] {
		t.Fatalf("send to back: %s, %s", sh.Pictures[0].Name, sh.Pictures[1].Name)
	}

	// Stretch it, then reset its size.
	p := sh.Pictures[0]
	x0, y0, _, _ := render.PictureBox(p, v.Geo)
	a.placePicture(0, [4]float64{x0, y0, x0 + 300, y0 + 40})
	a.resetPictureSize()
	x0, y0, x1, y1 := render.PictureBox(sh.Pictures[0], v.Geo)
	if math.Abs(x1-x0-120) > 1 || math.Abs(y1-y0-60) > 1 {
		t.Errorf("reset to %v × %v", x1-x0, y1-y0)
	}
}

// TestPictureFollowsInsertedRows: rows inserted above a picture move it,
// undoably.
func TestPictureFollowsInsertedRows(t *testing.T) {
	h := pictureHarness(t)
	a := h.a
	sh := a.wb.Sheets[0]
	a.selectRange(0, model.Range{R1: 0, C1: 0, R2: 1, C2: excel.MaxCols - 1})
	h.frame()
	h.press("=", key.ModShortcut|key.ModShift)
	if r := sh.Pictures[0].Anchor.From.Row; r != 3 {
		t.Fatalf("after inserting 2 rows: from row %d", r)
	}
	h.press("Z", key.ModShortcut)
	if r := sh.Pictures[0].Anchor.From.Row; r != 1 {
		t.Fatalf("undo: from row %d", r)
	}
}
