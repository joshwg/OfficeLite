// Package wmf reads Windows Metafiles (WMF, [MS-WMF]) into a list of
// drawing operations that a renderer plays onto any surface: text runs,
// lines, polygons, rectangles and ellipses. It covers what equation
// editors (Equation Editor 3, MathType) and simple clip art write; bitmaps,
// clipping regions, raster operations and text rotation are skipped.
//
// Coordinates come out as fractions of the picture (0..1 across and
// down), so the renderer only scales them to the box the picture is shown
// in. Text is Unicode, except text in a symbol font (charset 2, such as
// Symbol), which keeps the font's own codes as U+F0xx for the renderer to
// map as it maps w:sym characters.
package wmf

import (
	"encoding/binary"
	"errors"
	"image/color"
	"math"

	"officelite/common/textenc"
)

// Limits on what a file can make the reader do.
const (
	maxRecords = 1 << 17 // records read
	maxObjects = 1 << 12 // object table slots
	maxSaved   = 64      // SaveDC depth
	maxOps     = 1 << 16 // operations produced
)

// Kind is what an operation draws.
type Kind uint8

const (
	Text     Kind = iota // Text at At (Font, Align, Color)
	Polyline             // open line through Pts (Pen)
	Polygon              // closed shape Pts (Pen, Brush)
)

// Font is a WMF logical font. Size is its em height as a fraction of the
// picture's height.
type Font struct {
	Face    string
	Size    float64
	Bold    bool
	Italic  bool
	Symbol  bool // the face's own character codes (SYMBOL_CHARSET)
	Under   bool
	Strike  bool
	Angle   float64 // escapement in degrees (not drawn rotated)
	Charset byte
}

// Pen is how lines are stroked; None draws none. Width is a fraction of
// the picture's width (0 = the thinnest line).
type Pen struct {
	None  bool
	Width float64
	Color color.NRGBA
}

// Brush is how shapes are filled; None leaves them empty.
type Brush struct {
	None  bool
	Color color.NRGBA
}

// Point is a point as fractions of the picture's width and height.
type Point struct{ X, Y float64 }

// Text alignment (Op.Align), as WMF's TA_ flags.
const (
	AlignLeft     = 0
	AlignRight    = 2
	AlignCenter   = 6
	AlignTop      = 0
	AlignBottom   = 8
	AlignBaseline = 24
	alignUpdateCP = 1
)

// Op is one drawing operation.
type Op struct {
	Kind  Kind
	Pts   []Point // Polyline, Polygon
	Pen   Pen
	Brush Brush
	At    Point  // Text: the reference point
	Text  string // Text
	Font  Font
	Align uint16 // Text: horizontal (AlignLeft, AlignRight, AlignCenter) | vertical (AlignTop, AlignBottom, AlignBaseline)
	Color color.NRGBA
}

// Meta is a metafile read into operations. Width and Height are its size
// in points when the file says (a placeable header), else 0. Partial is
// set when the file holds something the reader skips that changes the
// picture (a bitmap), so that a caller with another picture of the same
// thing can prefer that one. Package pict reads QuickDraw pictures into
// the same form.
type Meta struct {
	Ops           []Op
	Width, Height float64
	Partial       bool
}

// IsWMF reports whether data starts like a Windows Metafile.
func IsWMF(data []byte) bool {
	if len(data) >= 22 && binary.LittleEndian.Uint32(data) == 0x9AC6CDD7 {
		return true
	}
	if len(data) < 18 {
		return false
	}
	typ, hdr, ver := binary.LittleEndian.Uint16(data), binary.LittleEndian.Uint16(data[2:]), binary.LittleEndian.Uint16(data[4:])
	return (typ == 1 || typ == 2) && hdr == 9 && (ver == 0x0100 || ver == 0x0300)
}

var errNotWMF = errors.New("wmf: not a Windows Metafile")

// Drawable reports whether data is a metafile with something to draw.
func Drawable(data []byte) bool {
	m, err := Parse(data)
	return err == nil && len(m.Ops) > 0
}

// object is a slot of the object table.
type object struct {
	kind  byte // 0 empty, 'f' font, 'p' pen, 'b' brush, 'o' other
	font  Font
	size  float64 // a font's height or a pen's width, in logical units
	pen   Pen
	brush Brush
}

// state is the drawing state SaveDC keeps.
type state struct {
	font        Font
	pen         Pen
	brush       Brush
	text        color.NRGBA
	align       uint16
	orgX, orgY  float64
	extX, extY  float64
	curX, curY  float64
	fontHLogic  float64 // the selected font's height in logical units
	penWLogic   float64
	windowGiven bool
}

