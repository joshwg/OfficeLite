package docxfile

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"strings"
	"testing"

	"officelite/word/model"
)

// testPICT is a QuickDraw picture as Word for Mac stores beside an
// equation's bitmap: a 40 × 20 point frame and the text "x". With
// bitmap set it also holds a pixel map, which package pict does not draw.
func testPICT(bitmap bool) []byte {
	var b bytes.Buffer
	w := func(v ...any) {
		for _, x := range v {
			binary.Write(&b, binary.BigEndian, x)
		}
	}
	w(uint16(0), int16(0), int16(0), int16(20), int16(40)) // size (unused), frame t l b r
	w(uint16(0x0011), uint16(0x02FF))                      // version 2
	w(uint16(0x0C00), int16(-2), uint16(0), uint32(72<<16), uint32(72<<16), int16(0), int16(0), int16(20), int16(40), uint32(0))
	w(uint16(0x0028), int16(15), int16(5), uint8(1), uint8('x')) // LongText at (5, 15)
	if bitmap {
		w(uint16(0x0098)) // PackBitsRect: the reader stops here
	}
	w(uint16(0x00FF))
	return b.Bytes()
}

// pictDocx is a package with Word for Mac's pictures: an equation whose
// v:imagedata names a PNG (r:id) and a PICT of it (r:pict), one whose
// PICT holds a bitmap, and a plain VML picture with only a PICT.
func pictDocx(t *testing.T) []byte {
	t.Helper()
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	object := func(n, id, pict string) string {
		return `<w:r><w:object w:dxaOrig="800" w:dyaOrig="400"><v:shape id="_x0000_i10` + n + `" style="width:40pt;height:20pt" o:ole="">` +
			`<v:imagedata r:id="` + id + `" r:pict="` + pict + `" o:title=""/></v:shape>` +
			`<o:OLEObject Type="Embed" ProgID="Equation.3" ShapeID="_x0000_i10` + n + `" DrawAspect="Content" ObjectID="_` + n + `" r:id="rId20"/></w:object></w:r>`
	}
	rel := func(id, typ, target string) string {
		return `<Relationship Id="` + id + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/` + typ + `" Target="` + target + `"/>`
	}
	files := map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="png" ContentType="image/png"/><Default Extension="pict" ContentType="image/pict"/><Default Extension="bin" ContentType="application/vnd.openxmlformats-officedocument.oleObject"/>` +
			`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/_rels/document.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			rel("rId9", "image", "media/image1.png") + rel("rId10", "image", "media/image2.pict") +
			rel("rId11", "image", "media/image3.pict") + rel("rId20", "oleObject", "embeddings/eq.bin") + `</Relationships>`,
		"word/document.xml": `<w:document xmlns:w="` + nsW + `" xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office" ` +
			`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><w:body><w:p>` +
			object("25", "rId9", "rId10") + object("26", "rId9", "rId11") +
			`<w:r><w:pict><v:shape id="_x0000_i1027" style="width:40pt;height:20pt"><v:imagedata r:pict="rId10" o:title=""/></v:shape></w:pict></w:r>` +
			`</w:p></w:body></w:document>`,
		"word/media/image1.png":  pic.String(),
		"word/media/image2.pict": string(testPICT(false)),
		"word/media/image3.pict": string(testPICT(true)),
		"word/embeddings/eq.bin": "the equation",
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestPICTBeside checks that a PICT beside an equation's bitmap becomes
// the picture's Vector (shown, never saved: the bitmap stays the picture),
// that a PICT with a bitmap in it is not used, that a picture with only a
// PICT is that PICT, and that saving keeps every part.
func TestPICTBeside(t *testing.T) {
	doc, err := Read(pictDocx(t))
	if err != nil {
		t.Fatal(err)
	}
	p := doc.Body[0].(*model.Paragraph)
	if len(p.Runs) != 3 {
		t.Fatalf("%d runs: %+v", len(p.Runs), p.Runs)
	}
	whole, partial, plain := p.Runs[0].Opaque, p.Runs[1].Opaque, p.Runs[2].Opaque
	if whole == nil || whole.Picture == nil || !whole.Preview || whole.Picture.Ext != "png" || !bytes.Equal(whole.Picture.Vector, testPICT(false)) {
		t.Errorf("equation with a whole PICT: %+v", whole)
	}
	if partial == nil || partial.Picture == nil || partial.Picture.Ext != "png" || partial.Picture.Vector != nil {
		t.Errorf("equation with a PICT holding a bitmap: %+v", partial)
	}
	if plain == nil || plain.Picture == nil || plain.Picture.Ext != "pict" || plain.Picture.Vector != nil || p.Runs[2].Text != "[picture]" {
		t.Errorf("picture with only a PICT: %q %+v", p.Runs[2].Text, plain)
	}
	var out bytes.Buffer
	if err := Write(doc, &out); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range zr.File {
		parts[f.Name] = string(readZipFile(t, f))
	}
	if body := parts["word/document.xml"]; strings.Count(body, `r:pict=`) != 3 {
		t.Errorf("saved document.xml lost an r:pict:\n%s", body)
	}
	n := 0
	for name := range parts {
		if strings.HasSuffix(name, ".pict") {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d of 2 PICT parts saved", n)
	}
}
