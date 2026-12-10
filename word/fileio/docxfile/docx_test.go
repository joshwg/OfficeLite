package docxfile

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"officelite/word/model"
)

func readFile(t *testing.T, name string) (*model.Document, []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Skip(err)
	}
	doc, err := Read(data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return doc, data
}

func write(t *testing.T, doc *model.Document) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(doc, &buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func paras(doc *model.Document) []*model.Paragraph {
	var out []*model.Paragraph
	doc.Paragraphs(func(p *model.Paragraph) bool { out = append(out, p); return true })
	return out
}

func TestReadPyDocx(t *testing.T) {
	doc, _ := readFile(t, "pydocx.docx")
	ps := paras(doc)
	var texts []string
	for _, p := range ps {
		texts = append(texts, p.Text())
	}
	all := strings.Join(texts, "|")
	for _, want := range []string{"Fixture Title", "Heading One", "Plain bold and italic red big Arial\ttabbed  two spaces", "r0c0", "before break\fafter break"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in %q", want, all)
		}
	}
	if ps[0].Style != "Title" || ps[1].Style != "Heading1" {
		t.Errorf("styles %q %q", ps[0].Style, ps[1].Style)
	}
	p := ps[2]
	if p.Runs[1].Text != "bold" || p.Runs[1].Props.Bold != model.On {
		t.Errorf("bold run %+v", p.Runs[1])
	}
	if r := p.Runs[3]; r.Props.Italic != model.On || r.Props.Color != "FF0000" {
		t.Errorf("italic run %+v", r)
	}
	if r := p.Runs[5]; r.Props.Size != 16 || r.Props.Font != "Arial" {
		t.Errorf("arial run %+v", r)
	}
	if doc.Styles.Find("Heading1") == nil || doc.Styles.Find("ListBullet") == nil {
		t.Error("styles missing")
	}
	// Theme font resolution: python-docx's template uses minorHAnsi = Calibri.
	if doc.Styles.DefaultRun.Font == "" {
		t.Errorf("default font unresolved: %+v", doc.Styles.DefaultRun)
	}
	q := ps[3]
	if q.Props.Align != model.AlignCenter || *q.Props.IndentFirst != -18 || *q.Props.IndentLeft != 36 || *q.Props.SpaceBefore != 6 {
		t.Errorf("quote props %+v", q.Props)
	}
	// list styles reference numbering
	lb := doc.Styles.Find("ListBullet")
	if lb.Para.List == nil || doc.Lists[lb.Para.List.NumID] == nil || doc.Lists[lb.Para.List.NumID].Levels[0].Format != "bullet" {
		t.Errorf("list bullet %+v", lb.Para.List)
	}
	var tbl *model.Table
	var pic *model.Run
	for _, b := range doc.Body {
		if tb, ok := b.(*model.Table); ok {
			tbl = tb
		}
		if p, ok := b.(*model.Paragraph); ok {
			for i := range p.Runs {
				if p.Runs[i].Kind == model.RunOpaque && p.Runs[i].Text == "[picture]" {
					pic = &p.Runs[i]
				}
			}
		}
	}
	if tbl == nil || len(tbl.Rows) != 3 || tbl.Rows[0].Cells[0].Span != 2 || tbl.Rows[1].Cells[2].VMerge != 1 || tbl.Rows[2].Cells[2].VMerge != 2 {
		t.Errorf("table %+v", tbl)
	} else if !tbl.Borders || tbl.Style != "TableGrid" || len(tbl.Columns) != 3 {
		t.Errorf("table props %+v", tbl)
	}
	if pic == nil || pic.Opaque.Width != 72 {
		t.Errorf("picture %+v", pic)
	}
	if doc.Page.Width != 612 || doc.Page.MarginLeft != 90 {
		t.Errorf("page %+v", doc.Page)
	}
}