// Parse reads a metafile.
func Parse(data []byte) (*Meta, error) {
	if !IsWMF(data) {
		return nil, errNotWMF
	}
	le := binary.LittleEndian
	m := &Meta{}
	st := state{pen: Pen{Color: color.NRGBA{A: 255}}, brush: Brush{Color: color.NRGBA{R: 255, G: 255, B: 255, A: 255}}, text: color.NRGBA{A: 255}, extX: 1, extY: 1}
	off := 0
	if le.Uint32(data) == 0x9AC6CDD7 {
		l, t := float64(int16(le.Uint16(data[6:]))), float64(int16(le.Uint16(data[8:])))
		r, b := float64(int16(le.Uint16(data[10:]))), float64(int16(le.Uint16(data[12:])))
		st.orgX, st.orgY, st.extX, st.extY = l, t, r-l, b-t
		if inch := float64(le.Uint16(data[14:])); inch > 0 {
			m.Width, m.Height = math.Abs(r-l)/inch*72, math.Abs(b-t)/inch*72
		}
		off = 22
	}
	if off+18 > len(data) {
		return nil, errNotWMF
	}
	off += int(le.Uint16(data[off+2:])) * 2
	objects := make([]object, 0, 8)
	var saved []state

	// to maps a logical point to fractions of the picture.
	to := func(x, y float64) Point {
		return Point{(x - st.orgX) / st.extX, (y - st.orgY) / st.extY}
	}
	add := func(op Op) {
		if len(m.Ops) < maxOps {
			m.Ops = append(m.Ops, op)
		}
	}
	scaledPen := func() Pen {
		p := st.pen
		p.Width = math.Abs(st.penWLogic / st.extX)
		return p
	}
	scaledFont := func() Font {
		f := st.font
		f.Size = math.Abs(st.fontHLogic / st.extY)
		return f
	}

	for n := 0; n < maxRecords && off+6 <= len(data); n++ {
		size := int(le.Uint32(data[off:])) * 2
		fn := le.Uint16(data[off+4:])
		if size < 6 || off+size > len(data) {
			break
		}
		p := data[off+6 : off+size]
		off += size
		i16 := func(k int) float64 {
			if 2*k+2 > len(p) {
				return 0
			}
			return float64(int16(le.Uint16(p[2*k:])))
		}
		u16 := func(k int) uint16 {
			if 2*k+2 > len(p) {
				return 0
			}
			return le.Uint16(p[2*k:])
		}
		colorAt := func(k int) color.NRGBA { // COLORREF at byte k
			if k+3 > len(p) {
				return color.NRGBA{A: 255}
			}
			return color.NRGBA{p[k], p[k+1], p[k+2], 255}
		}
		points := func(first, count int) []Point { // count points from word first
			if count < 0 || 2*(first+2*count) > len(p) {
				return nil
			}
			pts := make([]Point, count)
			for j := range pts {
				pts[j] = to(i16(first+2*j), i16(first+2*j+1))
			}
			return pts
		}
		newObject := func(o object) {
			for k := range objects {
				if objects[k].kind == 0 {
					objects[k] = o
					return
				}
			}
			if len(objects) < maxObjects {
				objects = append(objects, o)
			}
		}
		shape := func(pts []Point) {
			if len(pts) >= 2 {
				add(Op{Kind: Polygon, Pts: pts, Pen: scaledPen(), Brush: st.brush})
			}
		}

		switch fn {
		case 0x0000: // EOF
			return m, nil
		case 0x020B: // SetWindowOrg (y, x)
			st.orgY, st.orgX = i16(0), i16(1)
		case 0x020C: // SetWindowExt (y, x)
			if y, x := i16(0), i16(1); x != 0 && y != 0 {
				st.extY, st.extX, st.windowGiven = y, x, true
			}
		case 0x0209: // SetTextColor
			st.text = colorAt(0)
		case 0x012E: // SetTextAlign
			st.align = u16(0)
		case 0x001E: // SaveDC
			if len(saved) < maxSaved {
				saved = append(saved, st)
			}
		case 0x0127: // RestoreDC (-n: n levels back)
			k := int(int16(u16(0)))
			if k < 0 && -k <= len(saved) {
				st = saved[len(saved)+k]
				saved = saved[:len(saved)+k]
			}
		case 0x02FB: // CreateFontIndirect
			if len(p) < 18 {
				newObject(object{kind: 'o'})
				break
			}
			f := Font{Bold: i16(4) >= 600, Italic: p[10] != 0, Under: p[11] != 0, Strike: p[12] != 0, Charset: p[13], Angle: i16(2) / 10}
			face := p[18:]
			for k, c := range face {
				if c == 0 {
					face = face[:k]
					break
				}
			}
			f.Face = textenc.Windows1252(face)
			f.Symbol = f.Charset == 2
			h := i16(0)
			if h > 0 {
				h *= 0.87 // a cell height: the em is a little less
			}
			newObject(object{kind: 'f', font: f, size: math.Abs(h)})
		case 0x02FA: // CreatePenIndirect: style, width (x, y), color
			newObject(object{kind: 'p', pen: Pen{None: u16(0)&0xF == 5, Color: colorAt(6)}, size: math.Abs(i16(1))})
		case 0x02FC: // CreateBrushIndirect: style, color, hatch
			newObject(object{kind: 'b', brush: Brush{None: u16(0) == 1, Color: colorAt(2)}})
		case 0x00F7, 0x01F9, 0x0142, 0x06FF: // palette, pattern brush, DIB brush, region
			newObject(object{kind: 'o'})
		case 0x012D: // SelectObject
			k := int(u16(0))
			if k >= len(objects) {
				break
			}
			switch o := objects[k]; o.kind {
			case 'f':
				st.font, st.fontHLogic = o.font, o.size
			case 'p':
				st.pen, st.penWLogic = o.pen, o.size
			case 'b':
				st.brush = o.brush
			}
		case 0x01F0: // DeleteObject
			if k := int(u16(0)); k < len(objects) {
				objects[k] = object{}
			}
		case 0x0214: // MoveTo (y, x)
			st.curY, st.curX = i16(0), i16(1)
		case 0x0213: // LineTo (y, x)
			y, x := i16(0), i16(1)
			if !st.pen.None {
				add(Op{Kind: Polyline, Pts: []Point{to(st.curX, st.curY), to(x, y)}, Pen: scaledPen()})
			}
			st.curX, st.curY = x, y
		case 0x0325: // Polyline
			if pts := points(1, int(u16(0))); len(pts) >= 2 && !st.pen.None {
				add(Op{Kind: Polyline, Pts: pts, Pen: scaledPen()})
			}
		case 0x0324: // Polygon
			shape(points(1, int(u16(0))))
		case 0x0538: // PolyPolygon: count, counts..., points
			nPoly := int(u16(0))
			if nPoly < 0 || 2*(1+nPoly) > len(p) {
				break
			}
			at := 1 + nPoly
			for j := range nPoly {
				c := int(u16(1 + j))
				shape(points(at, c))
				at += 2 * c
			}
		case 0x041B: // Rectangle (bottom, right, top, left)
			b, r, t, l := i16(0), i16(1), i16(2), i16(3)
			shape([]Point{to(l, t), to(r, t), to(r, b), to(l, b)})
		case 0x0418: // Ellipse (bottom, right, top, left)
			b, r, t, l := i16(0), i16(1), i16(2), i16(3)
			cx, cy, rx, ry := (l+r)/2, (t+b)/2, math.Abs(r-l)/2, math.Abs(b-t)/2
			pts := make([]Point, 32)
			for j := range pts {
				a := 2 * math.Pi * float64(j) / 32
				pts[j] = to(cx+rx*math.Cos(a), cy+ry*math.Sin(a))
			}
			shape(pts)
		case 0x0521: // TextOut: count, string (padded to words), y, x
			c := int(u16(0))
			w := (c + 1) / 2
			if c < 0 || 2+2*w+4 > len(p) {
				break
			}
			text := p[2 : 2+c]
			y, x := i16(1+w), i16(2+w)
			m.text(&st, text, x, y, scaledFont(), to, add)
		case 0x0A32: // ExtTextOut: y, x, count, options, [rect], string, [dx]
			c, opts := int(u16(2)), u16(3)
			at := 8
			if opts&0x0006 != 0 { // ETO_OPAQUE | ETO_CLIPPED carry a rectangle
				at += 8
			}
			if c < 0 || at+c > len(p) {
				break
			}
			m.text(&st, p[at:at+c], i16(1), i16(0), scaledFont(), to, add)
		}
	}
	return m, nil
}

// text adds a text run at logical (x, y), or at the current position
// when the alignment says to use and move it.
func (m *Meta) text(st *state, b []byte, x, y float64, f Font, to func(x, y float64) Point, add func(Op)) {
	if len(b) == 0 {
		return
	}
	var s string
	if f.Symbol {
		r := make([]rune, len(b))
		for k, c := range b {
			r[k] = 0xF000 + rune(c)
		}
		s = string(r)
	} else {
		s = textenc.Windows1252(b)
	}
	if st.align&alignUpdateCP != 0 {
		x, y = st.curX, st.curY
	}
	add(Op{Kind: Text, At: to(x, y), Text: s, Font: f, Align: st.align &^ alignUpdateCP, Color: st.text})
}
