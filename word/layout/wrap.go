// Text wrapping around floating objects. Text flows beside an object
// with square or tight wrapping (tight is taken as its box): each line of
// a body paragraph that runs alongside one is narrowed to the side of it
// with more room, as Word's "largest side" does, and a line with less
// than word.LayoutMinWrapWidth on both sides goes below it. Text never
// runs beside an object wrapped top-and-bottom. Objects anchored in a
// paragraph are placed before its lines are broken (and placed), so the
// paragraph's own text wraps around them or goes below them.

package layout

import (
	"math"
	"slices"

	"officelite/word"
	"officelite/word/model"
)

// wrapCtx is the paragraph being laid out beside floating objects: where
// its lines go on the page and the areas they keep out of.
type wrapCtx struct {
	top  float64 // the page y of the paragraph's first line
	colX float64 // the page x the lines' edges are measured from
	keep []keepOut
}

// keepOut is an area text keeps out of: an object with its distance
// from the text; beside is set when lines may run beside it (square and
// tight wrapping), else they go below it.
type keepOut struct {
	r      Rect
	beside bool
}

// sideWraps reports whether text flows beside an object.
func sideWraps(f *model.Floating) bool {
	return f.Wrap == model.WrapSquare || f.Wrap == model.WrapTight
}

// keepOuts are the areas of the page being filled that text keeps out of
// or runs beside: its floating objects that wrap text, and its paragraph
// frames (frame.go).
func (e *Engine) keepOuts() []keepOut {
	var out []keepOut
	for _, b := range e.page.Floats {
		if wraps(b.F) {
			out = append(out, keepOutOf(b))
		}
	}
	return append(out, e.page.frames...)
}

// keepOutOf is the area text keeps out of around a placed object.
func keepOutOf(b *FloatBox) keepOut {
	d := b.F.Distance
	return keepOut{Rect{b.R.X0 - d[0], b.R.Y0 - d[1], b.R.X1 + d[2], b.R.Y1 + d[3]}, sideWraps(b.F)}
}

// edges returns the left and right edges (from colX) of a line h high
// starting top below the paragraph's top, within the paragraph's left and
// right, and where it starts: further down when it has to go below an
// object.
func (w *wrapCtx) edges(top, h, left, right float64) (l, r, at float64) {
	for range word.LayoutMaxWrapTries {
		l, r = left, right
		y0, y1 := w.top+top, w.top+top+h
		below := math.Inf(-1)
		for _, k := range w.keep {
			if k.r.Y1 <= y0 || k.r.Y0 >= y1 {
				continue
			}
			kx0, kx1 := k.r.X0-w.colX, k.r.X1-w.colX
			if kx1 <= l || kx0 >= r {
				continue
			}
			ls, rs := kx0-l, r-kx1
			switch {
			case !k.beside:
				below = max(below, k.r.Y1)
			case ls >= rs && ls >= word.LayoutMinWrapWidth:
				r = kx0
			case rs > ls && rs >= word.LayoutMinWrapWidth:
				l = kx1
			default:
				below = max(below, k.r.Y1)
			}
		}
		if math.IsInf(below, -1) {
			return l, r, top
		}
		top = below - w.top
	}
	return left, right, top
}

