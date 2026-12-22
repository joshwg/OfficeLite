// Windows Metafile pictures (common/wmf): the pictures that Equation
// Editor 3 and MathType objects carry of themselves, and old clip art.
// They are drawn as what they are (text in the document's fonts, lines
// and shapes), so they stay sharp at any zoom and in PDF export, rather
// than decoded to pixels.

package layout

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"officelite/common/gui"
	"officelite/common/pdf"
	"officelite/common/pict"
	"officelite/common/wmf"
	"officelite/word/model"
)

// metafile returns picture p read as a metafile (read once, cached), or
// nil when it isn't one: a Windows Metafile, or a QuickDraw picture
// (PICT), which package pict reads into the same operations.
func (e *Engine) metafile(p *model.Picture) *wmf.Meta {
	if p == nil {
		return nil
	}
	parse := wmf.Parse
	switch {
	case wmf.IsWMF(p.Data):
	case pict.IsPICT(p.Data):
		parse = pict.Parse
	default:
		return nil
	}
	if m, ok := e.metas[p]; ok {
		return m
	}
	m, err := parse(p.Data)
	if err != nil {
		m = nil
	}
	if e.metas == nil {
		e.metas = map[*model.Picture]*wmf.Meta{}
	}
	e.metas[p] = m
	return m
}

// shownMeta returns the metafile object o is drawn from: its picture's
// Vector (a PICT beside a bitmap) while the picture is not cropped, else
// the picture itself when it is a metafile; nil for a bitmap.
func (e *Engine) shownMeta(o *model.Opaque) *wmf.Meta {
	if o == nil || o.Picture == nil {
		return nil
	}
	if v := o.Picture.Vector; v != nil && o.Look.Crop == [4]float64{} {
		if m, ok := e.vectors[o.Picture]; ok {
			return m
		}
		m, err := pict.Parse(v)
		if err != nil {
			m = nil
		}
		if e.vectors == nil {
			e.vectors = map[*model.Picture]*wmf.Meta{}
		}
		e.vectors[o.Picture] = m
		if m != nil {
			return m
		}
	}
	return e.metafile(o.Picture)
}

// metaSurface is what a metafile is played onto (in points).
type metaSurface struct {
	line func(pts []pt, width float64, c color.NRGBA, closed bool)
	fill func(pts []pt, c color.NRGBA)
	text func(st *TextStyle, s string, x, base float64)
}

// playMeta draws metafile m into box r (points) on surface out.
func (e *Engine) playMeta(m *wmf.Meta, r Rect, out metaSurface) {
	w, h := r.X1-r.X0, r.Y1-r.Y0
	at := func(p wmf.Point) pt { return pt{r.X0 + p.X*w, r.Y0 + p.Y*h} }
	for k := range m.Ops {
		o := &m.Ops[k]
		switch o.Kind {
		case wmf.Polyline, wmf.Polygon:
			pts := make([]pt, len(o.Pts))
			for i, p := range o.Pts {
				pts[i] = at(p)
			}
			closed := o.Kind == wmf.Polygon
			if closed && !o.Brush.None {
				out.fill(pts, o.Brush.Color)
			}
			if !o.Pen.None {
				// A pen of width 0 is the thinnest line the device draws.
				out.line(pts, max(o.Pen.Width*w, 0.4), o.Pen.Color, closed)
			}
		case wmf.Text:
			f := o.Font
			if !(f.Size > 0) {
				continue
			}
			st := &TextStyle{Family: f.Face, Size: f.Size * h, Color: o.Color, Underline: f.Under, Strike: f.Strike}
			st.Font = font.Font{Typeface: gui.Typeface(f.Face)}
			if f.Italic {
				st.Font.Style = font.Italic
			}
			if f.Bold {
				st.Font.Weight = font.Bold
			}
			st = e.intern(st)
			s := o.Text
			if f.Symbol {
				s = symbolText(s, f.Face)
			}
			ms := e.m.measure(st, s)
			p := at(o.At)
			switch o.Align & 6 {
			case wmf.AlignCenter:
				p.X -= ms.width / 2
			case wmf.AlignRight:
				p.X -= ms.width
			}
			switch o.Align & 24 {
			case wmf.AlignBaseline:
			case wmf.AlignBottom:
				p.Y -= ms.desc
			default: // top
				p.Y += ms.ascent
			}
			out.text(st, s, p.X, p.Y)
		}
	}
}

// drawMeta draws metafile m into box r (points) at scale s, clipped to it.
func (e *Engine) drawMeta(ops *op.Ops, m *wmf.Meta, r Rect, s float64) {
	px := func(v float64) int { return int(math.Round(v * s)) }
	defer clip.Rect{Min: image.Pt(px(r.X0), px(r.Y0)), Max: image.Pt(px(r.X1), px(r.Y1))}.Push(ops).Pop()
	path := func(pts []pt, closed bool) clip.PathSpec {
		var p clip.Path
		p.Begin(ops)
		for i, q := range pts {
			v := f32.Pt(float32(q.X*s), float32(q.Y*s))
			if i == 0 {
				p.MoveTo(v)
			} else {
				p.LineTo(v)
			}
		}
		if closed {
			p.Close()
		}
		return p.End()
	}
	e.playMeta(m, r, metaSurface{
		line: func(pts []pt, width float64, c color.NRGBA, closed bool) {
			paint.FillShape(ops, e.dc(c), clip.Stroke{Path: path(pts, closed), Width: float32(max(width*s, 1))}.Op())
		},
		fill: func(pts []pt, c color.NRGBA) {
			paint.FillShape(ops, e.dc(c), clip.Outline{Path: path(pts, true)}.Op())
		},
		text: func(st *TextStyle, str string, x, base float64) {
			e.drawText(ops, st, str, x*s, base*s, s, nil)
		},
	})
}

// meta draws metafile m into box r of the PDF page, clipped to it.
func (x *pdfExport) meta(m *wmf.Meta, r Rect) {
	p := x.p
	p.Save()
	defer p.Restore()
	p.ClipRect(r.X0, r.Y0, r.X1-r.X0, r.Y1-r.Y0)
	points := func(pts []pt) []pdf.Point {
		out := make([]pdf.Point, len(pts))
		for i, q := range pts {
			out[i] = pdf.Point{X: q.X, Y: q.Y}
		}
		return out
	}
	x.e.playMeta(m, r, metaSurface{
		line: func(pts []pt, width float64, c color.NRGBA, closed bool) {
			p.StrokePolyline(points(pts), closed, width, c)
		},
		fill: func(pts []pt, c color.NRGBA) { p.FillPolygon(points(pts), c) },
		text: func(st *TextStyle, s string, xpos, base float64) { x.text(st, s, xpos, base, nil) },
	})
}
