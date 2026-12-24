// Replaying pages elsewhere than in a PDF file: a document with Record set
// keeps what is drawn on its pages, and Replay draws it again on a Canvas,
// such as a printer (gui.Print). Text is replayed as the outlines of its
// glyphs, so that the canvas needs no fonts.

package pdf

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"sync"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
)

// Canvas draws a page's content. Coordinates are points from the page's
// top-left corner, y growing downwards, as on a Page.
type Canvas interface {
	// Fill fills the path (nonzero winding).
	Fill(path []Segment, c color.NRGBA)
	// Stroke strokes the path with width lw, dashed when dash is given,
	// with round joins or mitered ones.
	Stroke(path []Segment, lw float64, dash []float64, round bool, c color.NRGBA)
	// Image draws im stretched to the rectangle.
	Image(im image.Image, x, y, w, h float64)
	// Save, Restore, ClipRect and Transform are as on a Page.
	Save()
	Restore()
	ClipRect(x, y, w, h float64)
	Transform(a, b, c, d, e, f float64)
}

// SegmentKind is what a Segment does.
type SegmentKind uint8

// The kinds of Segment. A curve is a cubic Bézier: two control points and
// its end.
const (
	MoveTo SegmentKind = iota
	LineTo
	CurveTo
	ClosePath
)

// Segment is a step of a path: P[0] for MoveTo and LineTo, all three for
// CurveTo.
type Segment struct {
	Kind SegmentKind
	P    [3]Point
}

// Page returns page i, from 0.
func (d *Document) Page(i int) *Page { return d.pages[i] }

// Replay draws the page's content on c. The document must have had Record
// set before the page was drawn.
func (p *Page) Replay(c Canvas) {
	for _, f := range p.recorded {
		f(c)
	}
}

// record keeps a drawing step for Replay, when the document records.
func (p *Page) record(f func(Canvas)) {
	if p.doc.Record {
		p.recorded = append(p.recorded, f)
	}
}

// rectPath is the path around a rectangle.
func rectPath(x, y, w, h float64) []Segment {
	return linePath([]Point{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}, true)
}

// linePath is the path through pts, back to the start when closed.
func linePath(pts []Point, closed bool) []Segment {
	path := make([]Segment, 0, len(pts)+1)
	for i, q := range pts {
		k := LineTo
		if i == 0 {
			k = MoveTo
		}
		path = append(path, Segment{Kind: k, P: [3]Point{q}})
	}
	if closed {
		path = append(path, Segment{Kind: ClosePath})
	}
	return path
}

// outlines is a face's glyph outlines, parsed when first drawn.
type outlines struct {
	once   sync.Once
	mu     sync.Mutex // font.Face isn't safe for concurrent use
	face   *font.Face
	glyphs map[uint16][]Segment
}

// outline is glyph g as a path in ems, its origin on the baseline and y
// growing downwards; nil for a blank glyph or a font that can't be read.
func (f *face) outline(g uint16) []Segment {
	o := &f.shapes
	o.once.Do(func() {
		o.glyphs = map[uint16][]Segment{}
		if fs, err := font.ParseTTC(bytes.NewReader(f.file)); err == nil && f.index < len(fs) {
			o.face = fs[f.index]
		}
	})
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.face == nil {
		return nil
	}
	if path, ok := o.glyphs[g]; ok {
		return path
	}
	var path []Segment
	if data, ok := o.face.GlyphDataOutline(font.GID(g)); ok {
		path = f.glyphPath(data.Segments)
	}
	o.glyphs[g] = path
	return path
}

// glyphPath converts a glyph's outline from font units, turning its
// quadratic curves into cubic ones.
func (f *face) glyphPath(segs []font.Segment) []Segment {
	at := func(p font.SegmentPoint) Point {
		return Point{float64(p.X) / f.unitsPerEm, -float64(p.Y) / f.unitsPerEm}
	}
	path := make([]Segment, 0, len(segs)+2)
	var cur Point
	for _, s := range segs {
		a := at(s.Args[0])
		switch s.Op {
		case ot.SegmentOpMoveTo:
			if len(path) > 0 {
				path = append(path, Segment{Kind: ClosePath})
			}
			path = append(path, Segment{Kind: MoveTo, P: [3]Point{a}})
			cur = a
		case ot.SegmentOpLineTo:
			path = append(path, Segment{Kind: LineTo, P: [3]Point{a}})
			cur = a
		case ot.SegmentOpQuadTo:
			end := at(s.Args[1])
			path = append(path, Segment{Kind: CurveTo, P: [3]Point{
				{cur.X + (a.X-cur.X)*2/3, cur.Y + (a.Y-cur.Y)*2/3},
				{end.X + (a.X-end.X)*2/3, end.Y + (a.Y-end.Y)*2/3},
				end,
			}})
			cur = end
		case ot.SegmentOpCubeTo:
			cur = at(s.Args[2])
			path = append(path, Segment{Kind: CurveTo, P: [3]Point{a, at(s.Args[1]), cur}})
		}
	}
	if len(path) > 0 {
		path = append(path, Segment{Kind: ClosePath})
	}
	return path
}

// recordGlyphs keeps a run of m's glyphs for Replay: glyph i starts at
// xs[i] on the baseline y. hs is the horizontal scale.
func (p *Page) recordGlyphs(m *member, glyphs []uint16, xs []float64, y, size, hs float64, c color.NRGBA) {
	if !p.doc.Record {
		return
	}
	skew := 0.0
	if m.fakeItalic {
		skew = 0.2
	}
	p.record(func(cv Canvas) {
		var path []Segment
		for i, g := range glyphs {
			for _, s := range m.face.outline(g) {
				for j, q := range s.P {
					s.P[j] = Point{xs[i] + (q.X*hs-q.Y*skew)*size, y + q.Y*size}
				}
				path = append(path, s)
			}
		}
		if len(path) == 0 {
			return
		}
		cv.Fill(path, c)
		if m.fakeBold {
			cv.Stroke(path, size*fakeBoldWidth, nil, true, c)
		}
	})
}

// decoded is the image's pixels, nil when they can't be decoded.
func (im *imageObj) decoded() image.Image {
	if im.filter != "" {
		img, err := jpeg.Decode(bytes.NewReader(im.data))
		if err != nil {
			return nil
		}
		return img
	}
	out := image.NewNRGBA(image.Rect(0, 0, im.w, im.h))
	for i := range im.w * im.h {
		a := byte(255)
		if im.alpha != nil {
			a = im.alpha[i]
		}
		copy(out.Pix[4*i:], []byte{im.data[3*i], im.data[3*i+1], im.data[3*i+2], a})
	}
	return out
}
