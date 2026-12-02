// Stories other than the body: where footnotes, endnotes and text boxes
// are placed on the pages, so the editor can find the one under the
// pointer and edit it, and StoryView, which lays an edited story out
// where it shows on its pages (as EditView does for headers) for the
// caret and hit testing.

package layout

import (
	"math"

	"officelite/word/model"
)

// StoryPiece is the part of a story (a note's or text box's text, laid
// out from y 0) placed on one page: the lines whose y is in [Lo, Hi)
// moved by (DX, DY). R is the piece's extent on the page.
type StoryPiece struct {
	Page   int
	Lo, Hi float64
	DX, DY float64
	R      Rect
}

// StoryPlace is where a story is placed: the width its text is laid out
// in and its pieces, in order.
type StoryPlace struct {
	W      float64
	Pieces []StoryPiece
}

// whole is a piece holding all of a story's lines.
func whole(page int, dx, dy float64, r Rect) StoryPiece {
	return StoryPiece{Page: page, Lo: math.Inf(-1), Hi: math.Inf(1), DX: dx, DY: dy, R: r}
}

// placeNote records a piece of note n (laid out width wide).
func (e *Engine) placeNote(n *model.Note, w float64, p StoryPiece) {
	if e.notePlaces == nil {
		e.notePlaces = map[*model.Note]*StoryPlace{}
	}
	sp := e.notePlaces[n]
	if sp == nil {
		sp = &StoryPlace{W: w}
		e.notePlaces[n] = sp
	}
	sp.Pieces = append(sp.Pieces, p)
}

// NotePlace returns where note n is placed, ok false when it isn't on
// any page.
func (e *Engine) NotePlace(n *model.Note) (StoryPlace, bool) {
	sp := e.notePlaces[n]
	if sp == nil || len(sp.Pieces) == 0 {
		return StoryPlace{}, false
	}
	return *sp, true
}

// NoteAt returns the footnote or endnote whose text is at page point
// (x, y) on page pg.
func (e *Engine) NoteAt(page int, x, y float64) (*model.Note, bool) {
	for n, sp := range e.notePlaces {
		for _, p := range sp.Pieces {
			if p.Page == page && x >= p.R.X0 && x <= p.R.X1 && y >= p.R.Y0 && y < p.R.Y1 {
				return n, true
			}
		}
	}
	return nil, false
}

// TextBoxAt returns the text box at page point (x, y) on page pg: of
// those in front of the text the last drawn, else of those behind it.
func (e *Engine) TextBoxAt(page int, x, y float64) (*FloatBox, bool) {
	if page < 0 || page >= len(e.Pages) {
		return nil, false
	}
	fl := e.Pages[page].Floats
	for _, behind := range []bool{false, true} {
		for i := len(fl) - 1; i >= 0; i-- {
			b := fl[i]
			if !b.F.IsTextBox() || (b.F.Wrap == model.WrapBehind) != behind {
				continue
			}
			if x >= b.R.X0 && x <= b.R.X1 && y >= b.R.Y0 && y <= b.R.Y1 {
				return b, true
			}
		}
	}
	return nil, false
}

// TextBoxPlace returns where text box f is placed: its text area on the
// first page that shows it.
func (e *Engine) TextBoxPlace(f *model.Floating) (StoryPlace, bool) {
	for i, pg := range e.Pages {
		for _, b := range pg.Floats {
			if b.F == f {
				in := f.Inset
				return StoryPlace{W: textBoxWidth(f), Pieces: []StoryPiece{whole(i, b.R.X0+in[0], b.R.Y0+in[1], b.R)}}, true
			}
		}
	}
	return StoryPlace{}, false
}

// textBoxWidth is the width a text box's text is laid out in: the box
// less its left and right insets.
func textBoxWidth(f *model.Floating) float64 {
	return max(f.W-f.Inset[0]-f.Inset[2], 6)
}