// wrapLayout returns paragraph pl laid out for where it is about to be
// placed: beside the floating objects on the page that its lines run
// alongside, the objects anchored in it placed first. It returns pl
// itself when no object is in its way, and the objects it placed ahead,
// for dropOrphanFloats.
func (e *Engine) wrapLayout(pl *Para, sp paraSpacing) (*Para, []*FloatBox) {
	pg := e.page
	if pg == nil || pl.Props.PageBreakBefore.Bool(false) && !e.empty {
		return pl, nil
	}
	before := sp.before
	if e.empty && pg.Index > 0 && !e.hardBreak {
		before = 0 // as placePara
	}
	if b := sp.top; b != nil {
		before += b.Width + b.Space
	}
	y0 := e.y + before
	ahead := e.placeAnchoredFloats(pl, y0)
	var keep []keepOut
	x0, x1 := e.textLeft(), e.textLeft()+e.textWidth()
	for _, k := range e.keepOuts() {
		if k.r.Y1 > y0 && k.r.Y0 < e.textBottom() && k.r.X1 > x0 && k.r.X0 < x1 {
			keep = append(keep, k)
		}
	}
	if !slices.ContainsFunc(keep, func(k keepOut) bool { return k.beside }) {
		return pl, ahead // nothing to run beside: clearFloats keeps lines below the rest
	}
	e.wrap = &wrapCtx{top: y0, colX: x0, keep: keep}
	defer func() { e.wrap = nil }()
	return e.layoutPara(pl.P, e.textWidth(), e.labels[pl.P], nil), ahead
}

// placeAnchoredFloats places the objects text wraps around (square,
// tight or top-and-bottom) anchored in paragraph pl on the page being filled, the paragraph's
// first line taken to be at y0, and returns them. Each line's place is
// estimated from the heights of the lines above it.
func (e *Engine) placeAnchoredFloats(pl *Para, y0 float64) []*FloatBox {
	var out []*FloatBox
	top := 0.0
	for _, l := range pl.Lines {
		for k := range l.Items {
			it := &l.Items[k]
			if it.Kind != ItemObject || it.Obj == nil || it.Obj.Float == nil || !wraps(it.Obj.Float) {
				continue
			}
			n := len(e.page.Floats)
			at := Placed{Line: l, Para: e.index[pl.P], Box: pl, X: e.textLeft(), Y: y0 + top, W: e.textWidth(),
				colX: e.textLeft(), paraTop: y0}
			e.addFloat(it.Obj.Float, &at, it)
			if len(e.page.Floats) > n {
				out = append(out, e.page.Floats[n])
			}
		}
		top += l.Height
	}
	return out
}

// dropOrphanFloats takes objects placed ahead of their paragraph off the
// page they went on when their anchor ended up on another page (the
// paragraph moved on); placing the anchor put them on its page.
func (e *Engine) dropOrphanFloats(ahead []*FloatBox) {
	for _, b := range ahead {
		pi, ok := e.pageOfPos(b.Anchor)
		if !ok {
			continue
		}
		for _, pg := range e.Pages {
			if pg.Index == pi {
				continue
			}
			pg.Floats = slices.DeleteFunc(pg.Floats, func(x *FloatBox) bool { return x == b })
		}
	}
}

// pageOfPos is the page holding position p, placed so far.
func (e *Engine) pageOfPos(p model.Pos) (int, bool) {
	for _, ref := range e.paraLines[p.Para] {
		pl := e.line(ref)
		if p.Off >= pl.Line.Start && (p.Off < pl.Line.End || p.Off == pl.Line.End && pl.Line.Last) {
			return ref.Page, true
		}
	}
	return 0, false
}

// clearFloats returns where a line h high at y, running from x0 to x1 on
// the page, goes so it doesn't run into a floating object on the page
// that text keeps clear of: below the object. Lines laid out beside an
// object (wrapLayout) stay where they are.
func (e *Engine) clearFloats(y, h, x0, x1 float64) float64 {
	if e.page == nil {
		return y
	}
	cx0, cx1 := e.textLeft(), e.textLeft()+e.textWidth()
	keep := e.keepOuts()
	for moved := true; moved; {
		moved = false
		for _, k := range keep {
			lo, hi := cx0, cx1 // top-and-bottom: the whole column
			if k.beside {
				lo, hi = x0, x1
			}
			if k.r.X1 <= lo || k.r.X0 >= hi {
				continue
			}
			if y+h > k.r.Y0 && y < k.r.Y1 {
				y, moved = k.r.Y1, true
			}
		}
	}
	return y
}
