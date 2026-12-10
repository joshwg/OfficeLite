package docxfile

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	"officelite/word/model"
)

// objectDocx is a package with two embedded equations in one paragraph,
// one whose picture of itself is a PNG and one whose picture is a WMF,
// and a symbol-font character between them. The equations are lowered
// 6 pt (w:position), as Equation Editor lowers its objects.
func objectDocx(t *testing.T) []byte {
	t.Helper()
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	object := func(shape, pict, ole string) string {
		return `<w:r><w:rPr><w:position w:val="-12"/></w:rPr><w:object w:dxaOrig="1380" w:dyaOrig="620"><v:shape id="` + shape + `" style="width:68.8pt;height:31.2pt" o:ole="">` +
			`<v:imagedata r:id="` + pict + `" o:title=""/></v:shape>` +
			`<o:OLEObject Type="Embed" ProgID="Equation.3" ShapeID="` + shape + `" DrawAspect="Content" ObjectID="_1" r:id="` + ole + `"/></w:object></w:r>`
	}
	files := map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="png" ContentType="image/png"/><Default Extension="wmf" ContentType="image/x-wmf"/><Default Extension="bin" ContentType="application/vnd.openxmlformats-officedocument.oleObject"/>` +
			`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/_rels/document.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId9" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/>` +
			`<Relationship Id="rId10" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/oleObject" Target="embeddings/eq1.bin"/>` +
			`<Relationship Id="rId11" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image2.wmf"/>` +
			`<Relationship Id="rId12" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/oleObject" Target="embeddings/eq2.bin"/></Relationships>`,
		"word/document.xml": `<w:document xmlns:w="` + nsW + `" xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office" ` +
			`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><w:body><w:p><w:r><w:t>E</w:t></w:r>` +
			object("_x0000_i1025", "rId9", "rId10") +
			`<w:r><w:sym w:font="Symbol" w:char="F06D"/></w:r>` +
			object("_x0000_i1026", "rId11", "rId12") + `</w:p></w:body></w:document>`,
		"word/media/image1.png":   pic.String(),
		"word/media/image2.wmf":   "\xd7\xcd\xc6\x9a not a picture WordLite draws",
		"word/embeddings/eq1.bin": "the first equation",
		"word/embeddings/eq2.bin": "the second equation",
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

// TestObjectPreview checks that an embedded object shows the picture it
// carries of itself, at the size of its shape, without becoming a picture
// that can be edited; that one whose picture can't be drawn is a named
// placeholder; that a symbol-font character is marked as one; and that
// saving keeps the objects themselves.
func TestObjectPreview(t *testing.T) {
	doc, err := Read(objectDocx(t))
	if err != nil {
		t.Fatal(err)
	}
	p := doc.Body[0].(*model.Paragraph)
	if len(p.Runs) != 4 {
		t.Fatalf("%d runs: %+v", len(p.Runs), p.Runs)
	}
	shown, sym, placeholder := p.Runs[1], p.Runs[2], p.Runs[3]
	if o := shown.Opaque; o == nil || o.Picture == nil || !o.Preview || o.Width < 68 || o.Width > 69 || o.Height < 31 || o.Height > 32 {
		t.Errorf("the equation with a PNG: %+v", shown.Opaque)
	}
	if o := placeholder.Opaque; o == nil || o.Picture != nil || o.Preview || placeholder.Text != "[equation]" || o.Width < 68 {
		t.Errorf("the equation with a WMF: %q %+v", placeholder.Text, placeholder.Opaque)
	}
	if shown.Props.Position != -6 || placeholder.Props.Position != -6 {
		t.Errorf("equations lowered %v and %v pt, want -6", shown.Props.Position, placeholder.Props.Position)
	}
	if o := sym.Opaque; o == nil || !o.Symbol || sym.Text != "" || sym.Props.Font != "Symbol" {
		t.Errorf("the symbol: %q font %q %+v", sym.Text, sym.Props.Font, sym.Opaque)
	}
	// Not a picture to the editor: sizing or cropping it would write a
	// plain picture in the object's place.
	ed := model.NewEditor(doc)
	if ed.PictureAt(model.Pos{Off: 1}) != nil || ed.PictureObjAt(model.Pos{Off: 1}) != nil {
		t.Error("the equation's picture can be edited as a picture")
	}
	// Saved as it was read: the object, its picture and its data.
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
	body := parts["word/document.xml"]
	if strings.Count(body, `ProgID="Equation.3"`) != 2 || strings.Count(body, "<v:imagedata") != 2 || !strings.Contains(body, `w:char="F06D"`) ||
		strings.Count(body, `<w:position w:val="-12"/>`) != 2 {
		t.Errorf("saved document.xml lost an object or the symbol:\n%s", body)
	}
	kept := 0
	for name, data := range parts {
		if strings.HasPrefix(name, "word/embeddings/") && strings.Contains(data, "equation") {
			kept++
		}
	}
	if kept != 2 {
		t.Errorf("%d of 2 embedded objects saved; parts: %v", kept, len(parts))
	}
}

// A custom footnote mark that is a symbol character (the IEEE template's
// Symbol-font space, so the note has no visible mark) stays that
// character: the reference shows nothing rather than a "*", and saving
// writes the reference and the character as they were.
func TestSymbolNoteMark(t *testing.T) {
	doc, err := Read(bodyDocx(t, `<w:p><w:r><w:footnoteReference w:customMarkFollows="1" w:id="1"/><w:sym w:font="Symbol" w:char="F020"/></w:r>`+
		`<w:r><w:t>Abstract</w:t></w:r></w:p>`))
	if err != nil {
		t.Fatal(err)
	}
	doc.NumberNotes()
	p := doc.Body[0].(*model.Paragraph)
	if len(p.Runs) != 3 {
		t.Fatalf("%d runs: %+v", len(p.Runs), p.Runs)
	}
	ref, sym := p.Runs[0], p.Runs[1]
	if o := ref.Opaque; o == nil || o.Note == nil || !o.Note.MarkFollows || o.Note.Mark != "" || ref.Text != "" {
		t.Errorf("reference %q %+v", ref.Text, ref.Opaque)
	}
	if o := sym.Opaque; o == nil || !o.Symbol {
		t.Errorf("the mark's symbol was not kept: %+v", sym)
	}
	saved := model.New("x") // the test package is too bare to be saved over
	saved.Body = doc.Body
	body := partsOf(t, write(t, saved))["word/document.xml"]
	if !strings.Contains(body, `w:customMarkFollows="1"/>`) || !strings.Contains(body, `w:char="F020"`) || strings.Contains(body, ">*<") {
		t.Errorf("saved document.xml:\n%s", body)
	}
}