// equalDocs compares what a docx → docx round trip must keep.
func equalDocs(t *testing.T, name string, a, b *model.Document) {
	t.Helper()
	if !reflect.DeepEqual(a.Styles, b.Styles) {
		for i := range a.Styles.Styles {
			if i >= len(b.Styles.Styles) || !reflect.DeepEqual(a.Styles.Styles[i], b.Styles.Styles[i]) {
				t.Errorf("%s: style %d differs:\n%+v\n%+v", name, i, a.Styles.Styles[i], at(b.Styles.Styles, i))
				break
			}
		}
		if !reflect.DeepEqual(a.Styles.DefaultRun, b.Styles.DefaultRun) || !reflect.DeepEqual(a.Styles.DefaultPara, b.Styles.DefaultPara) {
			t.Errorf("%s: defaults differ:\n%+v %+v\n%+v %+v", name, a.Styles.DefaultRun, a.Styles.DefaultPara, b.Styles.DefaultRun, b.Styles.DefaultPara)
		}
	}
	if !reflect.DeepEqual(a.Lists, b.Lists) {
		t.Errorf("%s: lists differ", name)
	}
	if a.Page != b.Page {
		t.Errorf("%s: page %+v != %+v", name, a.Page, b.Page)
	}
	if len(a.Body) != len(b.Body) {
		t.Errorf("%s: %d blocks != %d", name, len(a.Body), len(b.Body))
	}
	for i := range min(len(a.Body), len(b.Body)) {
		if !reflect.DeepEqual(a.Body[i], b.Body[i]) {
			t.Errorf("%s: block %d differs:\n%s\n%s", name, i, dump(a.Body[i]), dump(b.Body[i]))
			return
		}
	}
}

func at[T any](s []T, i int) any {
	if i < len(s) {
		return s[i]
	}
	return nil
}

func dump(b model.Block) string {
	switch b := b.(type) {
	case *model.Paragraph:
		s := fmt.Sprintf("P style=%q props=%+v mark=%+v wrap=%v before=%d\n", b.Style, b.Props, b.Mark, b.Wrap != nil, len(b.Before))
		for _, r := range b.Runs {
			s += fmt.Sprintf("  run %d %q style=%q %+v span=%+v", r.Kind, r.Text, r.Style, r.Props, r.Span)
			if r.Opaque != nil {
				s += fmt.Sprintf(" opaque=%s field=%q", r.Opaque.Data, r.Opaque.Field)
			}
			s += "\n"
		}
		return s
	case *model.Table:
		s := fmt.Sprintf("T %+v\n", *b)
		for _, r := range b.Rows {
			s += fmt.Sprintf(" row h=%v hdr=%v x=%q\n", r.Height, r.Header, r.DocxXML)
			for _, c := range r.Cells {
				s += fmt.Sprintf("  cell span=%d vm=%d w=%v shd=%q va=%d x=%q\n", c.Span, c.VMerge, c.Width, c.Shading, c.VAlign, c.DocxXML)
				for _, cb := range c.Blocks {
					s += "   " + dump(cb)
				}
			}
		}
		return s
	}
	return "?"
}

func zipParts(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		out[f.Name] = readZipFile(t, f)
	}
	return out
}

func readZipFile(t *testing.T, f *zip.File) []byte {
	t.Helper()
	rc, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	b, readErr := io.ReadAll(rc)
	closeErr := rc.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	return b
}

func writeZipFile(t *testing.T, zw *zip.Writer, name string, b []byte) {
	t.Helper()
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(b); err != nil {
		t.Fatal(err)
	}
}

