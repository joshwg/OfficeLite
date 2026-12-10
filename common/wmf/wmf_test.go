package wmf

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// builder writes a metafile record by record.
type builder struct{ recs bytes.Buffer }

func (b *builder) rec(fn uint16, words ...int16) *builder {
	binary.Write(&b.recs, binary.LittleEndian, uint32(3+len(words)))
	binary.Write(&b.recs, binary.LittleEndian, fn)
	for _, w := range words {
		binary.Write(&b.recs, binary.LittleEndian, w)
	}
	return b
}

// raw adds a record with byte parameters (padded to words).
func (b *builder) raw(fn uint16, params []byte) *builder {
	if len(params)%2 == 1 {
		params = append(params, 0)
	}
	binary.Write(&b.recs, binary.LittleEndian, uint32(3+len(params)/2))
	binary.Write(&b.recs, binary.LittleEndian, fn)
	b.recs.Write(params)
	return b
}

// font adds CreateFontIndirect: height (logical, negative = em), weight,
// italic, charset, face.
func (b *builder) font(h, weight int16, italic bool, charset byte, face string) *builder {
	p := make([]byte, 18)
	binary.LittleEndian.PutUint16(p[0:], uint16(h))
	binary.LittleEndian.PutUint16(p[8:], uint16(weight))
	if italic {
		p[10] = 1
	}
	p[13] = charset
	p = append(p, face...)
	p = append(p, 0)
	return b.raw(0x02FB, p)
}

// text adds ExtTextOut at (x, y).
func (b *builder) text(x, y int16, s string) *builder {
	p := make([]byte, 8)
	binary.LittleEndian.PutUint16(p[0:], uint16(y))
	binary.LittleEndian.PutUint16(p[2:], uint16(x))
	binary.LittleEndian.PutUint16(p[4:], uint16(len(s)))
	return b.raw(0x0A32, append(p, s...))
}

