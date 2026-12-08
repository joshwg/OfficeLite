package layout

import (
	"image"
	"math"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"officelite/common/colors"
	"officelite/common/gui"
	"officelite/word/model"
)

// Pictures. An inline picture is an ItemObject whose Obj.Picture is set;
// it sits on the baseline and takes Obj.Width × Obj.Height points. Other
// renderers (PDF export) find them the same way: for each placed line pl
// of a page and each item it with it.Obj != nil && it.Obj.Picture != nil,
// the picture's box is PictureBox(pl, it), and it.Obj.Picture.Image()
// decodes it (it.Obj.Picture.Data holds the original file).

var (
	frameColor  = colors.RGB(0x7F7F7F)
	handleColor = colors.RGB(0xFFFFFF)
)

// PictureBox returns the page rectangle (points) of a picture item on a
// placed line.
func PictureBox(pl *Placed, it *Item) Rect {
	base := objectBase(it, pl.Y+pl.Line.Baseline)
	x := pl.X + it.X
	return Rect{x, base - it.Obj.Height, x + it.Obj.Width, base}
}

// objectBase is where the bottom of a sized object item (a picture or
// its placeholder) is drawn on a line whose baseline is base: raised or
// lowered with its run (w:position), as the item's height was measured
// in para.go. Other items, and floating objects, keep base.
func objectBase(it *Item, base float64) float64 {
	if it.Kind == ItemObject && it.Obj != nil && it.Obj.Width > 0 && it.Obj.Height > 0 && it.St != nil {
		return base - it.St.Shift
	}
	return base
}

// isPicture reports whether an item is a picture that can be drawn.
func isPicture(it *Item) bool {
	return it.Kind == ItemObject && it.Obj != nil && it.Obj.Picture != nil && it.Obj.Width > 0 && it.Obj.Height > 0
}

// drawPicture draws a picture item with its bottom-left corner at (x,
// base) points, cropped as its Look says and with its border; it reports
// false if the image can't be decoded (the placeholder is drawn instead).
func (e *Engine) drawPicture(ops *op.Ops, it *Item, x, base, s float64) bool {
	o := it.Obj
	px := func(v float64) int { return int(math.Round(v * s)) }
	r := image.Rect(px(x), px(base-o.Height), px(x+o.Width), px(base))
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return true
	}
	// The image, cropped, is common/gui's (shared with ExcelLite).
	if m := e.metafile(o.Picture); m != nil {
		e.drawMeta(ops, m, Rect{x, base - o.Height, x + o.Width, base}, s)
	} else if !e.pics.Draw(ops, o.Picture, o.Look, x*s, (base-o.Height)*s, (x+o.Width)*s, base*s) {
		return false
	}
	if c, ok := floatColor(o.Line); ok {
		lw := max(o.LineWidth, 0.25)
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(f32Pt(x, base-o.Height, s))
		p.LineTo(f32Pt(x+o.Width, base-o.Height, s))
		p.LineTo(f32Pt(x+o.Width, base, s))
		p.LineTo(f32Pt(x, base, s))
		p.Close()
		paint.FillShape(ops, c, clip.Stroke{Path: p.End(), Width: float32(max(lw*s, 1))}.Op())
	}
	return true
}

// drawPictureFrame outlines a selected picture, inline or floating, with
// Word's sizing handles.
func (e *Engine) drawPictureFrame(ops *op.Ops, pg *Page, sel model.Selection, s float64) {
	a, b := sel.Ordered()
	if a.Para != b.Para || b.Off != a.Off+1 {
		return
	}
	for _, fb := range pg.Floats {
		if fb.Anchor == a && fb.F.Picture != nil {
			drawFrame(ops, fb.R, s)
			return
		}
	}
	for i := range pg.Lines {
		pl := &pg.Lines[i]
		if pl.Para != a.Para || a.Off < pl.Line.Start || a.Off >= pl.Line.End {
			continue
		}
		for k := range pl.Line.Items {
			it := &pl.Line.Items[k]
			if it.Off != a.Off || !isPicture(it) {
				continue
			}
			drawFrame(ops, PictureBox(pl, it), s)
			return
		}
	}
}

// drawFrame draws a selected picture's frame around box with its eight
// sizing handles.
func drawFrame(ops *op.Ops, box Rect, s float64) {
	px := func(v float64) int { return int(math.Round(v * s)) }
	r := image.Rect(px(box.X0), px(box.Y0), px(box.X1), px(box.Y1))
	gui.HLine(ops, r.Min.X, r.Max.X, r.Min.Y, 1, frameColor)
	gui.HLine(ops, r.Min.X, r.Max.X, r.Max.Y-1, 1, frameColor)
	gui.VLine(ops, r.Min.X, r.Min.Y, r.Max.Y, 1, frameColor)
	gui.VLine(ops, r.Max.X-1, r.Min.Y, r.Max.Y, 1, frameColor)
	for _, h := range PictureHandles(box) {
		hr := image.Rect(px(h.X0), px(h.Y0), px(h.X1), px(h.Y1))
		gui.FillRect(ops, hr, frameColor)
		gui.FillRect(ops, hr.Inset(1), handleColor)
	}
}

// PictureHandles returns the eight sizing handles of a picture's box,
// clockwise from the top-left corner (page points).
func PictureHandles(box Rect) [8]Rect {
	const h = 3.5
	mx, my := (box.X0+box.X1)/2, (box.Y0+box.Y1)/2
	pts := [8][2]float64{
		{box.X0, box.Y0}, {mx, box.Y0}, {box.X1, box.Y0}, {box.X1, my},
		{box.X1, box.Y1}, {mx, box.Y1}, {box.X0, box.Y1}, {box.X0, my},
	}
	var out [8]Rect
	for i, p := range pts {
		out[i] = Rect{p[0] - h, p[1] - h, p[0] + h, p[1] + h}
	}
	return out
}

// PictureAt returns the picture under page point (x, y) on page pg: its
// caret position (the picture is the character after it) and its box.
func (e *Engine) PictureAt(page int, x, y float64) (model.Pos, Rect, bool) {
	if page < 0 || page >= len(e.Pages) {
		return model.Pos{}, Rect{}, false
	}
	pg := e.Pages[page]
	for i := range pg.Lines {
		pl := &pg.Lines[i]
		for k := range pl.Line.Items {
			it := &pl.Line.Items[k]
			if !isPicture(it) || it.St == nil || it.St.Hidden {
				continue
			}
			if r := PictureBox(pl, it); x >= r.X0 && x < r.X1 && y >= r.Y0 && y < r.Y1 {
				return model.Pos{Para: pl.Para, Off: it.Off}, r, true
			}
		}
	}
	return model.Pos{}, Rect{}, false
}

// PictureRect returns the page and box of the picture just after p.
func (e *Engine) PictureRect(p model.Pos) (int, Rect, bool) {
	pl, ok := e.lineFor(p)
	if !ok {
		return 0, Rect{}, false
	}
	for k := range pl.Line.Items {
		if it := &pl.Line.Items[k]; it.Off == p.Off && isPicture(it) {
			return e.pageOf(pl), PictureBox(pl, it), true
		}
	}
	return 0, Rect{}, false
}
