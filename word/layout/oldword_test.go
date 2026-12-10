// oldword_test.go checks the pagination of a long two-column report from
// Word for Mac (Samples/word-tests/Flash-ADC-IEEE-Paper.docx): full-page
// figures under multiple line spacing, a page break at the foot of a full
// page, and empty paragraphs in a font other than the shaper's first.

package layout

import (
	"slices"
	"testing"

	"officelite/common/gui"
	"officelite/word/fileio"
	"officelite/word/model"
)

// An empty paragraph is as tall as its own font's line, not the line of
// the shaper's first font (Go here, Calibri in WordLite), which Gio uses
// to shape an empty string.
func TestEmptyLineInItsOwnFont(t *testing.T) {
	empty, full := para(""), para("x")
	empty.Mark.Font = "Go Smallcaps"
	full.Runs[0].Props.Font = "Go Smallcaps"
	plain := para("")
	e := layoutDoc(docOf(empty, full, plain))
	got, want := e.cache[empty].Lines[0], e.cache[full].Lines[0]
	if !near(got.Asc, want.Asc) || !near(got.Desc, want.Desc) || !near(got.Height, want.Height) {
		t.Errorf("empty Go Smallcaps line: ascent %.2f, descent %.2f, height %.2f; want %.2f, %.2f, %.2f as for text in it",
			got.Asc, got.Desc, got.Height, want.Asc, want.Desc, want.Height)
	}
	// The default font's empty line differs, or the test proves nothing.
	if def := e.cache[plain].Lines[0]; near(def.Asc, want.Asc) {
		t.Fatal("Go and Go Smallcaps have the same ascent")
	}
}

// Multiple line spacing adds its extra for the text, not the picture: a
// 600 pt picture at 1.05 lines is 600 pt plus 5% of a text line, not
// 630 pt (which no longer fits a page with its caption).
func TestPictureLineUnderMultipleSpacing(t *testing.T) {
	pic := &model.Paragraph{Runs: []model.Run{{Kind: model.RunOpaque, Text: "[picture]", Opaque: &model.Opaque{Width: 100, Height: 600}}}}
	pic.Props.Line, pic.Props.LineRule = 1.05, model.LineAuto
	text := para("text")
	text.Props.Line, text.Props.LineRule = 1.05, model.LineAuto
	single := para("text")
	single.Props.Line, single.Props.LineRule = 1, model.LineAuto
	e := layoutDoc(docOf(pic, text, single))
	one := e.cache[single].Lines[0].Height
	if got := e.cache[text].Lines[0].Height; !near(got, one*1.05) {
		t.Errorf("text line at 1.05: %.2f pt, want %.2f", got, one*1.05)
	}
	if got, want := e.cache[pic].Lines[0].Height, 600+one*0.05; !near(got, want) {
		t.Errorf("600 pt picture line at 1.05: %.2f pt, want %.2f", got, want)
	}
}

// A paragraph that starts with a page break, after a page filled to the
// foot, leaves the break on that page: its text goes on the next page,
// with no empty page between. Keep with next does not move it either,
// since the break splits it anyway.
func TestPageBreakAtFootOfFullPage(t *testing.T) {
	e := layoutDoc(docOf(para("x")))
	room := e.Pages[0].BodyBottom - e.Pages[0].BodyTop
	fill := &model.Paragraph{Runs: []model.Run{{Kind: model.RunOpaque, Text: "[picture]", Opaque: &model.Opaque{Width: 100, Height: room - 2}}}}
	brk := &model.Paragraph{Runs: []model.Run{{Kind: model.RunPageBreak}, {Text: "after the break"}}}
	brk.Props.KeepNext = model.On
	e = layoutDoc(docOf(fill, brk, para("caption")))
	if len(e.Pages) != 2 {
		t.Errorf("%d pages, want 2", len(e.Pages))
	}
	refs := e.paraLines[1]
	if len(refs) != 2 || refs[0].Page != 0 || refs[1].Page != 1 {
		t.Errorf("break paragraph's lines at %v, want the break on page 1 and the text on page 2", refs)
	}
}

