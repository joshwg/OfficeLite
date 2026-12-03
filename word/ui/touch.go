// The page view on touch screens and in narrow windows: touch gestures
// (gui.Touch) turned into the view's mouse actions, scrolling and zooming,
// zooming the page to fit the view's width, and the horizontal scrollbar
// for a page still wider than the view.
//
//	tap               click: place the caret (a double tap selects a word)
//	long press        select the word (on a picture: grab it; elsewhere
//	                  place the caret), then drag to extend the selection
//	                  (move or resize the picture)
//	long press, lift  the context menu
//	drag              scroll, and keep going after a quick flick
//	pinch             zoom about the fingers

package ui

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"officelite/common/gui"
)

// fitMode is how the page view's zoom follows the view's width.
type fitMode uint8

const (
	// fitShrink (the default) zooms out just enough for the page to fit
	// a view narrower than it, and is 100% otherwise.
	fitShrink fitMode = iota
	// fitWidth zooms the page to the view's width, in or out (View ▸ Page
	// Width).
	fitWidth
	// fitNone keeps the zoom the user chose.
	fitNone
)

// fitGap is the room (pixels) left beside a page that fits the view: the
// view centers a page only when it has this much to spare (pageX).
const fitGap = 16

// applyFit sets the zoom for the view's width, as fit says. It runs
// before each frame's layout of the view.
func (d *window) applyFit(gtx layout.Context) {
	v := &d.v
	if v.fit == fitNone || d.eng.Width <= 0 || v.size.X <= fitGap {
		return
	}
	perPt := float64(gtx.Metric.PxPerDp) * 96 / 72
	z := float64(v.size.X-fitGap-1) / (d.eng.Width * perPt)
	if v.fit == fitShrink {
		z = min(z, 1)
	}
	z = min(max(z, 0.1), 5)
	if math.Abs(z-v.zoom) > 1e-6 {
		v.zoom = z
		v.ensureCaret = true
	}
}

// touchGestures carries out the page view's touch gestures.
func (d *window) touchGestures(gtx layout.Context, evs []gui.TouchEvent) {
	v := &d.v
	for _, t := range evs {
		switch t.Kind {
		case gui.TouchTap:
			d.fold.Close() // the document is back in front
			v.forceClicks = t.Count
			d.pointerEvent(gtx, mouseEvent(pointer.Press, t.Pos, pointer.ButtonPrimary))
			d.pointerEvent(gtx, mouseEvent(pointer.Release, t.Pos, 0))
		case gui.TouchHold:
			d.fold.Close()
			v.forceClicks = 2 // select the word, then extend by words
			if d.objectAt(t.Pos) || !d.onText(t.Pos) {
				// Grab the picture; or in a margin, the header or footer
				// area or empty space, just place the caret (the menu's
				// Paste goes there, not over a word).
				v.forceClicks = 1
			}
			d.pointerEvent(gtx, mouseEvent(pointer.Press, t.Pos, pointer.ButtonPrimary))
		case gui.TouchHoldDrag:
			d.pointerEvent(gtx, mouseEvent(pointer.Drag, t.Pos, pointer.ButtonPrimary))
		case gui.TouchHoldEnd:
			d.pointerEvent(gtx, mouseEvent(pointer.Release, t.Pos, 0))
			if !t.Moved {
				d.pointerEvent(gtx, mouseEvent(pointer.Press, t.Pos, pointer.ButtonSecondary))
				d.pointerEvent(gtx, mouseEvent(pointer.Release, t.Pos, 0))
			}
		case gui.TouchHoldCancel:
			d.pointerEvent(gtx, mouseEvent(pointer.Cancel, t.Pos, 0))
		case gui.TouchPan:
			d.wheel(gtx, pointer.Event{Kind: pointer.Scroll, Scroll: t.Delta})
		case gui.TouchPinch:
			d.pinchZoom(t.Pos, float64(t.Scale))
		}
	}
}