// bytes is the file: a placeable header for a w × h logical box at
// inch units per inch, the standard header, the records, EOF.
func (b *builder) bytes(w, h, inch int16) []byte {
	b.rec(0x0000)
	var out bytes.Buffer
	le := binary.LittleEndian
	binary.Write(&out, le, uint32(0x9AC6CDD7))
	binary.Write(&out, le, []int16{0, 0, 0, w, h, inch})
	binary.Write(&out, le, []uint16{0, 0, 0}) // reserved, checksum
	binary.Write(&out, le, []uint16{1, 9, 0x0300})
	binary.Write(&out, le, uint32(9+b.recs.Len()/2))
	binary.Write(&out, le, []uint16{4, 0, 0, 0})
	out.Write(b.recs.Bytes())
	return out.Bytes()
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// An Equation Editor picture: a fraction bar drawn with a pen, italic
// text, and a Symbol-font character, at the baseline; sizes and places
// come out as fractions of the picture, its size from the header.
func TestEquation(t *testing.T) {
	var b builder
	b.rec(0x012E, 24)        // SetTextAlign: baseline
	b.rec(0x020B, 0, 0)      // SetWindowOrg
	b.rec(0x020C, 500, 1000) // SetWindowExt: 1000 × 500
	b.raw(0x02FA, []byte{0, 0, 10, 0, 0, 0, 0, 0, 0, 0})
	b.rec(0x012D, 0)        // SelectObject 0 (the pen)
	b.rec(0x0214, 250, 100) // MoveTo (y, x)
	b.rec(0x0213, 250, 900) // LineTo
	b.font(-200, 400, true, 0, "Times New Roman")
	b.rec(0x012D, 1)
	b.text(400, 200, "Q")
	b.font(-200, 700, false, 2, "Symbol")
	b.rec(0x012D, 2)
	b.text(100, 400, "D")
	data := b.bytes(1000, 500, 1440)
	if !IsWMF(data) || !Drawable(data) {
		t.Fatal("not read as a metafile")
	}
	m, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if !near(m.Width, 1000.0/1440*72) || !near(m.Height, 500.0/1440*72) {
		t.Errorf("size %v × %v pt", m.Width, m.Height)
	}
	if len(m.Ops) != 3 {
		t.Fatalf("%d ops: %+v", len(m.Ops), m.Ops)
	}
	bar, q, delta := m.Ops[0], m.Ops[1], m.Ops[2]
	if bar.Kind != Polyline || len(bar.Pts) != 2 || !near(bar.Pts[0].X, 0.1) || !near(bar.Pts[1].X, 0.9) || !near(bar.Pts[0].Y, 0.5) || !near(bar.Pen.Width, 0.01) {
		t.Errorf("fraction bar %+v", bar)
	}
	if q.Kind != Text || q.Text != "Q" || !q.Font.Italic || q.Font.Bold || !near(q.Font.Size, 0.4) || !near(q.At.X, 0.4) || !near(q.At.Y, 0.4) || q.Align != AlignBaseline {
		t.Errorf("Q %+v", q)
	}
	if delta.Text != "" || !delta.Font.Symbol || !delta.Font.Bold || delta.Font.Face != "Symbol" {
		t.Errorf("Symbol D %+v", delta)
	}
}

// Shapes fill with the brush and stroke with the pen; deleted objects
// free their slot for the next one; RestoreDC goes back to the state
// SaveDC kept; a null pen draws no lines.
func TestShapesAndState(t *testing.T) {
	var b builder
	b.raw(0x02FC, []byte{0, 0, 255, 0, 0, 0, 0, 0}) // red brush: slot 0
	b.rec(0x012D, 0)
	b.rec(0x001E) // SaveDC
	b.rec(0x01F0, 0)
	b.raw(0x02FC, []byte{1, 0, 0, 0, 0, 0, 0, 0}) // null brush: reuses slot 0
	b.rec(0x012D, 0)
	b.rec(0x041B, 40, 40, 10, 10) // Rectangle: unfilled
	b.rec(0x0127, -1)             // RestoreDC: red again
	b.rec(0x0324, 3, 0, 0, 100, 0, 50, 100)
	b.raw(0x02FA, []byte{5, 0, 0, 0, 0, 0, 0, 0, 0, 0}) // null pen: slot 1
	b.rec(0x012D, 1)
	b.rec(0x0213, 100, 100)
	data := b.bytes(100, 100, 72)
	m, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Ops) != 2 {
		t.Fatalf("%d ops: %+v", len(m.Ops), m.Ops)
	}
	if r := m.Ops[0]; r.Kind != Polygon || len(r.Pts) != 4 || !r.Brush.None {
		t.Errorf("rectangle %+v", r)
	}
	if p := m.Ops[1]; p.Kind != Polygon || len(p.Pts) != 3 || p.Brush.None || p.Brush.Color.R != 255 || !near(p.Pts[2].X, 0.5) {
		t.Errorf("triangle %+v", p)
	}
}

// Not metafiles, and truncated ones, are refused or read as far as they
// go, never past their end.
func TestBadInput(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("not a picture"), {0xD7, 0xCD, 0xC6, 0x9A, 1, 2}} {
		if _, err := Parse(data); err == nil {
			t.Errorf("% x read as a metafile", data)
		}
	}
	var b builder
	b.font(-200, 400, false, 0, "Arial").rec(0x012D, 0).text(0, 0, "cut")
	full := b.bytes(100, 100, 72)
	for n := len(full) - 1; n > 22+18; n-- {
		if _, err := Parse(full[:n]); err != nil {
			t.Fatalf("cut to %d bytes: %v", n, err)
		}
	}
}

func FuzzParse(f *testing.F) {
	var b builder
	b.font(-200, 400, true, 2, "Symbol").rec(0x012D, 0).text(10, 10, "abc").rec(0x0324, 2, 0, 0, 5, 5).rec(0x0538, 1, 2, 0, 0, 3, 3)
	f.Add(b.bytes(100, 100, 72))
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := Parse(data)
		if err != nil {
			return
		}
		if len(m.Ops) > maxOps {
			t.Fatalf("%d ops", len(m.Ops))
		}
	})
}
