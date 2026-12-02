// Tests for stories edited apart from the body: where notes and text
// boxes are placed, and StoryView laying their text out there.

package layout

import (
	"math"
	"testing"

	"officelite/word/model"
)

// noteDoc is a document whose one paragraph references a footnote and
// an endnote, each holding text.
func noteDoc() (*model.Document, *model.Note, *model.Note) {
	d := model.New("t")
	foot, end := model.NewNote(&d.Styles, false), model.NewNote(&d.Styles, true)
	foot.Blocks[0].(*model.Paragraph).Runs = append(foot.Blocks[0].(*model.Paragraph).Runs, model.Run{Text: "Foot text"})
	end.Blocks[0].(*model.Paragraph).Runs = append(end.Blocks[0].(*model.Paragraph).Runs, model.Run{Text: "End text"})
	d.Body = []model.Block{&model.Paragraph{Runs: []model.Run{{Text: "Body"},
		{Kind: model.RunOpaque, Opaque: &model.Opaque{Note: foot}}, {Kind: model.RunOpaque, Opaque: &model.Opaque{Note: end}}}}}
	return d, foot, end
}

// TestNotePlacesAndStoryView finds the footnote and endnote by their
// text, and checks that a story view of each puts the caret on the line
// the page shows.
func TestNotePlacesAndStoryView(t *testing.T) {
	d, foot, end := noteDoc()
	e := layoutDoc(d)
	for _, n := range []*model.Note{foot, end} {
		sp, ok := e.NotePlace(n)
		if !ok || len(sp.Pieces) != 1 {
			t.Fatalf("endnote %v: place %+v", n.Endnote, sp)
		}
		p := sp.Pieces[0]
		mid := (p.R.Y0 + p.R.Y1) / 2
		if got, ok := e.NoteAt(p.Page, p.R.X0+10, mid); !ok || got != n {
			t.Errorf("endnote %v: NoteAt the note's text gave %v", n.Endnote, got)
		}
		// The page's line holding the note's text.
		var want *Placed
		for _, b := range e.Pages[p.Page].Notes {
			for i := range b.Lines {
				if l := &b.Lines[i]; l.Y >= p.R.Y0-0.01 && l.Y < p.R.Y1 {
					want = l
				}
			}
		}
		if want == nil {
			t.Fatalf("endnote %v: no line in %+v", n.Endnote, p.R)
		}
		sub := d.SubDocument(n.Blocks)
		view := e.StoryView(sub, sp, p.Page)
		c, ok := view.CaretAt(model.Pos{Para: 0, Off: 0})
		if !ok || c.Page != p.Page || math.Abs(c.X-want.X) > 0.5 || c.Y < want.Y-0.5 || c.Y > want.Y+want.Line.Height {
			t.Errorf("endnote %v: caret %+v, page line at %v,%v", n.Endnote, c, want.X, want.Y)
		}
	}
	if _, ok := e.NoteAt(0, 100, 80); ok {
		t.Error("the body text is a note")
	}
}

// TestTextBoxPlace finds a text box by a point in it and lays its text
// out inside its insets.
func TestTextBoxPlace(t *testing.T) {
	d := model.New("t")
	box := &model.Floating{W: 200, H: 80, X: 50, Y: 20, Inset: [4]float64{7, 3, 7, 3}, Wrap: model.WrapNone,
		Blocks: []model.Block{para("In the box")}}
	d.Body = []model.Block{&model.Paragraph{Runs: []model.Run{{Text: "Anchor"}, {Kind: model.RunOpaque, Opaque: &model.Opaque{Float: box}}}}}
	e := layoutDoc(d)
	sp, ok := e.TextBoxPlace(box)
	if !ok {
		t.Fatal("no place for the text box")
	}
	r := sp.Pieces[0].R
	if b, ok := e.TextBoxAt(0, r.X0+20, r.Y0+20); !ok || b.F != box {
		t.Fatalf("TextBoxAt the box: %v", ok)
	}
	if sp.W != 186 {
		t.Errorf("text width %v, want 200 less the insets", sp.W)
	}
	view := e.StoryView(d.SubDocument(box.Blocks), sp, 0)
	c, ok := view.CaretAt(model.Pos{})
	if !ok || math.Abs(c.X-(r.X0+7)) > 0.5 || c.Y < r.Y0+3-0.5 || c.Y > r.Y0+30 {
		t.Errorf("caret %+v in box %+v", c, r)
	}
}
