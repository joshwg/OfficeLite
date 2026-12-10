// Package pict reads QuickDraw pictures (Mac PICT, version 2) into the
// drawing operations of package wmf, so that the same player draws them:
// text runs, lines, rectangles and polygons. It covers what Word for Mac
// stores beside an embedded equation (the r:pict picture of an Equation
// Editor or MathType object), which is text and lines; bitmaps, regions,
// ovals and arcs are skipped, and a picture that had any is marked
// Partial. Version 1 pictures (one-byte opcodes, from before 1987) are not
// read.
//
// Coordinates come out as fractions of the picture, as in package wmf.
// QuickDraw writes points vertical first (v, h). Text is Mac OS Roman,
// except text in a symbol font (Symbol), which keeps the font's own codes
// as U+F0xx for the renderer to map as it maps Word's w:sym characters.
//
// Reference: Inside Macintosh: Imaging With QuickDraw (1994), appendix A,
// "Picture Opcodes".
package pict

import (
	"encoding/binary"
	"errors"
	"image/color"
	"strings"

	"officelite/common/textenc"
	"officelite/common/wmf"
)

// Limits on what a file can make the reader do.
const (
	maxOpcodes = 1 << 17 // opcodes read
	maxOps     = 1 << 16 // operations produced
	maxPoly    = 1 << 12 // points in one polygon
)

var errNotPICT = errors.New("pict: not a version 2 QuickDraw picture")

// start returns where the picture's header (its size word) begins in
// data: 0, or 512 after the header of a PICT file as the Mac saved it;
// -1 when data is not a version 2 picture.
func start(data []byte) int {
	for _, off := range []int{0, 512} {
		// size (2), frame (8), then the version opcode 0x0011 0x02FF.
		if len(data) >= off+16 && binary.BigEndian.Uint32(data[off+10:]) == 0x001102FF {
			return off
		}
	}
	return -1
}

// IsPICT reports whether data is a version 2 QuickDraw picture.
func IsPICT(data []byte) bool { return start(data) >= 0 }

// Drawable reports whether data is a picture with something to draw.
func Drawable(data []byte) bool {
	m, err := Parse(data)
	return err == nil && len(m.Ops) > 0
}

// reader walks the opcodes of one picture.
type reader struct {
	b   []byte
	off int
	bad bool // ran past the end
}

func (r *reader) need(n int) []byte {
	if n < 0 || r.off+n > len(r.b) {
		r.bad = true
		r.off = len(r.b)
		// Zeros for the caller to read: at most a Pascal string's
		// worth, whatever length a damaged file claims.
		return make([]byte, min(max(n, 0), 256))
	}
	p := r.b[r.off : r.off+n]
	r.off += n
	return p
}
func (r *reader) u8() int  { return int(r.need(1)[0]) }
func (r *reader) i8() int  { return int(int8(r.need(1)[0])) }
func (r *reader) u16() int { return int(binary.BigEndian.Uint16(r.need(2))) }
func (r *reader) i16() int { return int(int16(binary.BigEndian.Uint16(r.need(2)))) }
func (r *reader) u32() int { return int(binary.BigEndian.Uint32(r.need(4))) }

// skip passes n bytes without allocating, whatever length a damaged
// file claims (a 4 GB claim once cost 4 GB per fuzz worker).
func (r *reader) skip(n int) {
	if n < 0 || n > len(r.b)-r.off {
		r.bad = true
		r.off = len(r.b)
		return
	}
	r.off += n
}

// point reads a QuickDraw point: v, then h.
func (r *reader) point() (h, v float64) {
	vv := r.i16()
	return float64(r.i16()), float64(vv)
}

// rect reads a QuickDraw rectangle: top, left, bottom, right.
func (r *reader) rect() (l, t, rr, b float64) {
	t, l = float64(r.i16()), float64(r.i16())
	b, rr = float64(r.i16()), float64(r.i16())
	return
}

