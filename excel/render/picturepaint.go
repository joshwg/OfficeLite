// Pictures on the grid: drawing them, their placeholders and borders, and
// finding the one under a point.

package render

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"officelite/common/colors"
	"officelite/common/gui"
	"officelite/excel/model"
)

// Drawing pictures on the grid: each picture over the cells at its
// anchor, under the charts, in every pane that shows part of it (clipped
// to the pane), so it scrolls, zooms and freezes with the cells, as charts
// do (chartpaint.go). The image itself is drawn by common/gui, as
// WordLite draws its pictures; one that can't be decoded (EMF, WMF...)
// shows as a placeholder and is still saved.

var (
	picPlaceholderFill = colors.RGB(0xF2F2F2)
	picPlaceholderLine = colors.RGB(0xA6A6A6)
)

// PictureBox is a picture's rectangle on a sheet laid out by g, in
// unzoomed pixels.
func PictureBox(p *model.Picture, g *Geometry) (x0, y0, x1, y1 float64) {
	return AnchorBox(p.Anchor, g)
}

// pictureScreenRect is a picture's rectangle in pane p (screen pixels).
func (v *View) pictureScreenRect(p *pane, pic *model.Picture) image.Rectangle {
	return v.anchorScreenRect(p, pic.Anchor)
}

// drawPictures draws the sheet's pictures in pane p, and the selected
// one's frame and handles.
func (v *View) drawPictures(gtx layout.Context, p *pane) {
	if len(v.Sheet.Pictures) == 0 {
		return
	}
	st := clip.Rect(p.clip).Push(gtx.Ops)
	defer st.Pop()
	for _, pic := range v.Sheet.Pictures {
		rc := v.pictureScreenRect(p, pic)
		if !rc.Overlaps(p.clip) || rc.Dx() < 1 || rc.Dy() < 1 {
			continue
		}
		v.paintPicture(gtx, pic, rc)
	}
	for _, pic := range v.Sheet.Pictures {
		if pic == v.SelPicture {
			v.drawChartFrame(gtx, v.pictureScreenRect(p, pic))
		}
	}
}

// paintPicture paints a picture into rc: its image, cropped, or a
// placeholder, then its border.
func (v *View) paintPicture(gtx layout.Context, pic *model.Picture, rc image.Rectangle) {
	ops := gtx.Ops
	ok := pic.Image != nil && v.pics.Draw(ops, pic.Image, pic.Look,
		float64(rc.Min.X), float64(rc.Min.Y), float64(rc.Max.X), float64(rc.Max.Y))
	if !ok {
		gui.FillRect(ops, rc, picPlaceholderFill)
		strokeBox(ops, rc, picPlaceholderLine, 1)
	}
	if c, err := strconv.ParseUint(pic.Line, 16, 32); err == nil && len(pic.Line) == 6 {
		// Points to pixels at 96 dpi, zoomed.
		w := max(float32(max(pic.LineWidth, 0.25)*96/72*v.scale), 1)
		strokeBox(ops, rc, colors.RGB(uint32(c)), w)
	}
}

// strokeBox outlines rc with a line w pixels wide, centered on its edge.
func strokeBox(ops *op.Ops, rc image.Rectangle, c color.NRGBA, w float32) {
	var p clip.Path
	p.Begin(ops)
	x0, y0, x1, y1 := float32(rc.Min.X), float32(rc.Min.Y), float32(rc.Max.X), float32(rc.Max.Y)
	p.MoveTo(f32.Pt(x0, y0))
	p.LineTo(f32.Pt(x1, y0))
	p.LineTo(f32.Pt(x1, y1))
	p.LineTo(f32.Pt(x0, y1))
	p.Close()
	paint.FillShape(ops, c, clip.Stroke{Path: p.End(), Width: w}.Op())
}

// PictureAt returns the picture under a point (grid coordinates, from the
// last Draw), the topmost if several overlap, and its index; nil when
// there is none. Charts are over pictures: callers ask ChartAt first.
func (v *View) PictureAt(x, y float32) (*model.Picture, int) {
	if v.scale == 0 || v.Sheet.ChartSheet != nil {
		return nil, -1
	}
	pt := image.Pt(int(x), int(y))
	for i := len(v.Sheet.Pictures) - 1; i >= 0; i-- {
		pic := v.Sheet.Pictures[i]
		for _, p := range v.panes() {
			if pt.In(p.clip) && pt.In(v.pictureScreenRect(&p, pic)) {
				return pic, i
			}
		}
	}
	return nil, -1
}

// PictureRect returns a picture's on-screen rectangle (grid coordinates,
// from the last Draw), as far as it is visible.
func (v *View) PictureRect(pic *model.Picture) (rc image.Rectangle, ok bool) {
	if v.scale == 0 {
		return rc, false
	}
	for _, p := range v.panes() {
		part := v.pictureScreenRect(&p, pic).Intersect(p.clip)
		if part.Empty() {
			continue
		}
		if !ok {
			rc, ok = part, true
		} else {
			rc = rc.Union(part)
		}
	}
	return rc, ok
}
