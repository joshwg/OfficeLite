// Paragraph frames (model.Frame, Word's w:framePr): a run of paragraphs
// with the same frame is laid out at the frame's width and placed where
// the frame says, as ordinary lines of the page (so the caret and editing
// work in it as anywhere), and the text around keeps out of its area: it
// goes below a frame that is "not beside" and runs beside one that wraps
// "around". A frame placed in the text is anchored to the paragraph
// before it, as Word does: it goes where that paragraph would have
// started and the paragraph comes after it (in an IEEE paper the title
// and author frames go to the top of the page above the empty paragraph
// holding the first footnote's mark). A drop cap is the other way round:
// it sits at the start of the paragraph after it, whose first lines run
// beside it.
//
// Not done: frame borders and shading, frames in table cells (laid out
// in the flow), and Word's horizontal "inside"/"outside" (taken as left
// and right).

package layout

import (
	"math"

	"officelite/word/model"
)

// frameOf returns block b's frame, or nil when b isn't a framed paragraph.
func (e *Engine) frameOf(b model.Block) *model.Frame {
	p, ok := b.(*model.Paragraph)
	if !ok {
		return nil
	}
	return e.Doc.ResolvePara(p).Frame
}

// anchoredFrames reports whether the paragraphs after body[i] start with
// frames placed in the text, which are then anchored to body[i].
func (e *Engine) anchoredFrames(body []model.Block, i int) bool {
	p, ok := body[i].(*model.Paragraph)
	if !ok || p.Sect != nil || i+1 >= len(body) {
		return false
	}
	f := e.frameOf(body[i+1])
	return f != nil && !f.IsDropCap() && (f.VAnchor == "" || f.VAnchor == "text")
}

// placeFrames places the frames that start at body[i] (each run of
// paragraphs with the same frame is one; consecutive frames stack), with
// the frames placed in the text taken from flow position top, and marks
// their paragraphs placed. It stops at a drop cap, a paragraph that isn't
// framed, or a section's end.
func (e *Engine) placeFrames(body []model.Block, i int, top float64) {
	for i < len(body) {
		f := e.frameOf(body[i])
		if f == nil || f.IsDropCap() || e.framed[body[i].(*model.Paragraph)] {
			return
		}
		var group []*model.Paragraph
		for ; i < len(body); i++ {
			p, ok := body[i].(*model.Paragraph)
			if g := e.frameOf(body[i]); !ok || g == nil || *g != *f {
				break
			}
			group = append(group, p)
			e.framed[p] = true
			if p.Sect != nil {
				i++
				break
			}
		}
		top = e.placeFrame(group, *f, top)
		if last := group[len(group)-1]; last.Sect != nil {
			return
		}
	}
}

// frameWidth is the width of a frame holding paragraphs ps: its own, or
// its widest line's when it has none (at most the column's).
func (e *Engine) frameWidth(ps []*model.Paragraph, f model.Frame) float64 {
	if f.W > 0 {
		return f.W
	}
	colW := e.textWidth()
	w := 1.0
	for _, p := range ps {
		pl := e.para(p, colW, nil)
		for _, l := range pl.Lines {
			w = max(w, l.Width-l.X0+pl.Left+pl.Right)
		}
	}
	// A hair over the text, so laying it out again at this width breaks
	// its lines in the same places.
	return min(w+0.5, colW)
}

// placeFrame places one frame holding paragraphs ps on the page being
// filled; top is where a frame placed in the text starts (the space
// above it is added to it). It returns the bottom of the area the text
// keeps out of, where a frame stacked below this one starts.
func (e *Engine) placeFrame(ps []*model.Paragraph, f model.Frame, top float64) float64 {
	w := e.frameWidth(ps, f)
	pls := make([]*Para, len(ps))
	h := 0.0
	for k, p := range ps {
		pls[k] = e.para(p, w, nil)
		h += pls[k].Before + pls[k].Height + pls[k].After
	}
	switch {
	case f.HRule == "exact" && f.H > 0:
		h = f.H
	case f.H > 0:
		h = max(h, f.H)
	}

	inText := f.VAnchor == "" || f.VAnchor == "text"
	if inText && !e.empty && top+f.VSpace+f.Y+h > e.textBottom() {
		e.nextColumn()
		top = e.y
	}

	x0, rw := e.textLeft(), e.textWidth()
	switch f.HAnchor {
	case "page":
		x0, rw = 0, e.page.Width
	case "margin":
		x0, rw = math.Abs(e.setup.MarginLeft), e.areaWidth()
	}
	x := x0 + f.X
	switch f.XAlign {
	case "left", "inside":
		x = x0
	case "center":
		x = x0 + (rw-w)/2
	case "right", "outside":
		x = x0 + rw - w
	}

	y0, rh := top+f.VSpace, 0.0
	switch f.VAnchor {
	case "page":
		y0, rh = 0, e.page.Height
	case "margin":
		y0, rh = e.textTop(), e.textBottom()-e.textTop()
	}
	y := y0 + f.Y
	if !inText {
		switch f.YAlign {
		case "top", "inside":
			y = y0
		case "center":
			y = y0 + (rh-h)/2
		case "bottom", "outside":
			y = y0 + rh - h
		}
	}

	yy := y
	for k, pl := range pls {
		yy += pl.Before
		for _, l := range pl.Lines {
			e.place(Placed{Line: l, Para: e.index[ps[k]], Box: pl, X: x, Y: yy, W: w})
			yy += l.Height
		}
		yy += pl.After
	}
	beside := f.Wrap != "notBeside" && f.Wrap != "none"
	e.page.frames = append(e.page.frames, keepOut{Rect{x - f.HSpace, y - f.VSpace, x + w + f.HSpace, y + h + f.VSpace}, beside})
	return y + h + f.VSpace
}

// placeDropCap places drop cap paragraph cap at the start of next, the
// paragraph after it: its top at next's first line's top and its baseline
// on the baseline of next's line f.Lines (Word's default 3), beside those
// lines (in the text) or in the margin to their left. Next is placed as
// usual afterwards and its first lines run beside the cap.
func (e *Engine) placeDropCap(cap *model.Paragraph, f model.Frame, next *model.Paragraph) {
	nl := e.para(next, e.textWidth(), nil)
	empty, top := e.empty, e.y
	if !e.empty {
		top += nl.Before
	}
	n := f.Lines
	if n <= 0 {
		n = 3
	}
	n = min(n, len(nl.Lines))
	base, h := 0.0, 0.0
	for k := range n {
		if k == n-1 {
			base = h + nl.Lines[k].Baseline
		}
		h += nl.Lines[k].Height
	}
	if !e.empty && top+h > e.textBottom() {
		e.nextColumn()
		top = e.y
	}
	w := e.frameWidth([]*model.Paragraph{cap}, model.Frame{})
	pl := e.para(cap, w, nil)
	x := e.textLeft()
	if f.DropCap == "margin" {
		x -= w + f.HSpace
	}
	if len(pl.Lines) > 0 {
		y := top + base - pl.Lines[0].Baseline
		for _, l := range pl.Lines {
			e.place(Placed{Line: l, Para: e.index[cap], Box: pl, X: x, Y: y, W: w})
			y += l.Height
		}
	}
	e.empty = empty // next is still the first paragraph on the page, if it was
	if f.DropCap == "drop" {
		e.page.frames = append(e.page.frames, keepOut{Rect{x, top, x + w + f.HSpace, top + h}, true})
	}
}