// fixed reads a 16.16 fixed-point number.
func (r *reader) fixed() float64 { return float64(int32(r.u32())) / 65536 }

// Parse reads a picture.
func Parse(data []byte) (*wmf.Meta, error) {
	off := start(data)
	if off < 0 {
		return nil, errNotPICT
	}
	r := &reader{b: data, off: off + 2}
	fl, ft, fr, fb := r.rect()
	m := &wmf.Meta{Width: fr - fl, Height: fb - ft}
	// The drawing's coordinates: the frame, unless the extended header
	// gives the source rectangle at a finer resolution.
	x0, y0, w, h := fl, ft, fr-fl, fb-ft
	r.skip(4) // the version opcode and 0x02FF

	black := color.NRGBA{A: 255}
	var (
		fonts        = map[int]string{} // font number -> name, from fontName opcodes
		fontNum      int
		size         float64 = 12
		face         int
		ratioV       float64 = 1
		fg                   = black
		penW, penH   float64 = 1, 1
		penX, penY   float64 // the pen location
		textX, textY float64 // where the last text was drawn
		lastRect     [4]float64
		lastPoly     []wmf.Point
	)
	to := func(x, y float64) wmf.Point { return wmf.Point{X: (x - x0) / w, Y: (y - y0) / h} }
	add := func(o wmf.Op) {
		if len(m.Ops) < maxOps {
			m.Ops = append(m.Ops, o)
		}
	}
	pen := func() wmf.Pen { return wmf.Pen{Width: max(penW, penH) / w, Color: fg} }
	// line draws from (ax, ay) to (bx, by). QuickDraw's pen hangs below
	// and right of the path it follows; the line is drawn along its
	// middle, as thick as the pen across it.
	line := func(ax, ay, bx, by float64) {
		thick := max(penW, penH)
		switch {
		case ay == by:
			thick = penH
		case ax == bx:
			thick = penW
		}
		if thick <= 0 {
			return
		}
		dx, dy := penW/2, penH/2
		p := wmf.Pen{Width: thick / w, Color: fg}
		a, b := to(ax+dx, ay+dy), to(bx+dx, by+dy)
		if ay == by { // a horizontal line covers its last pixel too
			b = to(bx+penW, by+dy)
			a = to(ax, ay+dy)
		}
		add(wmf.Op{Kind: wmf.Polyline, Pts: []wmf.Point{a, b}, Pen: p})
		penX, penY = bx, by
	}
	text := func(x, y float64, s []byte) {
		textX, textY = x, y
		if len(s) == 0 || size <= 0 {
			return
		}
		name := fonts[fontNum]
		f := wmf.Font{Face: macFace(name), Size: size * ratioV / h, Bold: face&1 != 0, Italic: face&2 != 0, Under: face&4 != 0}
		var str string
		if symbolFont(name) {
			f.Symbol = true
			rs := make([]rune, len(s))
			for k, c := range s {
				rs[k] = 0xF000 + rune(c)
			}
			str = string(rs)
		} else {
			str = textenc.MacRoman(s)
		}
		add(wmf.Op{Kind: wmf.Text, At: to(x, y), Text: str, Font: f, Align: wmf.AlignLeft | wmf.AlignBaseline, Color: fg})
	}
	shape := func(pts []wmf.Point, paint, frame bool) {
		o := wmf.Op{Kind: wmf.Polygon, Pts: pts, Pen: wmf.Pen{None: true}, Brush: wmf.Brush{None: true}}
		if paint {
			o.Brush = wmf.Brush{Color: fg}
		}
		if frame {
			o.Pen = pen()
		}
		add(o)
	}
	rectPts := func(q [4]float64) []wmf.Point {
		return []wmf.Point{to(q[0], q[1]), to(q[2], q[1]), to(q[2], q[3]), to(q[0], q[3])}
	}

	for n := 0; n < maxOpcodes && !r.bad && r.off+2 <= len(r.b); n++ {
		if (r.off-off)%2 != 0 { // version 2 opcodes start on even offsets
			r.off++
		}
		op := r.u16()
		switch {
		case op == 0x00FF: // OpEndPic
			return m, nil
		case op == 0x0C00: // HeaderOp
			v := r.i16()
			r.skip(2)
			if v == -2 { // extended: resolution, then the source rectangle
				r.fixed()
				r.fixed()
				l, t, rr, b := r.rect()
				if rr > l && b > t {
					x0, y0, w, h = l, t, rr-l, b-t
				}
				r.skip(4)
			} else { // the bounding rectangle in fixed point (left, top, right, bottom)
				l, t, rr, b := r.fixed(), r.fixed(), r.fixed(), r.fixed()
				if rr > l && b > t {
					x0, y0, w, h = l, t, rr-l, b-t
				}
				r.skip(4)
			}
		case op == 0x0003: // TxFont
			fontNum = r.u16()
		case op == 0x0004: // TxFace
			face = r.u8()
		case op == 0x000D: // TxSize
			size = float64(r.u16())
		case op == 0x0007: // PnSize (v, h)
			penH, penW = float64(r.i16()), float64(r.i16())
		case op == 0x0010: // TxRatio: numerator, denominator points
			nv, _ := float64(r.i16()), r.i16()
			dv, _ := float64(r.i16()), r.i16()
			if nv > 0 && dv > 0 {
				ratioV = nv / dv
			}
		case op == 0x001A: // RGBFgCol
			fg = color.NRGBA{R: uint8(r.u16() >> 8), G: uint8(r.u16() >> 8), B: uint8(r.u16() >> 8), A: 255}
		case op == 0x002C: // fontName: length, font number, name
			n := r.u16()
			end := r.off + n
			num := r.u16()
			name := textenc.MacRoman(r.need(r.u8()))
			fonts[num] = name
			r.off = min(end, len(r.b))
		case op == 0x0020: // Line: from, to
			ax, ay := r.point()
			bx, by := r.point()
			line(ax, ay, bx, by)
		case op == 0x0021: // LineFrom: to
			bx, by := r.point()
			line(penX, penY, bx, by)
		case op == 0x0022: // ShortLine: from, dh, dv
			ax, ay := r.point()
			dh, dv := float64(r.i8()), float64(r.i8())
			line(ax, ay, ax+dh, ay+dv)
		case op == 0x0023: // ShortLineFrom: dh, dv
			dh, dv := float64(r.i8()), float64(r.i8())
			line(penX, penY, penX+dh, penY+dv)
		case op == 0x0028: // LongText: location, count, text
			x, y := r.point()
			text(x, y, r.need(r.u8()))
		case op == 0x0029: // DHText: dh, count, text
			dh := float64(r.u8())
			text(textX+dh, textY, r.need(r.u8()))
		case op == 0x002A: // DVText
			dv := float64(r.u8())
			text(textX, textY+dv, r.need(r.u8()))
		case op == 0x002B: // DHDVText
			dh, dv := float64(r.u8()), float64(r.u8())
			text(textX+dh, textY+dv, r.need(r.u8()))
		case op >= 0x0030 && op <= 0x0034: // frame, paint, erase, invert, fill Rect
			l, t, rr, b := r.rect()
			lastRect = [4]float64{l, t, rr, b}
			if op != 0x0032 && op != 0x0033 {
				shape(rectPts(lastRect), op != 0x0030, op == 0x0030)
			}
		case op >= 0x0038 && op <= 0x003C: // the same Rect
			if op != 0x003A && op != 0x003B {
				shape(rectPts(lastRect), op != 0x0038, op == 0x0038)
			}
		case op >= 0x0070 && op <= 0x0074: // frame, paint, erase, invert, fill Poly
			n := r.u16()
			end := r.off + n - 2
			r.rect()
			var pts []wmf.Point
			for r.off+4 <= end && len(pts) < maxPoly {
				x, y := r.point()
				pts = append(pts, to(x, y))
			}
			r.off = min(max(end, r.off), len(r.b))
			lastPoly = pts
			if len(pts) >= 2 && op != 0x0072 && op != 0x0073 {
				if op == 0x0070 {
					add(wmf.Op{Kind: wmf.Polyline, Pts: pts, Pen: pen()})
				} else {
					shape(pts, true, false)
				}
			}
		case op >= 0x0078 && op <= 0x007C: // the same Poly
			if len(lastPoly) >= 2 && op != 0x007A && op != 0x007B {
				if op == 0x0078 {
					add(wmf.Op{Kind: wmf.Polyline, Pts: lastPoly, Pen: pen()})
				} else {
					shape(lastPoly, true, false)
				}
			}
		case op == 0x00A1: // LongComment: kind, size, data (PostScript for printers...)
			r.skip(2)
			r.skip(r.u16())
		case op >= 0x0090 && op <= 0x009B: // bitmaps and pixmaps: not drawn, and their
			// length takes decoding the pixel map, so reading stops here.
			m.Partial = true
			return m, nil
		default:
			if !skip(r, op) {
				m.Partial = true
				return m, nil
			}
		}
	}
	if r.bad {
		m.Partial = true
	}
	return m, nil
}

