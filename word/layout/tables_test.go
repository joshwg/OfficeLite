// Tests for table layout: header rows repeated on each page a table
// continues on.

package layout

import (
	"image/color"
	"strconv"
	"testing"

	"gioui.org/font"

	"officelite/word/model"
)

// tableOf builds a one-column table of rows paragraphs, the first nh
// marked as header rows.
func tableOf(rows, nh int) *model.Table {
	t := &model.Table{Columns: []float64{200}, Borders: true}
	for i := range rows {
		text := "row " + strconv.Itoa(i)
		if i < nh {
			text = "Heading " + strconv.Itoa(i)
		}
		t.Rows = append(t.Rows, &model.TableRow{Header: i < nh,
			Cells: []*model.TableCell{{Span: 1, Blocks: []model.Block{para(text)}}}})
	}
	return t
}

// lineText is the text of a placed line.
func lineText(pl *Placed) string {
	s := ""
	for _, it := range pl.Line.Items {
		s += it.Text
	}
	return s
}

// TestRepeatHeaderRows lays out a table longer than a page: its header
// row is drawn again at the top of the next page (not as a line the caret
// can use), and the rows there start below it.
func TestRepeatHeaderRows(t *testing.T) {
	e := layoutDoc(docOf(tableOf(80, 1)))
	if len(e.Pages) < 2 {
		t.Fatalf("%d pages", len(e.Pages))
	}
	if n := len(e.Pages[0].Repeats); n != 0 {
		t.Errorf("page 1 repeats %d lines", n)
	}
	p2 := e.Pages[1]
	if len(p2.Repeats) != 1 || lineText(&p2.Repeats[0]) != "Heading 0" {
		t.Fatalf("page 2 repeats %+v", p2.Repeats)
	}
	if first := p2.Lines[0]; first.Y <= p2.Repeats[0].Y || lineText(&first) == "Heading 0" {
		t.Errorf("page 2's first row %q at %v, header at %v", lineText(&first), first.Y, p2.Repeats[0].Y)
	}
	// Without a header row nothing is repeated.
	if e := layoutDoc(docOf(tableOf(80, 0))); len(e.Pages[1].Repeats) != 0 {
		t.Error("a table without header rows repeated one")
	}
}

// TestTableStyleLayout lays out a table in Grid Table 4 Accent 1: the
// header cell is filled with the accent and its text is white and bold.
func TestTableStyleLayout(t *testing.T) {
	d := docOf(tableOf(3, 1))
	st := model.BuiltinTableStyle("Grid Table 4 Accent 1")
	d.Styles.Styles = append(d.Styles.Styles, st)
	tb := d.Body[0].(*model.Table)
	tb.Style, tb.Look = st.ID, model.LookDefault
	e := layoutDoc(d)
	accent := false
	for _, f := range e.Pages[0].Fills {
		if f.C == (color.NRGBA{0x44, 0x72, 0xC4, 0xFF}) && f.R.Y1-f.R.Y0 > 5 {
			accent = true
		}
	}
	if !accent {
		t.Error("no accent fill behind the header row")
	}
	head := e.Pages[0].Lines[0]
	if lineText(&head) != "Heading 0" {
		t.Fatalf("first line %q", lineText(&head))
	}
	it := head.Line.Items[0]
	if it.St.Color != (color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}) || it.St.Font.Weight != font.Bold {
		t.Errorf("header text %+v", it.St)
	}
	body := e.Pages[0].Lines[1]
	if it := body.Line.Items[0]; it.St.Color == (color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}) {
		t.Error("body text is white")
	}
}

// TestParagraphSideBorders boxes two paragraphs with the same borders:
// the left and right sides run from the top border down to the bottom
// one, through the space between the paragraphs, outside the text by
// their space.
func TestParagraphSideBorders(t *testing.T) {
	a, b := para("first"), para("second")
	blue := &model.Border{Width: 1, Color: "0000FF", Space: 4}
	for _, p := range []*model.Paragraph{a, b} {
		p.Props.Borders = [4]*model.Border{blue, blue, blue, blue}
	}
	e := layoutDoc(docOf(a, b))
	pg := e.Pages[0]
	blueC := color.NRGBA{0, 0, 0xFF, 0xFF}
	var left []Fill
	top, bottom := 1e9, -1e9
	for _, f := range pg.Fills {
		if f.C != blueC {
			continue
		}
		if f.R.X1-f.R.X0 < 2 && f.R.Y1-f.R.Y0 > 2 && f.R.X0 < pg.Width/2 {
			left = append(left, f)
		}
		if f.R.X1-f.R.X0 > 100 {
			top, bottom = min(top, f.R.Y0), max(bottom, f.R.Y1)
		}
	}
	if len(left) == 0 {
		t.Fatal("no left border")
	}
	lo, hi := 1e9, -1e9
	for _, f := range left {
		lo, hi = min(lo, f.R.Y0), max(hi, f.R.Y1)
		if want := 72.0 - 5; f.R.X0 < want-0.01 || f.R.X0 > want+0.01 {
			t.Errorf("left border at x %v, want %v", f.R.X0, want)
		}
	}
	if lo > top+0.01 || hi < bottom-1.01 {
		t.Errorf("left border %v–%v, box %v–%v", lo, hi, top, bottom)
	}
	for i := 1; i < len(left); i++ {
		if left[i].R.Y0 > left[i-1].R.Y1+0.01 {
			t.Errorf("gap in the left border between %v and %v", left[i-1].R.Y1, left[i].R.Y0)
		}
	}
}