func TestRoundTripFixtures(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.docx")
	files2, _ := filepath.Glob("testdata/*.docm")
	files = append(files, files2...)
	if len(files) == 0 {
		t.Skip("no fixtures")
	}
	for _, f := range files {
		name := filepath.Base(f)
		t.Run(name, func(t *testing.T) {
			a, orig := readFile(t, name)
			out := write(t, a)
			b, err := Read(out)
			if err != nil {
				t.Fatal(err)
			}
			equalDocs(t, name, a, b)
			if dir := os.Getenv("DOCX_OUT"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, "resaved-"+name), out, 0o644); err != nil {
					t.Fatal(err)
				}
				e := mustRead(t, orig)
				editDoc(e)
				if err := os.WriteFile(filepath.Join(dir, "edited-"+name), write(t, e), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			// second save is stable
			out2 := write(t, b)
			p1, p2 := zipParts(t, out), zipParts(t, out2)
			for n := range p1 {
				if !bytes.Equal(p1[n], p2[n]) {
					t.Errorf("part %s changed on second save", n)
				}
			}
			// other parts kept byte for byte
			po := zipParts(t, orig)
			for n, data := range po {
				switch {
				case strings.HasSuffix(n, "document.xml"), strings.HasSuffix(n, "styles.xml"), strings.HasSuffix(n, "numbering.xml"):
					continue
				case strings.Contains(n, "vbaProject"), strings.Contains(n, "vbaData"), n == "[Content_Types].xml", strings.HasSuffix(n, "document.xml.rels"):
					continue
				}
				if !bytes.Equal(p1[n], data) {
					t.Errorf("part %s not preserved", n)
				}
			}
		})
	}
}

// editDoc makes typical editor changes: text, styles, formatting, a new
// hyperlink, a new list item and a deleted paragraph.
func editDoc(d *model.Document) {
	ps := paras(d)
	for _, p := range ps {
		for i := range p.Runs {
			if p.Runs[i].Kind == model.RunText && p.Runs[i].Span == nil {
				p.Runs[i].Text = "Edited " + p.Runs[i].Text
				p.Runs[i].Props.Bold = model.On
				p.Runs[i].Props.Color = "00B050"
				p.Style = "Heading2"
				p.Props.Align = model.AlignCenter
				p.Runs = append(p.Runs, model.Run{Text: "new link", Style: "Hyperlink", Span: &model.Span{Kind: model.SpanLink, URL: "https://example.org/new"}})
				goto done
			}
		}
	}
done:
	d.Lists[999] = &model.List{Levels: []model.ListLevel{{Format: "decimal", Text: "%1)", Start: 1, Indent: 36, Hang: 18}}}
	d.Body = append(d.Body, &model.Paragraph{Props: model.ParaProps{List: &model.ListRef{NumID: 999}}, Runs: []model.Run{{Text: "added item"}}})
	if st := d.Styles.Find("Heading2"); st != nil {
		st.Run.Italic = model.On
	}
	d.Page.MarginLeft = 54
}

