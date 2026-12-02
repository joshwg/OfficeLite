// Tests for text wrapping around floating objects: lines run beside an
// object with square wrapping, on its roomier side, and go below one
// wrapped top-and-bottom or one that leaves no room beside it.

package layout

import (
	"strings"
	"testing"

	"officelite/word/model"
)

// wrapDoc is a document whose first paragraph anchors a w × h object
// aligned to the margin's left or right (align), wrapped as wrap, and
// holds a long text.
func wrapDoc(w, h float64, align string, wrap model.FloatWrap) (*model.Document, *model.Floating) {
	f := &model.Floating{W: w, H: h, RelX: model.RelMargin, AlignX: align, RelY: model.RelParagraph, Wrap: wrap,
		Distance: [4]float64{9, 0, 9, 0}, Fill: "CCCCCC"}
	d := docOf(&model.Paragraph{Runs: []model.Run{{Kind: model.RunOpaque, Opaque: &model.Opaque{Float: f}},
		{Text: strings.Repeat(lorem+" ", 4)}}})
	return d, f
}

// floatBox returns object f's placement on page 0.
func floatBox(t *testing.T, e *Engine, f *model.Floating) *FloatBox {
	t.Helper()
	for _, b := range e.Pages[0].Floats {
		if b.F == f {
			return b
		}
	}
	t.Fatal("the object isn't on page 1")
	return nil
}

// TestWrapSquare lays text beside an object at the right margin, then at
// the left, and checks no line runs into it and lines below it are full
// width again.
func TestWrapSquare(t *testing.T) {
	for _, align := range []string{"right", "left"} {
		d, f := wrapDoc(150, 120, align, model.WrapSquare)
		e := layoutDoc(d)
		b := floatBox(t, e, f)
		beside, below := 0, 0
		for _, pl := range e.Pages[0].Lines {
			l := pl.Line
			x0, x1 := pl.X+l.Left, pl.X+l.Right
			y0, y1 := pl.Y, pl.Y+l.Height
			if y1 > b.R.Y0 && y0 < b.R.Y1 {
				beside++
				if x1 > b.R.X0-9+0.01 && x0 < b.R.X1+9-0.01 {
					t.Errorf("%s: line %v–%v at y %v runs into the object %+v", align, x0, x1, y0, b.R)
				}
				if align == "right" && x0 > pl.X+0.01 || align == "left" && x1 < pl.X+e.textWidth()-0.01 {
					t.Errorf("%s: line %v–%v is on the object's narrow side", align, x0, x1)
				}
			} else if y0 >= b.R.Y1 {
				below++
				if x1-x0 < e.textWidth()-0.01 {
					t.Errorf("%s: line below the object is %v wide", align, x1-x0)
				}
			}
		}
		if beside < 3 || below == 0 {
			t.Errorf("%s: %d lines beside the object, %d below", align, beside, below)
		}
	}
}

// TestWrapTopBottomAndNoRoom checks that text goes below an object
// wrapped top-and-bottom, and below a square-wrapped one too wide to
// leave 0.5" beside it.
func TestWrapTopBottomAndNoRoom(t *testing.T) {
	for _, c := range []struct {
		name string
		w    float64
		wrap model.FloatWrap
	}{{"top and bottom", 150, model.WrapTopBottom}, {"no room", 440, model.WrapSquare}} {
		d, f := wrapDoc(c.w, 100, "left", c.wrap)
		e := layoutDoc(d)
		b := floatBox(t, e, f)
		for _, pl := range e.Pages[0].Lines {
			if pl.Y+pl.Line.Height > b.R.Y0+0.01 && pl.Y < b.R.Y1-0.01 {
				t.Errorf("%s: a line at %v is beside the object %+v", c.name, pl.Y, b.R)
			}
		}
	}
}