// A picture lowered with its run (w:position, as Equation Editor objects
// are) reaches below the baseline by that much: the line gets the depth,
// and the picture is drawn that much lower.
func TestLoweredPicture(t *testing.T) {
	obj := func(pos float64) model.Run {
		return model.Run{Kind: model.RunOpaque, Text: "[equation]", Props: model.RunProps{Position: pos}, Opaque: &model.Opaque{Width: 60, Height: 30}}
	}
	level := &model.Paragraph{Runs: []model.Run{{Text: "x = "}, obj(0)}}
	lowered := &model.Paragraph{Runs: []model.Run{{Text: "x = "}, obj(-10)}}
	e := layoutDoc(docOf(level, lowered))
	a, b := e.cache[level].Lines[0], e.cache[lowered].Lines[0]
	if !near(b.Desc, 10) || b.Asc < 20 {
		t.Errorf("lowered line: ascent %.2f, descent %.2f; want descent 10 and ascent at least 20", b.Asc, b.Desc)
	}
	pl := func(p int) *Placed { return e.line(e.paraLines[p][0]) }
	box := func(p int) Rect {
		pp := pl(p)
		for k := range pp.Line.Items {
			if it := &pp.Line.Items[k]; it.Kind == ItemObject {
				return PictureBox(pp, it)
			}
		}
		t.Fatalf("no object on paragraph %d's line", p)
		return Rect{}
	}
	if got := box(1).Y1 - (pl(1).Y + b.Baseline); !near(got, 10) {
		t.Errorf("lowered picture's bottom %.2f pt below the baseline, want 10", got)
	}
	if got := box(0).Y1 - (pl(0).Y + a.Baseline); !near(got, 0) {
		t.Errorf("level picture's bottom %.2f pt from the baseline, want 0", got)
	}
}

// A paragraph whose every run is lowered (w:position) has lines as tall
// as the drop plus the text's descent, as in Word: not the drop added to
// a whole line, which nearly doubled them.
func TestLoweredParagraph(t *testing.T) {
	level, low := para(lorem), para(lorem)
	low.Runs[0].Props.Position = -13
	for _, p := range []*model.Paragraph{level, low} {
		p.Props.Line, p.Props.LineRule = 1, model.LineAuto
	}
	e := layoutDoc(docOf(level, low))
	a, b := e.cache[level].Lines[0], e.cache[low].Lines[0]
	// The text's ascent is less than the 13 pt drop, so nothing of the
	// line is above the baseline.
	if want := a.Desc + 13; !near(b.Height, want) {
		t.Errorf("lowered line %.2f pt tall, want %.2f (descent %.2f + 13)", b.Height, want, a.Desc)
	}
}

// The whole paper (Samples/word-tests/Flash-ADC-IEEE-Paper.docx): every
// equation shows its picture, those Word for Mac stored a PICT with are
// drawn from it, and the paper lays out on 17 pages as in Word. The page
// count needs Times New Roman or a font with its metrics (Liberation
// Serif, Tinos); the test is skipped without one.
func TestIEEEPaper(t *testing.T) {
	doc, err := fileio.Open("../../Samples/word-tests/Flash-ADC-IEEE-Paper.docx")
	if err != nil {
		t.Skip(err)
	}
	fams := []string{"Times New Roman", "Symbol", "Arial", "Courier New"}
	add := func(f string) {
		if f != "" && !slices.Contains(fams, f) {
			fams = append(fams, f)
		}
	}
	equations, vectors := 0, 0
	doc.Paragraphs(func(p *model.Paragraph) bool {
		add(p.Mark.Font)
		for _, r := range p.Runs {
			add(r.Props.Font)
			if o := r.Opaque; o != nil && o.Picture != nil {
				if o.Preview {
					equations++
				}
				if o.Picture.Vector != nil {
					vectors++
				}
			}
		}
		return true
	})
	if equations != 21 || vectors != 17 {
		t.Errorf("%d equations shown, %d drawn from a PICT; want 21 and 17", equations, vectors)
	}
	lib := gui.NewFontLibrary(gui.DefaultFontDirs()...)
	if len(lib.Faces("Times New Roman")) == 0 {
		t.Skip("no Times New Roman or a font with its metrics")
	}
	e := New(doc, lib.Shaper(fams...))
	e.SetShowMarkup(!doc.HideMarkup)
	e.Layout()
	if len(e.Pages) != 17 {
		t.Errorf("%d pages; Word lays the paper out on 17", len(e.Pages))
	}
}