func TestNewDocument(t *testing.T) {
	doc := model.New("x")
	doc.Lists[1] = &model.List{Levels: []model.ListLevel{{Format: "bullet", Text: "", Start: 1, Indent: 36, Hang: 18, Font: "Symbol"}}}
	link := &model.Span{Kind: model.SpanLink, URL: "https://example.com/a?b=1&c=2"}
	doc.Body = []model.Block{
		&model.Paragraph{Style: "Heading1", Runs: []model.Run{{Text: "Title <&>"}}},
		&model.Paragraph{Runs: []model.Run{
			{Text: " lead space"}, {Kind: model.RunTab}, {Text: "bold", Props: model.RunProps{Bold: model.On, Size: 14, Color: "FF0000", Highlight: "yellow"}},
			{Kind: model.RunBreak}, {Text: "link", Style: "Hyperlink", Span: link},
			{Kind: model.RunOpaque, Text: "picture", Opaque: &model.Opaque{Format: "doc", Data: []byte{1}}},
			{Kind: model.RunOpaque, Text: "3", Opaque: &model.Opaque{Format: "doc", Field: "PAGE"}},
		}},
		&model.Paragraph{Props: model.ParaProps{List: &model.ListRef{NumID: 1}, Align: model.AlignJustify, SpaceAfter: model.F(0)}, Runs: []model.Run{{Text: "item"}}},
		&model.Table{Borders: true, Rows: []*model.TableRow{{Cells: []*model.TableCell{
			{Blocks: []model.Block{&model.Paragraph{Runs: []model.Run{{Text: "a"}}}}, Shading: "D9D9D9"},
			{Blocks: []model.Block{&model.Paragraph{Runs: []model.Run{{Text: "b"}}}}},
		}}}},
		&model.Paragraph{Runs: []model.Run{{Kind: model.RunPageBreak}, {Text: "end"}}},
	}
	out := write(t, doc)
	if os.Getenv("DOCX_OUT") != "" {
		if err := os.WriteFile(filepath.Join(os.Getenv("DOCX_OUT"), "new.docx"), out, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := Read(out)
	if err != nil {
		t.Fatal(err)
	}
	ps := paras(b)
	got := []string{}
	for _, p := range ps {
		got = append(got, p.Text())
	}
	want := "Title <&>| lead space\tbold\nlink[picture]￼|item|a|b|\fend"
	if strings.Join(got, "|") != want {
		t.Errorf("text %q\nwant %q", strings.Join(got, "|"), want)
	}
	if ps[0].Style != "Heading1" || b.Styles.Find("Heading1").Run.Size != 16 {
		t.Error("heading style lost")
	}
	r := ps[1].Runs[2]
	if r.Props.Bold != model.On || r.Props.Size != 14 || r.Props.Color != "FF0000" || r.Props.Highlight != "yellow" {
		t.Errorf("props %+v", r.Props)
	}
	if l := ps[1].Runs[4]; l.Span == nil || l.Span.URL != link.URL || l.Style != "Hyperlink" {
		t.Errorf("link %+v", l)
	}
	if f := ps[1].Runs[6]; f.Kind != model.RunOpaque || f.Opaque.Field != "PAGE" || f.Text != "3" {
		t.Errorf("field %+v", f)
	}
	if ps[2].Props.List == nil || b.Lists[1] == nil || b.Lists[1].Levels[0].Font != "Symbol" || ps[2].Props.Align != model.AlignJustify {
		t.Errorf("list %+v %+v", ps[2].Props, b.Lists)
	}
	tbl := b.Body[3].(*model.Table)
	if !tbl.Borders || tbl.Rows[0].Cells[0].Shading != "D9D9D9" {
		t.Errorf("table %+v", tbl)
	}
	if len(doc.Warnings) == 0 {
		t.Error("expected a warning for the .doc picture")
	}
	// a re-save of the new file round-trips
	equalDocs(t, "new", b, mustRead(t, write(t, b)))
}

func mustRead(t *testing.T, data []byte) *model.Document {
	t.Helper()
	d, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestEditAndSave(t *testing.T) {
	doc, _ := readFile(t, "pydocx.docx")
	ps := paras(doc)
	ps[2].Runs[0].Text = "Edited "
	ps[2].Runs[1].Props.Bold = model.Off
	ps[2].Runs[3].Props.Color = "00FF00"
	ps[3].Style = "Heading2"
	ps[3].Props.Align = model.AlignRight
	h := doc.Styles.Find("Heading1")
	h.Run.Size = 20
	out := write(t, doc)
	if os.Getenv("DOCX_OUT") != "" {
		if err := os.WriteFile(filepath.Join(os.Getenv("DOCX_OUT"), "edited.docx"), out, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b := mustRead(t, out)
	qs := paras(b)
	if !strings.HasPrefix(qs[2].Text(), "Edited bold") || qs[2].Runs[1].Props.Bold != model.Off || qs[2].Runs[3].Props.Color != "00FF00" || qs[2].Runs[3].Props.Italic != model.On {
		t.Errorf("edit lost: %s", dump(qs[2]))
	}
	if qs[3].Style != "Heading2" || qs[3].Props.Align != model.AlignRight {
		t.Errorf("para edit lost: %s", dump(qs[3]))
	}
	if b.Styles.Find("Heading1").Run.Size != 20 {
		t.Error("style edit lost")
	}
	// media kept
	parts := zipParts(t, out)
	found := false
	for n := range parts {
		if strings.HasPrefix(n, "word/media/") {
			found = true
		}
	}
	if !found {
		t.Error("media part dropped")
	}
}

func TestMacrosDropped(t *testing.T) {
	_, data := readFile(t, "pydocx.docx")
	// Turn the fixture into a .docm with a fake vbaProject.
	zr, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		b := readZipFile(t, f)
		switch f.Name {
		case "[Content_Types].xml":
			s := strings.Replace(string(b), ctMain, "application/vnd.ms-word.document.macroEnabled.main+xml", 1)
			s = strings.Replace(s, "<Default ", `<Default Extension="bin" ContentType="application/vnd.ms-office.vbaProject"/><Default `, 1)
			b = []byte(s)
		case "word/_rels/document.xml.rels":
			b = []byte(strings.Replace(string(b), "</Relationships>", `<Relationship Id="rIdVba" Type="http://schemas.microsoft.com/office/2006/relationships/vbaProject" Target="vbaProject.bin"/></Relationships>`, 1))
		}
		writeZipFile(t, zw, f.Name, b)
	}
	writeZipFile(t, zw, "word/vbaProject.bin", []byte("macro"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	doc, err := Read(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(doc.Warnings, "\n"), "macros") {
		t.Errorf("no macro warning: %v", doc.Warnings)
	}
	out := write(t, doc)
	parts := zipParts(t, out)
	if _, ok := parts["word/vbaProject.bin"]; ok {
		t.Error("vbaProject kept")
	}
	if s := string(parts["[Content_Types].xml"]); strings.Contains(s, "macroEnabled") || strings.Contains(s, "vbaProject") {
		t.Errorf("content types: %s", s)
	}
	if strings.Contains(string(parts["word/_rels/document.xml.rels"]), "vbaProject") {
		t.Error("vba rel kept")
	}
	if !strings.Contains(strings.Join(doc.Warnings, "\n"), "Macros were removed") {
		t.Error("no removal warning")
	}
}

func TestWithDecls(t *testing.T) {
	ns := map[string]string{"w": nsW, "foo": "urn:foo", "w14": "http://schemas.microsoft.com/office/word/2010/wordml"}
	got := string(withDecls([]byte(`<w:r><foo:x w14:a="1"/></w:r>`), ns))
	if got != `<w:r xmlns:foo="urn:foo"><foo:x w14:a="1"/></w:r>` {
		t.Error(got)
	}
}

// TestBordersRoundTrip checks that paragraph and cell borders are written.
func TestBordersRoundTrip(t *testing.T) {
	p := &model.Paragraph{Runs: []model.Run{{Text: "boxed"}}}
	p.Props.Borders[model.EdgeTop] = &model.Border{Width: 1.5, Color: "FF0000", Space: 4}
	p.Props.Borders[model.EdgeBottom] = &model.Border{} // explicitly none
	cell := &model.TableCell{Blocks: []model.Block{&model.Paragraph{Runs: []model.Run{{Text: "c"}}}}}
	cell.Borders[model.EdgeLeft] = &model.Border{Width: 2, Color: "0000FF"}
	tbl := &model.Table{Columns: []float64{100}, Rows: []*model.TableRow{{Cells: []*model.TableCell{cell}}}}
	doc := model.New("t")
	doc.Body = []model.Block{p, tbl}
	back, err := Read(write(t, doc))
	if err != nil {
		t.Fatal(err)
	}
	bp := back.Body[0].(*model.Paragraph)
	if top := bp.Props.Borders[model.EdgeTop]; top == nil || *top != *p.Props.Borders[model.EdgeTop] {
		t.Errorf("top border = %+v", top)
	}
	if bot := bp.Props.Borders[model.EdgeBottom]; bot == nil || bot.Width != 0 {
		t.Errorf("bottom border = %+v, want an explicit none", bot)
	}
	bc := back.Body[1].(*model.Table).Rows[0].Cells[0]
	if left := bc.Borders[model.EdgeLeft]; left == nil || *left != *cell.Borders[model.EdgeLeft] {
		t.Errorf("cell left border = %+v", left)
	}
}

// TestSplitFieldRun checks that a whole complex field written in a single
// <w:r> is split into one run per field part.
func TestSplitFieldRun(t *testing.T) {
	rn := parseFragment(`<w:r><w:rPr><w:b/></w:rPr><w:fldChar w:fldCharType="begin"/><w:instrText xml:space="preserve"> PAGE </w:instrText>` +
		`<w:fldChar w:fldCharType="separate"/><w:t>7</w:t><w:fldChar w:fldCharType="end"/></w:r>`)[0]
	parts := splitFieldRun(rn)
	if len(parts) != 5 {
		t.Fatalf("%d parts, want 5", len(parts))
	}
	for i, part := range parts {
		if part.child("w:rPr") == nil {
			t.Errorf("part %d lost the run properties", i)
		}
	}
	if parts[1].child("w:instrText") == nil || parts[3].child("w:t") == nil {
		t.Errorf("parts out of order")
	}
	plain := parseFragment(`<w:r><w:t>a</w:t><w:t>b</w:t></w:r>`)[0]
	if got := splitFieldRun(plain); len(got) != 1 || got[0] != plain {
		t.Errorf("a run without field parts was split")
	}
}

// TestColumnBreakRoundTrip writes a column break as <w:br w:type="column"/>
// and reads it back as one.
func TestColumnBreakRoundTrip(t *testing.T) {
	doc := model.New("x")
	doc.Columns = model.Columns{Count: 2, Space: 36}
	doc.Body = []model.Block{&model.Paragraph{Runs: []model.Run{{Text: "left"}, {Kind: model.RunColumnBreak}, {Text: "right"}}}}
	out := write(t, doc)
	b, err := Read(out)
	if err != nil {
		t.Fatal(err)
	}
	p := paras(b)[0]
	if p.Text() != "left\x0eright" || p.Runs[1].Kind != model.RunColumnBreak {
		t.Errorf("text %q, runs %+v", p.Text(), p.Runs)
	}
	if b.Columns.N() != 2 {
		t.Errorf("columns %+v", b.Columns)
	}
}

// A paragraph frame (w:framePr) set in WordLite is written and read back
// with every setting it gives, and only those.
func TestFrameRoundTrip(t *testing.T) {
	f := &model.Frame{Set: model.FrameW | model.FrameHSpace | model.FrameWrap | model.FrameHAnchor | model.FrameXAlign | model.FrameY | model.FrameDropCap | model.FrameLines,
		W: 468, HSpace: 9.35, Wrap: "notBeside", HAnchor: "page", XAlign: "center", Y: 0.05, DropCap: "none", Lines: 2}
	doc := model.New("x")
	p := &model.Paragraph{Runs: []model.Run{{Text: "Title"}}}
	p.Props.Frame = f
	doc.Body = []model.Block{p, &model.Paragraph{Runs: []model.Run{{Text: "text"}}}}
	b, err := Read(write(t, doc))
	if err != nil {
		t.Fatal(err)
	}
	ps := paras(b)
	if got := ps[0].Props.Frame; got == nil || *got != *f {
		t.Errorf("frame after a save:\n got %+v\nwant %+v", got, f)
	}
	if ps[1].Props.Frame != nil {
		t.Errorf("unframed paragraph read with frame %+v", ps[1].Props.Frame)
	}
}

// A run raised or lowered (Font > Advanced > Position) keeps its position
// through a save: written as w:position in half-points, also when it was
// set in WordLite rather than read from a file.
func TestPositionRoundTrip(t *testing.T) {
	doc := model.New("x")
	doc.Body = []model.Block{&model.Paragraph{Runs: []model.Run{
		{Text: "up", Props: model.RunProps{Position: 3}}, {Text: "down", Props: model.RunProps{Position: -1.5}}, {Text: "level"}}}}
	b, err := Read(write(t, doc))
	if err != nil {
		t.Fatal(err)
	}
	var got []float64
	for _, r := range paras(b)[0].Runs {
		got = append(got, r.Props.Position)
	}
	if len(got) != 3 || got[0] != 3 || got[1] != -1.5 || got[2] != 0 {
		t.Errorf("positions after a save: %v, want [3 -1.5 0]", got)
	}
}

// Tracked insertions and deletions are read from w:ins and w:del with
// their author and date, written back as them (deleted text as
// w:delText), and Track Changes round-trips through settings.xml, both
// in a new package and one written from a source.
func TestRevisionsRoundTrip(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	doc := model.New("x")
	doc.TrackChanges = true
	ins := &model.Revision{Kind: model.RevInsert, Author: "Ann <&>", Date: at}
	del := &model.Revision{Kind: model.RevDelete, Author: "Bob"}
	doc.Body = []model.Block{&model.Paragraph{Runs: []model.Run{{Text: "keep "}, {Text: "new", Rev: ins}, {Text: "old", Rev: del}, {Text: " end"}}}}
	out := write(t, doc)
	parts := zipParts(t, out)
	body := string(parts["word/document.xml"])
	for _, want := range []string{`w:author="Ann &lt;&amp;&gt;" w:date="2026-12-01T09:30:00Z"><w:r><w:t xml:space="preserve">new</w:t>`,
		`<w:del w:id=`, `<w:delText xml:space="preserve">old</w:delText></w:r></w:del>`} {
		if !strings.Contains(body, want) {
			t.Errorf("document.xml lacks %s:\n%s", want, body)
		}
	}
	if !bytes.Contains(parts["word/settings.xml"], []byte("<w:trackRevisions/>")) {
		t.Error("settings lack trackRevisions")
	}
	check := func(what string, b *model.Document, track bool) {
		t.Helper()
		p := paras(b)[0]
		if p.Text() != "keep newold end" || len(p.Runs) != 4 {
			t.Fatalf("%s: text %q, runs %+v", what, p.Text(), p.Runs)
		}
		if r := p.Runs[1].Rev; r == nil || r.Kind != model.RevInsert || r.Author != "Ann <&>" || !r.Date.Equal(at) {
			t.Errorf("%s: insertion %+v", what, r)
		}
		if r := p.Runs[2].Rev; r == nil || r.Kind != model.RevDelete || r.Author != "Bob" || !r.Date.IsZero() {
			t.Errorf("%s: deletion %+v", what, r)
		}
		if p.Runs[0].Rev != nil || p.Runs[3].Rev != nil {
			t.Errorf("%s: unchanged text has a revision", what)
		}
		if b.TrackChanges != track {
			t.Errorf("%s: Track Changes %v", what, b.TrackChanges)
		}
		if len(b.Warnings) > 0 {
			t.Errorf("%s: warnings %v", what, b.Warnings)
		}
	}
	b := mustRead(t, out)
	check("new package", b, true)
	b.TrackChanges = false // saved from the source: settings.xml changes
	again := mustRead(t, write(t, b))
	check("from source", again, false)
}

// A document whose settings.xml has w:revisionView with markup or insDel
// off opens with tracked changes not marked, as Word opens it, and the
// element is still there after a save that rewrites settings.xml.
func TestRevisionViewRead(t *testing.T) {
	base := write(t, model.New("x"))
	withSettings := func(view string) []byte {
		t.Helper()
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for name, b := range zipParts(t, base) {
			if name == "word/settings.xml" {
				b = bytes.Replace(b, []byte("<w:defaultTabStop"), []byte(view+"<w:defaultTabStop"), 1)
			}
			writeZipFile(t, zw, name, b)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	for _, c := range []struct {
		view string
		hide bool
	}{
		{"", false},
		{`<w:revisionView/>`, false},
		{`<w:revisionView w:markup="1"/>`, false},
		{`<w:revisionView w:comments="0"/>`, false},
		{`<w:revisionView w:markup="0"/>`, true},
		{`<w:revisionView w:markup="false"/>`, true},
		{`<w:revisionView w:insDel="0"/>`, true},
	} {
		if got := mustRead(t, withSettings(c.view)).HideMarkup; got != c.hide {
			t.Errorf("%q: HideMarkup %v, want %v", c.view, got, c.hide)
		}
	}
	b := mustRead(t, withSettings(`<w:revisionView w:markup="0"/>`))
	b.TrackChanges = true // saved from the source: settings.xml rewritten
	out := write(t, b)
	if s := zipParts(t, out)["word/settings.xml"]; !bytes.Contains(s, []byte(`<w:revisionView w:markup="0"/>`)) {
		t.Errorf("revisionView lost on save:\n%s", s)
	}
	if again := mustRead(t, out); !again.HideMarkup || !again.TrackChanges {
		t.Errorf("after a save: HideMarkup %v, TrackChanges %v", again.HideMarkup, again.TrackChanges)
	}
}

// TestTableStyleRoundTrip saves a table in a built-in style WordLite
// added, with Total Row on and Banded Rows off: the style's regions and
// the table's options come back, and the table gets no direct borders
// over the style's.
func TestTableStyleRoundTrip(t *testing.T) {
	doc := model.New("x")
	st := model.BuiltinTableStyle("Grid Table 4 Accent 2")
	doc.Styles.Styles = append(doc.Styles.Styles, st)
	cell := func(s string) *model.TableCell {
		return &model.TableCell{Span: 1, Width: 100, Blocks: []model.Block{&model.Paragraph{Runs: []model.Run{{Text: s}}}}}
	}
	look := uint16(model.LookDefault | model.LookLastRow | model.LookNoHBand)
	tb := &model.Table{Style: st.ID, Look: look, Borders: true, Columns: []float64{100, 100}}
	for r := range 3 {
		tb.Rows = append(tb.Rows, &model.TableRow{Cells: []*model.TableCell{cell("a" + strconv.Itoa(r)), cell("b")}})
	}
	doc.Body = []model.Block{tb, &model.Paragraph{}}
	out := write(t, doc)
	body := string(zipParts(t, out)["word/document.xml"])
	if strings.Contains(body, "<w:tblBorders>") {
		t.Error("direct table borders written over the style's")
	}
	check := func(what string, b *model.Document) {
		t.Helper()
		var bt *model.Table
		for _, blk := range b.Body {
			if x, ok := blk.(*model.Table); ok {
				bt = x
			}
		}
		if bt == nil {
			t.Fatalf("%s: table lost", what)
		}
		if bt.Look != look || !bt.Borders {
			t.Errorf("%s: look %x borders %v", what, bt.Look, bt.Borders)
		}
		s := b.Styles.Find(bt.Style)
		if s == nil || s.Name != "Grid Table 4 Accent 2" || s.Table == nil {
			t.Fatalf("%s: style %+v", what, s)
		}
		head := b.TableCellLook(bt, 0, 0, 0)
		if head.Shading != "ED7D31" || head.Run.Bold != model.On || head.Run.Color != "FFFFFF" {
			t.Errorf("%s: header %+v", what, head)
		}
		if l := b.TableCellLook(bt, 2, 1, 1); l.Borders[model.EdgeTop] == nil || l.Borders[model.EdgeTop].Width != 1.5 {
			t.Errorf("%s: total row %+v", what, l)
		}
		if l := b.TableCellLook(bt, 1, 1, 1); l.Shading != "" {
			t.Errorf("%s: banding off, but shaded %q", what, l.Shading)
		}
	}
	b := mustRead(t, out)
	check("new package", b)
	check("from source", mustRead(t, write(t, b)))
}