// StoryView lays out doc (a note's or text box's text, edited by an
// editor over model.Document.SubDocument) in sp.W and returns an engine
// whose pages have e's positions, its lines placed where sp says: its
// CaretAt, HitTest, Vertical, LineBounds and SelectionRects then work in
// page-view coordinates like e's. Fields show as on page fieldPage. Call
// it again after every edit.
func (e *Engine) StoryView(doc *model.Document, sp StoryPlace, fieldPage int) *Engine {
	setup := model.PageSetup{Width: sp.W, Height: 1e6}
	return e.storyView(doc, setup, fieldPage, func(float64) []StoryPiece { return sp.Pieces })
}

// storyView lays doc out on a page set up as setup and moves its lines
// to the pieces place returns for the laid-out height (see StoryView).
func (e *Engine) storyView(doc *model.Document, setup model.PageSetup, fieldPage int, place func(h float64) []StoryPiece) *Engine {
	doc.Page = setup
	ed := New(doc, e.m.shaper)
	ed.showCodes = e.showCodes
	ed.FieldValue = func(instr string) (string, bool) { return e.PageFieldValue(fieldPage, instr) }
	ed.Layout()
	// The story's lines, fills and rules in one column from y 0.
	type ref struct {
		src  LineRef
		line Placed
	}
	var lines []ref
	var fills []Fill
	var rules []Rect
	h, y0 := 0.0, 0.0
	for pi, pg := range ed.Pages {
		for li, pl := range pg.Lines {
			pl.Y += y0
			lines = append(lines, ref{LineRef{pi, li}, pl})
			h = max(h, pl.Y+pl.Line.Height)
		}
		for _, f := range pg.Fills {
			f.R.Y0, f.R.Y1 = f.R.Y0+y0, f.R.Y1+y0
			fills = append(fills, f)
		}
		for _, r := range pg.Rules {
			r.Y0, r.Y1 = r.Y0+y0, r.Y1+y0
			rules = append(rules, r)
			h = max(h, r.Y1)
		}
		if len(pg.Lines) > 0 {
			l := pg.Lines[len(pg.Lines)-1] // pg.Lines keeps the page-local Y
			y0 += l.Y + l.Line.Height
		}
	}
	pieces := place(h)
	n := max(len(e.Pages), 1)
	pieceOf := func(y float64) StoryPiece {
		for _, p := range pieces {
			if y >= p.Lo-0.01 && y < p.Hi-0.01 {
				return p
			}
		}
		if len(pieces) > 0 {
			return pieces[len(pieces)-1] // past the last piece: it grew
		}
		return whole(0, 0, 0, Rect{})
	}
	pages := make([]*Page, n)
	for k := range pages {
		pages[k] = &Page{Index: k}
		if k < len(e.Pages) {
			pg := e.Pages[k]
			*pages[k] = Page{Index: k, Width: pg.Width, Height: pg.Height, Top: pg.Top, X: pg.X, BodyTop: pg.BodyTop, BodyBottom: pg.BodyBottom,
				Section: pg.Section, First: pg.First, Number: pg.Number}
		}
	}
	remap := map[LineRef]LineRef{}
	for _, l := range lines {
		p := pieceOf(l.line.Y)
		pg := pages[min(max(p.Page, 0), n-1)]
		pl := l.line
		pl.X += p.DX
		pl.Y += p.DY
		remap[l.src] = LineRef{pg.Index, len(pg.Lines)}
		pg.Lines = append(pg.Lines, pl)
	}
	for _, f := range fills {
		p := pieceOf(f.R.Y0)
		pg := pages[min(max(p.Page, 0), n-1)]
		pg.Fills = append(pg.Fills, Fill{Rect{f.R.X0 + p.DX, f.R.Y0 + p.DY, f.R.X1 + p.DX, f.R.Y1 + p.DY}, f.C})
	}
	for _, r := range rules {
		p := pieceOf(r.Y0)
		pg := pages[min(max(p.Page, 0), n-1)]
		pg.Rules = append(pg.Rules, Rect{r.X0 + p.DX, r.Y0 + p.DY, r.X1 + p.DX, r.Y1 + p.DY})
	}
	for p := range ed.paraLines {
		for k, ref := range ed.paraLines[p] {
			ed.paraLines[p][k] = remap[ref]
		}
	}
	for k, ref := range ed.order {
		ed.order[k] = remap[ref]
	}
	ed.Pages = pages
	ed.Height, ed.Width = e.Height, e.Width
	return ed
}