// skip passes over the data of an opcode Parse does not draw, by the
// lengths the opcode table gives; false for one whose length it cannot
// tell.
func skip(r *reader, op int) bool {
	var n int
	switch {
	case op == 0x0000, op == 0x001C, op == 0x001E, op >= 0x0017 && op <= 0x0019,
		op >= 0x003D && op <= 0x003F, op >= 0x0048 && op <= 0x004F, op >= 0x0058 && op <= 0x005F,
		op >= 0x007D && op <= 0x007F, op >= 0x0088 && op <= 0x008F, op >= 0x00B0 && op <= 0x00CF,
		op >= 0x8000 && op <= 0x80FF:
		n = 0
	case op == 0x0001, op >= 0x0080 && op <= 0x0087: // regions: their size includes the size word
		n = r.u16() - 2
	case op == 0x0005, op == 0x0008, op == 0x0015, op == 0x0016, op == 0x00A0, op == 0x0011:
		n = 2
	case op == 0x0006, op == 0x000B, op == 0x000C, op == 0x000E, op == 0x000F, op >= 0x0068 && op <= 0x006F:
		n = 4
	case op == 0x001B, op == 0x001D, op == 0x001F:
		n = 6
	case op == 0x0009, op == 0x000A, op == 0x0002, op >= 0x0035 && op <= 0x0037,
		op >= 0x0040 && op <= 0x0047, op >= 0x0050 && op <= 0x0057:
		n = 8
	case op >= 0x0060 && op <= 0x0067:
		n = 12
	case op >= 0x0024 && op <= 0x0027, op >= 0x002D && op <= 0x002F, op >= 0x0075 && op <= 0x0077,
		op >= 0x0092 && op <= 0x0097, op >= 0x009C && op <= 0x009F, op >= 0x00A2 && op <= 0x00AF:
		n = r.u16()
	case op >= 0x00D0 && op <= 0x00FE, op >= 0x8100:
		n = r.u32()
	case op >= 0x0100 && op <= 0x7FFF:
		n = (op >> 8) * 2
	default:
		return false
	}
	r.skip(n)
	return !r.bad
}

// macFace returns the font to draw a classic Mac font name with: the
// face Windows and Word use for it.
func macFace(name string) string {
	switch strings.ToLower(name) {
	case "times":
		return "Times New Roman"
	case "helvetica", "geneva":
		return "Arial"
	case "courier", "monaco":
		return "Courier New"
	case "":
		return "Times New Roman"
	}
	return name
}

// symbolFont reports whether a font's codes are symbols, not Mac Roman.
func symbolFont(name string) bool {
	switch strings.ToLower(name) {
	case "symbol", "mt extra", "mt symbol", "zapf dingbats", "wingdings", "webdings":
		return true
	}
	return false
}
