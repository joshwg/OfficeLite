// Painting primitives: filled rectangles, solid and dashed lines, and text
// material.

package gui

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// FillRect paints r with c.
func FillRect(ops *op.Ops, r image.Rectangle, c color.NRGBA) {
	if r.Empty() {
		return
	}
	paint.FillShape(ops, c, clip.Rect(r).Op())
}

// HLine paints a horizontal line of the given thickness whose top edge is y.
func HLine(ops *op.Ops, x0, x1, y, thickness int, c color.NRGBA) {
	FillRect(ops, image.Rect(x0, y, x1, y+thickness), c)
}

// WavyLine paints a zigzag from x0 to x1 whose middle is at y: the
// underline of a misspelled word. amp is how far it rises and falls from
// y, and width its thickness, all in pixels.
func WavyLine(ops *op.Ops, x0, x1, y, amp, width int, c color.NRGBA) {
	if x1 <= x0 || amp <= 0 {
		return
	}
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(float32(x0), float32(y+amp)))
	up := true
	for x := x0; x < x1; {
		x = min(x+2*amp, x1)
		ty := y + amp
		if up {
			ty = y - amp
		}
		p.LineTo(f32.Pt(float32(x), float32(ty)))
		up = !up
	}
	paint.FillShape(ops, c, clip.Stroke{Path: p.End(), Width: float32(max(width, 1))}.Op())
}

// DoubleLine paints two horizontal lines of the given thickness, the
// upper one's top edge at y, with a gap of the same thickness between
// them: the underline of a grammar mistake.
func DoubleLine(ops *op.Ops, x0, x1, y, thickness int, c color.NRGBA) {
	thickness = max(thickness, 1)
	HLine(ops, x0, x1, y, thickness, c)
	HLine(ops, x0, x1, y+2*thickness, thickness, c)
}

// VLine paints a vertical line of the given thickness whose left edge is x.
func VLine(ops *op.Ops, x, y0, y1, thickness int, c color.NRGBA) {
	FillRect(ops, image.Rect(x, y0, x+thickness, y1), c)
}

// DashedLine paints an axis-aligned line from (x0,y0) to (x1,y1) as a run
// of dashes: on pixels drawn, off pixels skipped, repeating.
func DashedLine(ops *op.Ops, x0, y0, x1, y1, thickness, on, off int, c color.NRGBA) {
	if on <= 0 || on+off <= 0 { // no dashes, or a step that never advances
		return
	}
	horizontal := y0 == y1
	start, end := y0, y1
	if horizontal {
		start, end = x0, x1
	}
	for p := start; p < end; p += on + off {
		q := min(p+on, end)
		if horizontal {
			FillRect(ops, image.Rect(p, y0, q, y0+thickness), c)
		} else {
			FillRect(ops, image.Rect(x0, p, x0+thickness, q), c)
		}
	}
}

// Material returns a recorded color op in c, the text material for
// widget.Label.
func Material(ops *op.Ops, c color.NRGBA) op.CallOp {
	m := op.Record(ops)
	paint.ColorOp{Color: c}.Add(ops)
	return m.Stop()
}
