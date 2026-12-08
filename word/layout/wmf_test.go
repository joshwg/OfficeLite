package layout

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"strings"
	"testing"

	"officelite/common/pdf"
	"officelite/word/model"
)

// equationWMF is a metafile like Equation Editor's: a 200 × 100 logical
// box, text aligned on its baseline, an italic "x" at (20, 80) 50 units
// tall and a Symbol-font "p" (π) after it.
func equationWMF() []byte {
	var recs bytes.Buffer
	le := binary.LittleEndian
	rec := func(fn uint16, params []byte) {
		if len(params)%2 == 1 {
			params = append(params, 0)
		}
		binary.Write(&recs, le, uint32(3+len(params)/2))
		binary.Write(&recs, le, fn)
		recs.Write(params)
	}
	words := func(ws ...int16) []byte {
		var b bytes.Buffer
		binary.Write(&b, le, ws)
		return b.Bytes()
	}
	font := func(italic bool, charset byte, face string) []byte {
		p := make([]byte, 18)
		le.PutUint16(p, uint16(0xFFCE)) // -50: a 50-unit em
		le.PutUint16(p[8:], 400)
		if italic {
			p[10] = 1
		}
		p[13] = charset
		return append(append(p, face...), 0)
	}
	text := func(x, y int16, s string) []byte {
		return append(words(y, x, int16(len(s)), 0), s...)
	}
	rec(0x012E, words(24))
	rec(0x02FB, font(true, 0, "Times New Roman"))
	rec(0x012D, words(0))
	rec(0x0A32, text(20, 80, "x"))
	rec(0x02FB, font(false, 2, "Symbol"))
	rec(0x012D, words(1))
	rec(0x0A32, text(100, 80, "p"))
	rec(0x0000, nil)
	var out bytes.Buffer
	binary.Write(&out, le, uint32(0x9AC6CDD7))
	binary.Write(&out, le, []int16{0, 0, 0, 200, 100, 1440, 0, 0, 0}) // handle, box, units per inch, reserved, checksum
	binary.Write(&out, le, []uint16{1, 9, 0x0300})
	binary.Write(&out, le, uint32(9+recs.Len()/2))
	binary.Write(&out, le, []uint16{4, 0, 0, 0})
	out.Write(recs.Bytes())
	return out.Bytes()
}

// A metafile picture is played into the box it is shown in: its text at
// the places and sizes the file gives, scaled to the box, a symbol-font
// character as the Unicode character it stands for.
func TestMetafilePicture(t *testing.T) {
	pic := &model.Picture{Data: equationWMF(), Ext: "wmf"}
	d := docOf(&model.Paragraph{Runs: []model.Run{{Kind: model.RunOpaque, Text: "[equation]", Opaque: &model.Opaque{Width: 60, Height: 30, Picture: pic, Preview: true}}}})
	e := layoutDoc(d)
	m := e.metafile(pic)
	if m == nil {
		t.Fatal("not read as a metafile")
	}
	type run struct {
		s       string
		x, base float64
		size    float64
		italic  bool
	}
	var got []run
	r := Rect{100, 200, 160, 230}
	e.playMeta(m, r, metaSurface{
		line: func([]pt, float64, color.NRGBA, bool) {},
		fill: func([]pt, color.NRGBA) {},
		text: func(st *TextStyle, s string, x, base float64) {
			got = append(got, run{s, x, base, st.Size, st.Font.Style != 0})
		},
	})
	if len(got) != 2 {
		t.Fatalf("text runs %+v", got)
	}
	x, pi := got[0], got[1]
	if x.s != "x" || !near(x.x, 106) || !near(x.base, 224) || !near(x.size, 15) || !x.italic {
		t.Errorf("x drawn as %+v; want at 106, 224, 15 pt, italic", x)
	}
	if pi.s != "π" || !near(pi.x, 130) || pi.italic {
		t.Errorf("Symbol p drawn as %+v; want π at 130", pi)
	}
}

// In PDF export a metafile picture is text and lines in the page, not an
// image: its italic text uses an italic font.
func TestMetafilePDF(t *testing.T) {
	pic := &model.Picture{Data: equationWMF(), Ext: "wmf"}
	e := layoutDoc(docOf(&model.Paragraph{Runs: []model.Run{{Kind: model.RunOpaque, Text: "[equation]", Opaque: &model.Opaque{Width: 60, Height: 30, Picture: pic, Preview: true}}}}))
	d := pdf.New()
	d.NoCompress = true
	e.ExportPDF(d)
	var out bytes.Buffer
	if err := d.Write(&out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if strings.Contains(s, "/Subtype /Image") || !strings.Contains(s, " TJ") || !strings.Contains(s, "Italic") {
		t.Errorf("PDF of a metafile picture: image %v, text %v, italic %v",
			strings.Contains(s, "/Subtype /Image"), strings.Contains(s, " TJ"), strings.Contains(s, "Italic"))
	}
}
