// frame_test.go checks paragraph frames (frame.go) as an IEEE paper uses
// them: a title frame across both columns above the paragraph it is
// anchored to, a drop cap, and a page number framed at the right of a
// header line; and footnotes at the foot of the column referencing them.

package layout

import (
	"strings"
	"testing"

	"officelite/word/model"
)

// A title frame centered on the page, not beside the text, goes where the
// paragraph before it would start; that paragraph and both columns
// continue below it, clear of its spacing.
func TestFrameAboveColumns(t *testing.T) {
	d := model.New("t")
	d.Columns = model.Columns{Count: 2, Space: 36}
	first := para("")
	title := para("A title")
	title.Props.Frame = &model.Frame{Set: model.FrameW | model.FrameWrap | model.FrameHAnchor | model.FrameXAlign | model.FrameVAnchor | model.FrameVSpace,
		W: 400, Wrap: "notBeside", HAnchor: "page", XAlign: "center", VAnchor: "text", VSpace: 9}
	body := para(strings.Repeat(lorem+" ", 30))
	d.Body = []model.Block{first, title, body}
	e := layoutDoc(d)
	pg := e.Pages[0]
	at := func(p int) *Placed { return e.line(e.paraLines[p][0]) }
	tl := at(1)
	if want := (pg.Width - 400) / 2; !near(tl.X, want) || !near(tl.W, 400) {
		t.Errorf("title at x %.2f, %.2f wide; want %.2f, 400", tl.X, tl.W, want)
	}
	if want := pg.BodyTop + 9; !near(tl.Y, want) {
		t.Errorf("title at y %.2f, want %.2f (the first paragraph's place + the frame's spacing)", tl.Y, want)
	}
	clear := tl.Y + tl.Line.Height + 9
	if got := at(0).Y; got < clear-0.01 {
		t.Errorf("first paragraph at y %.2f, above the frame's bottom %.2f", got, clear)
	}
	// The body's first line in the second column is below the frame too.
	var col2 *Placed
	for _, ref := range e.paraLines[2] {
		if pl := e.line(ref); ref.Page == 0 && pl.X > pg.Width/2 {
			col2 = pl
			break
		}
	}
	if col2 == nil {
		t.Fatal("no text in the second column")
	}
	if col2.Y < clear-0.01 {
		t.Errorf("second column starts at y %.2f, above the frame's bottom %.2f", col2.Y, clear)
	}
}

// A frame aligned right with no width of its own is as wide as its text;
// a paragraph after it, as in a header, runs beside it on the same line.
func TestFrameBesideText(t *testing.T) {
	num := para("17")
	num.Props.Frame = &model.Frame{Set: model.FrameWrap | model.FrameHAnchor | model.FrameXAlign | model.FrameVAnchor,
		Wrap: "auto", HAnchor: "margin", XAlign: "right", VAnchor: "text"}
	e := layoutDoc(docOf(num, para("beside")))
	pg := e.Pages[0]
	n, b := e.line(e.paraLines[0][0]), e.line(e.paraLines[1][0])
	right := pg.Width - e.setup.MarginRight
	if got := n.X + n.W; !near(got, right) || n.W > 30 {
		t.Errorf("number frame spans %.2f to %.2f; want it narrow and ending at the margin %.2f", n.X, got, right)
	}
	if !near(b.Y, n.Y) {
		t.Errorf("paragraph after the frame at y %.2f, want beside it at %.2f", b.Y, n.Y)
	}
}

// A drop cap two lines deep sits at the start of the next paragraph, its
// baseline on that paragraph's second line; those two lines start to its
// right and the third at the margin.
func TestDropCap(t *testing.T) {
	cap := para("T")
	cap.Runs[0].Props.Size = 28
	cap.Props.Frame = &model.Frame{Set: model.FrameDropCap | model.FrameLines | model.FrameWrap, DropCap: "drop", Lines: 2, Wrap: "around"}
	text := para(strings.Repeat("he text runs on beside the capital and then under it. ", 6))
	e := layoutDoc(docOf(cap, text))
	c := e.line(e.paraLines[0][0])
	var lines []*Placed
	for _, ref := range e.paraLines[1] {
		lines = append(lines, e.line(ref))
	}
	if len(lines) < 3 {
		t.Fatalf("%d lines after the cap", len(lines))
	}
	capRight := c.X + c.Line.Width
	for k, pl := range lines[:3] {
		left := pl.X + pl.Line.Left
		if k < 2 && left < capRight-0.01 {
			t.Errorf("line %d starts at %.2f, inside the cap (right edge %.2f)", k+1, left, capRight)
		}
		if k == 2 && !near(left, c.X) {
			t.Errorf("third line starts at %.2f, want the margin %.2f", left, c.X)
		}
	}
	if got, want := c.Y+c.Line.Baseline, lines[1].Y+lines[1].Line.Baseline; !near(got, want) {
		t.Errorf("cap baseline %.2f, want the second line's %.2f", got, want)
	}
}

// In two columns a footnote goes at the foot of the column referencing
// it, as wide as the column.
func TestFootnoteInItsColumn(t *testing.T) {
	d, foot, _ := noteDoc()
	d.Columns = model.Columns{Count: 2, Space: 36}
	d.Body[0].(*model.Paragraph).Runs = d.Body[0].(*model.Paragraph).Runs[:2] // the footnote only
	e := layoutDoc(d)
	sp, ok := e.NotePlace(foot)
	if !ok || len(sp.Pieces) != 1 {
		t.Fatalf("footnote place %+v", sp)
	}
	r := sp.Pieces[0].R
	colW := e.cols.w[0]
	left := e.marginLeft()
	if !near(r.X0, left) || !near(r.X1-r.X0, colW) {
		t.Errorf("footnote spans %.2f to %.2f; want column 1, %.2f to %.2f", r.X0, r.X1, left, left+colW)
	}
}

// A paragraph's frame settings add to its style's one by one: a Title
// paragraph that only says "not beside" keeps the style's width and
// centering.
func TestFrameMergesWithStyle(t *testing.T) {
	style := model.ParaProps{Frame: &model.Frame{Set: model.FrameW | model.FrameXAlign | model.FrameWrap, W: 468, XAlign: "center", Wrap: "around"}}
	got := style.Merge(model.ParaProps{Frame: &model.Frame{Set: model.FrameWrap, Wrap: "notBeside"}}).Frame
	if got == nil || got.W != 468 || got.XAlign != "center" || got.Wrap != "notBeside" {
		t.Errorf("merged frame %+v", got)
	}
	if style.Frame.Wrap != "around" {
		t.Error("merging changed the style's frame")
	}
}