// mouseEvent is a mouse event of kind at p with buttons held, standing in
// for a touch gesture.
func mouseEvent(kind pointer.Kind, p f32.Point, buttons pointer.Buttons) pointer.Event {
	return pointer.Event{Kind: kind, Source: pointer.Mouse, Position: p, Buttons: buttons}
}

// objectAt reports whether p is on a picture, a floating box or the
// selected picture's handles: a long press there grabs it.
func (d *window) objectAt(p f32.Point) bool {
	if _, ok := d.pictureHandleAt(p); ok {
		return true
	}
	if _, ok := d.floatAt(p); ok {
		return true
	}
	page, x, y, ok := d.pointerPage(p)
	if !ok {
		return false
	}
	_, _, pic := d.ceng().PictureAt(page, x, y)
	return pic
}

// onText reports whether p is on a line's text in the story being edited:
// a long press there selects a word. Elsewhere — a margin, the header or
// footer area while editing the body, past a line's end or below the
// text — a long press only places the caret.
func (d *window) onText(p f32.Point) bool {
	page, x, y, ok := d.pointerPage(p)
	if !ok {
		return false
	}
	if _, inHF := d.eng.InHFArea(page, y); inHF != d.hf.on {
		return false
	}
	eng := d.ceng()
	a, b, eol := eng.LineBounds(d.viewPos(p), false)
	start, ok1 := eng.CaretAtEOL(a, false)
	end, ok2 := eng.CaretAtEOL(b, eol)
	if !ok1 || !ok2 || start.Page != page {
		return false
	}
	slack := start.H / 4 // line spacing above and below the glyphs
	return x >= start.X-slack && x <= end.X+slack && y >= start.Y-slack && y <= start.Y+start.H+slack
}

// pinchZoom zooms by scale, keeping the document point under at (view
// pixels) where it is.
func (d *window) pinchZoom(at f32.Point, scale float64) {
	v := &d.v
	if v.scale <= 0 || scale <= 0 {
		return
	}
	z := min(max(v.zoom*scale, 0.1), 5)
	if z == v.zoom {
		return
	}
	docX := (float64(at.X) - float64(d.pageX())) / v.scale
	docY := v.scrollY + float64(at.Y)/v.scale
	v.scale *= z / v.zoom
	v.zoom = z
	v.fit = fitNone
	v.scrollY = docY - float64(at.Y)/v.scale
	// The page's left edge goes where docX stays under the fingers; it is
	// at 8-scrollX while the page is wider than the view (pageX).
	v.scrollX = max(8-int(math.Round(float64(at.X)-docX*v.scale)), 0)
}

// caretShown reports whether the caret was in view with the view h pixels
// tall, at the last frame's scale and scroll.
func (d *window) caretShown(h int) bool {
	v := &d.v
	c, ok := d.caret()
	if !ok || v.scale <= 0 {
		return false
	}
	top := d.ceng().Pages[c.Page].Top + c.Y
	return top+c.H > v.scrollY && top < v.scrollY+float64(h)/v.scale
}

// pageOverflow is how many pixels the page (with its gap) is wider than
// the view; 0 when it fits.
func (d *window) pageOverflow() int {
	v := &d.v
	pw := int(math.Round(d.eng.Width * v.scale))
	return max(pw+fitGap-v.size.X, 0)
}

// hScrollbar draws the scrollbar under the view while the page is wider
// than it, and applies its scrolling.
func (d *window) hScrollbar(gtx layout.Context) layout.Dimensions {
	v := &d.v
	over := d.pageOverflow()
	if over == 0 || v.scale <= 0 {
		return layout.Dimensions{}
	}
	h := gtx.Dp(14)
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h))
	pos := v.hbar.Layout(gtx, float64(v.scrollX), float64(v.size.X), float64(v.size.X+over))
	v.scrollX = int(math.Round(pos))
	return layout.Dimensions{Size: gtx.Constraints.Max}
}
