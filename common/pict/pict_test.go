package pict

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"officelite/common/wmf"
)

// builder writes a version 2 picture opcode by opcode.
type builder struct{ ops bytes.Buffer }

// op adds an opcode and its data, padded so the next opcode starts on an
// even offset.
func (b *builder) op(code uint16, data ...any) *builder {
	binary.Write(&b.ops, binary.BigEndian, code)
	for _, d := range data {
		binary.Write(&b.ops, binary.BigEndian, d)
	}
	if b.ops.Len()%2 == 1 {
		b.ops.WriteByte(0)
	}
	return b
}

// str is a Pascal string: a count byte and the bytes.
func str(s string) []byte { return append([]byte{byte(len(s))}, s...) }

// bytes returns the picture: the 512-byte file header when file is set,
// size, a 100 × 50 point frame, the version opcode, an extended header
// with the drawing at 4× (a 400 × 200 source rectangle), the opcodes and
// OpEndPic.
func (b *builder) bytes(file bool) []byte {
	var out bytes.Buffer
	if file {
		out.Write(make([]byte, 512))
	}
	w := func(v ...any) {
		for _, x := range v {
			binary.Write(&out, binary.BigEndian, x)
		}
	}
	w(uint16(0), int16(0), int16(0), int16(50), int16(100)) // size (unused), frame t l b r
	w(uint16(0x0011), uint16(0x02FF))
	w(uint16(0x0C00), int16(-2), uint16(0), uint32(288<<16), uint32(288<<16),
		int16(0), int16(0), int16(200), int16(400), uint32(0))
	out.Write(b.ops.Bytes())
	w(uint16(0x00FF))
	return out.Bytes()
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// An equation as Word for Mac writes one: fonts by number, text placed
// by LongText then moved by DHText and DHDVText, a fraction bar drawn
// with a 4-unit pen, comments that are skipped.
func TestEquation(t *testing.T) {
	var b builder
	b.op(0x00A1, uint16(100), uint16(4), uint32(0)) // LongComment
	b.op(0x002C, uint16(8), uint16(20), str("Times"))
	b.op(0x002C, uint16(9), uint16(23), str("Symbol"))
	b.op(0x0003, uint16(20))                                     // TxFont Times
	b.op(0x000D, uint16(48))                                     // TxSize 48 units = 12 pt
	b.op(0x0004, byte(2))                                        // TxFace italic
	b.op(0x0028, int16(80), int16(40), str("ab"))                // LongText at h 40, v 80
	b.op(0x0003, uint16(23))                                     // TxFont Symbol
	b.op(0x0004, byte(0))                                        // plain
	b.op(0x0029, byte(60), str("="))                             // DHText: 60 right
	b.op(0x002B, byte(20), byte(40), str("\xe5"))                // DHDVText (Symbol's sigma code)
	b.op(0x00A1, uint16(192), uint16(3), []byte("x y"))          // PostScript for printers
	b.op(0x001A, uint16(0xFFFF), uint16(0), uint16(0))           // RGBFgCol red
	b.op(0x0007, int16(4), int16(4))                             // PnSize 4 × 4
	b.op(0x0022, int16(100), int16(40), int8(120), int8(0))      // ShortLine: a bar
	b.op(0x0023, int8(0), int8(40))                              // ShortLineFrom: down
	b.op(0x0021, int16(180), int16(40))                          // LineFrom
	b.op(0x0020, int16(10), int16(10), int16(30), int16(30))     // Line
	b.op(0x0031, int16(150), int16(300), int16(160), int16(380)) // paintRect
	m, err := Parse(b.bytes(true))
	if err != nil {
		t.Fatal(err)
	}
	if m.Width != 100 || m.Height != 50 || m.Partial {
		t.Errorf("size %v × %v, partial %v", m.Width, m.Height, m.Partial)
	}
	if len(m.Ops) != 8 {
		t.Fatalf("%d ops: %+v", len(m.Ops), m.Ops)
	}
	ab, eq, sigma := m.Ops[0], m.Ops[1], m.Ops[2]
	if ab.Kind != wmf.Text || ab.Text != "ab" || ab.Font.Face != "Times New Roman" || !ab.Font.Italic || ab.Font.Symbol ||
		!near(ab.At.X, 0.1) || !near(ab.At.Y, 0.4) || !near(ab.Font.Size, 0.24) || ab.Align != wmf.AlignBaseline {
		t.Errorf("ab: %+v", ab)
	}
	if eq.Text != "" || !eq.Font.Symbol || eq.Font.Italic || !near(eq.At.X, 0.25) || !near(eq.At.Y, 0.4) {
		t.Errorf("=: %+v", eq)
	}
	if sigma.Text != "" || !near(sigma.At.X, 0.3) || !near(sigma.At.Y, 0.6) {
		t.Errorf("sigma: %+v", sigma)
	}
	// The bar: a horizontal line from h 40 to 160 at v 100, drawn along
	// the middle of the pen (v 102), as long as the pen covers, 4 thick.
	bar := m.Ops[3]
	if bar.Kind != wmf.Polyline || len(bar.Pts) != 2 || !near(bar.Pts[0].X, 0.1) || !near(bar.Pts[1].X, 164.0/400) ||
		!near(bar.Pts[0].Y, 102.0/200) || !near(bar.Pen.Width, 4.0/400) || bar.Pen.Color.R != 255 || bar.Pen.Color.G != 0 {
		t.Errorf("bar: %+v", bar)
	}
	// ShortLineFrom and LineFrom start at the pen's last point.
	down, from := m.Ops[4], m.Ops[5]
	if !near(down.Pts[0].X, 162.0/400) || !near(down.Pts[1].Y, 142.0/200) || !near(from.Pts[0].Y, 142.0/200) ||
		!near(from.Pts[1].Y, 182.0/200) {
		t.Errorf("lines from the pen: %+v, %+v", down, from)
	}
	if r := m.Ops[7]; r.Kind != wmf.Polygon || r.Brush.None || len(r.Pts) != 4 || !near(r.Pts[0].X, 0.75) || !near(r.Pts[2].Y, 0.8) {
		t.Errorf("paintRect: %+v", r)
	}
	// The same picture without the file header reads the same.
	if m2, err := Parse(b.bytes(false)); err != nil || len(m2.Ops) != len(m.Ops) {
		t.Errorf("without the 512-byte header: %v, %d ops", err, len(m2.Ops))
	}
}

// A bitmap stops reading and marks the picture Partial, so that a caller
// with a bitmap of the same image uses that instead.
func TestPartial(t *testing.T) {
	var b builder
	b.op(0x0028, int16(80), int16(40), str("x")).op(0x0098, uint16(0)) // PackBitsRect
	m, err := Parse(b.bytes(false))
	if err != nil || !m.Partial || len(m.Ops) != 1 {
		t.Errorf("got %+v, %v", m, err)
	}
	if !Drawable(b.bytes(false)) {
		t.Error("a picture with text in it is not Drawable")
	}
}

func TestBadInput(t *testing.T) {
	for _, d := range [][]byte{nil, []byte("PICT"), make([]byte, 600),
		{0, 0, 0, 0, 0, 0, 0, 10, 0, 10, 0x11, 0x01, 0xFF}, // version 1
	} {
		if IsPICT(d) {
			t.Errorf("%q taken for a picture", d)
		}
		if _, err := Parse(d); err == nil {
			t.Errorf("%q read", d)
		}
	}
	// Truncated in the middle of an opcode: what was read is kept.
	var b builder
	b.op(0x0028, int16(80), int16(40), str("abc"))
	data := b.bytes(false)
	cut := data[:len(data)-4]
	m, err := Parse(cut)
	if err != nil || !m.Partial {
		t.Errorf("truncated: %+v, %v", m, err)
	}
}

// Lengths read from a damaged file must not decide how much is
// allocated: the first fuzz run allocated each claimed length (up to
// 4 GB per worker) and ran the machine out of memory.
func TestHugeLengths(t *testing.T) {
	var inputs [][]byte
	for _, op := range []func(b *builder){
		func(b *builder) { b.op(0x00D6, uint32(0xD6D6D6D6)) },        // reserved, u32 length
		func(b *builder) { b.op(0x8100, uint32(0xFFFFFFFF)) },        // reserved, u32 length
		func(b *builder) { b.op(0x00A1, uint16(1), uint16(0xFFFF)) }, // LongComment
		func(b *builder) { b.op(0x002C, uint16(0xFFFF)) },            // fontName
		func(b *builder) { b.op(0x0001, uint16(0xFFFF)) },            // clip region
		func(b *builder) { b.op(0x0070, uint16(0xFFFF)) },            // frame Poly
	} {
		var b builder
		op(&b)
		d := b.bytes(false)
		inputs = append(inputs, d[:len(d)-2]) // no OpEndPic: the length runs off the end
	}
	// The fuzzer's crashers from that run.
	files, _ := filepath.Glob("testdata/fuzz/FuzzParse/*")
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if b, err := unquoteCorpus(data); err == nil {
			inputs = append(inputs, b)
		}
	}
	for i, d := range inputs {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		m, err := Parse(d)
		runtime.ReadMemStats(&after)
		if got := after.TotalAlloc - before.TotalAlloc; got > 1<<20 {
			t.Errorf("input %d: %d bytes allocated", i, got)
		}
		if err == nil && !m.Partial {
			t.Errorf("input %d: read whole", i)
		}
	}
	if len(inputs) < 6+2 {
		t.Errorf("%d inputs: the fuzz crashers were not found", len(inputs))
	}
}

// unquoteCorpus reads a "go test fuzz v1" file holding one []byte.
func unquoteCorpus(data []byte) ([]byte, error) {
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) != 2 {
		return nil, os.ErrInvalid
	}
	v := bytes.TrimSuffix(bytes.TrimPrefix(lines[1], []byte("[]byte(")), []byte(")"))
	s, err := strconv.Unquote(string(v))
	return []byte(s), err
}

func FuzzParse(f *testing.F) {
	var b builder
	b.op(0x002C, uint16(8), uint16(20), str("Times")).op(0x0003, uint16(20)).op(0x0028, int16(80), int16(40), str("ab")).
		op(0x0070, uint16(18), int16(0), int16(0), int16(10), int16(10), int16(1), int16(2), int16(3), int16(4))
	f.Add(b.bytes(true))
	f.Add(b.bytes(false))
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := Parse(data)
		if err == nil && len(m.Ops) > maxOps {
			t.Fatal("too many ops")
		}
	})
}
