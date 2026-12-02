// Tests for the table cell commands: Merge Cells, Split Cells, the
// Borders gallery, cell alignment and Repeat Header Rows.

package model

import "testing"

// gridTable types a rows × cols table whose cells hold "r,c" and returns
// its editor and table, the caret in the first cell.
func gridTable(t *testing.T, rows, cols int) (*Editor, *Table) {
	t.Helper()
	e := typed(t, "")
	e.InsertTable(rows, cols)
	tb := e.Doc.Body[0].(*Table)
	for r := range rows {
		for c := range cols {
			e.InsertText(string(rune('a'+r)) + string(rune('1'+c)))
			if r < rows-1 || c < cols-1 {
				e.NextCell(1)
			}
		}
	}
	a, _, _ := e.CellBounds(tb.Rows[0].Cells[0])
	e.SetCaret(a, false)
	return e, tb
}

// selectCells selects from the start of cell (r0, c0) to the start of
// cell (r1, c1) (cell indexes in their rows).
func selectCells(e *Editor, tb *Table, r0, c0, r1, c1 int) {
	a, _, _ := e.CellBounds(tb.Rows[r0].Cells[c0])
	b, _, _ := e.CellBounds(tb.Rows[r1].Cells[c1])
	e.SetCaret(a, false)
	e.SetCaret(b, true)
}

// TestMergeAndSplitCells merges a 2 × 2 block into one cell holding all
// four texts, undoes it, and splits a cell into columns and rows.
func TestMergeAndSplitCells(t *testing.T) {
	e, tb := gridTable(t, 3, 3)
	if e.CanMergeCells() {
		t.Error("one cell can be merged")
	}
	selectCells(e, tb, 0, 0, 1, 1)
	if !e.CanMergeCells() || !e.MergeCells() {
		t.Fatal("merge refused")
	}
	top := tb.Rows[0]
	if len(top.Cells) != 2 || top.Cells[0].Span != 2 || top.Cells[0].VMerge != 1 {
		t.Fatalf("top row %d cells, span %d vmerge %d", len(top.Cells), top.Cells[0].Span, top.Cells[0].VMerge)
	}
	if c := tb.Rows[1].Cells[0]; len(tb.Rows[1].Cells) != 2 || c.Span != 2 || c.VMerge != 2 {
		t.Errorf("second row: %d cells, span %d vmerge %d", len(tb.Rows[1].Cells), c.Span, c.VMerge)
	}
	var got []string
	for _, b := range top.Cells[0].Blocks {
		got = append(got, b.(*Paragraph).Text())
	}
	if len(got) != 4 || got[0] != "a1" || got[3] != "b2" {
		t.Errorf("merged text %q", got)
	}
	if w := top.Cells[0].Width; w != tb.Columns[0]+tb.Columns[1] {
		t.Errorf("merged width %v", w)
	}
	e.Undo()
	tb = e.Doc.Body[0].(*Table)
	if len(tb.Rows[0].Cells) != 3 || cellText(tb, 1, 1) != "b2" {
		t.Fatalf("undo: %d cells", len(tb.Rows[0].Cells))
	}

	// Split the middle cell into 3 columns: the grid gains columns, the
	// other rows' cells span them and keep their widths.
	a, _, _ := e.CellBounds(tb.Rows[1].Cells[1])
	e.SetCaret(a, false)
	w0 := tb.Rows[0].Cells[1].Width
	if !e.SplitCells(3, 1) {
		t.Fatal("split refused")
	}
	tb = e.Doc.Body[0].(*Table)
	if len(tb.Rows[1].Cells) != 5 || cellText(tb, 1, 1) != "b2" || cellText(tb, 1, 2) != "" {
		t.Fatalf("split row: %d cells", len(tb.Rows[1].Cells))
	}
	if c := tb.Rows[0].Cells[1]; len(tb.Rows[0].Cells) != 3 || c.Span != 3 || c.Width < w0-0.5 || c.Width > w0+0.5 {
		t.Errorf("row above: %d cells, span %d width %v (was %v)", len(tb.Rows[0].Cells), c.Span, c.Width, w0)
	}
	// Into 2 rows: a row is added, the row's other cells merge down.
	e.SetCaret(a, false)
	if !e.SplitCells(1, 2) {
		t.Fatal("row split refused")
	}
	tb = e.Doc.Body[0].(*Table)
	if len(tb.Rows) != 4 || tb.Rows[1].Cells[0].VMerge != 1 || tb.Rows[2].Cells[0].VMerge != 2 || tb.Rows[2].Cells[1].VMerge != 0 {
		t.Errorf("rows %d, merges %d %d %d", len(tb.Rows), tb.Rows[1].Cells[0].VMerge, tb.Rows[2].Cells[0].VMerge, tb.Rows[2].Cells[1].VMerge)
	}
	// A cell merged across the new rows splits back into its rows; 3
	// doesn't divide 2.
	b, _, _ := e.CellBounds(tb.Rows[1].Cells[0])
	e.SetCaret(b, false)
	if e.SplitCells(1, 3) {
		t.Error("3 rows of a 2-row merge were taken")
	}
	if !e.SplitCells(1, 2) || tb.Rows[1].Cells[0].VMerge != 0 || tb.Rows[2].Cells[0].VMerge != 0 {
		t.Error("the merged cell didn't split back")
	}
}

// TestCellBordersAndAlignment sets outside borders on a block of cells
// (the neighbors across its edges get the same border), takes them away,
// aligns the cells and turns header rows on and off.
func TestCellBordersAndAlignment(t *testing.T) {
	e, tb := gridTable(t, 3, 3)
	selectCells(e, tb, 1, 1, 1, 1)
	if !e.SetCellBorders(BorderOutside, 1.5) {
		t.Fatal("borders refused")
	}
	c := tb.Rows[1].Cells[1]
	for edge := range 4 {
		if b := c.Borders[edge]; b == nil || b.Width != 1.5 {
			t.Errorf("edge %d: %+v", edge, b)
		}
	}
	if b := tb.Rows[0].Cells[1].Borders[EdgeBottom]; b == nil || b.Width != 1.5 {
		t.Errorf("the cell above's bottom: %+v", b)
	}
	if b := tb.Rows[1].Cells[0].Borders[EdgeRight]; b == nil || b.Width != 1.5 {
		t.Errorf("the left neighbor's right: %+v", b)
	}
	if tb.Rows[0].Cells[0].Borders[EdgeBottom] != nil {
		t.Error("a cell away from the block changed")
	}
	e.SetCellBorders(BorderNone, 0.5)
	if b := c.Borders[EdgeTop]; b == nil || b.Width != 0 {
		t.Errorf("no border: %+v", b)
	}
	e.Undo()
	tb = e.Doc.Body[0].(*Table) // undo puts back a copy
	c = tb.Rows[1].Cells[1]
	if b := c.Borders[EdgeTop]; b == nil || b.Width != 1.5 {
		t.Errorf("undo no border: %+v", b)
	}

	selectCells(e, tb, 0, 0, 2, 0)
	if !e.SetCellVAlign(1) || tb.Rows[2].Cells[0].VAlign != 1 || tb.Rows[2].Cells[1].VAlign != 0 || e.CellVAlign() != 1 {
		t.Error("column not centered")
	}

	selectCells(e, tb, 1, 0, 1, 0)
	if e.HeaderRowsOn() || !e.ToggleHeaderRows() {
		t.Fatal("header rows refused")
	}
	if !tb.Rows[0].Header || !tb.Rows[1].Header || tb.Rows[2].Header || !e.HeaderRowsOn() {
		t.Errorf("headers %v %v %v", tb.Rows[0].Header, tb.Rows[1].Header, tb.Rows[2].Header)
	}
	selectCells(e, tb, 0, 0, 0, 0)
	e.ToggleHeaderRows()
	if tb.Rows[0].Header || tb.Rows[1].Header {
		t.Error("header rows still on")
	}
}

// TestTableSizeAndDistribute sets exact column widths, a row height and
// the table's alignment, then evens the columns out again.
func TestTableSizeAndDistribute(t *testing.T) {
	e, tb := gridTable(t, 2, 3)
	before := gridWidths(tb)
	selectCells(e, tb, 0, 0, 1, 1)
	if !e.SetTableSize(TableSize{ColWidth: 72, RowHeight: 30, Align: AlignCenter}) {
		t.Fatal("SetTableSize refused")
	}
	tb = e.Doc.Body[0].(*Table)
	cols := gridWidths(tb)
	if cols[0] != 72 || cols[1] != 72 || cols[2] != before[2] {
		t.Errorf("columns %v", cols)
	}
	if tb.Rows[0].Height != 30 || tb.Rows[1].Height != 30 || tb.Align != AlignCenter {
		t.Errorf("rows %v %v, align %v", tb.Rows[0].Height, tb.Rows[1].Height, tb.Align)
	}
	if w := tb.Rows[1].Cells[0].Width; w != 72 {
		t.Errorf("cell width %v", w)
	}
	got, ok := e.TableSizeAt()
	if !ok || got.ColWidth != 72 || got.RowHeight != 30 {
		t.Errorf("TableSizeAt %+v", got)
	}
	a, _, _ := e.CellBounds(tb.Rows[0].Cells[0])
	e.SetCaret(a, false)
	e.DistributeColumns()
	tb = e.Doc.Body[0].(*Table)
	cols = gridWidths(tb)
	even := (144 + before[2]) / 3
	for i, w := range cols {
		if w < even-0.01 || w > even+0.01 {
			t.Errorf("column %d: %v, want %v", i, w, even)
		}
	}
	e.Undo()
	e.Undo()
	tb = e.Doc.Body[0].(*Table)
	if c := gridWidths(tb); c[0] != before[0] || tb.Rows[0].Height != 0 {
		t.Errorf("after undo %v, height %v", c, tb.Rows[0].Height)
	}
}

// TestBorderBox gives cells a red 1½ pt box with no inside lines and
// shading, reads it back, and boxes a paragraph.
func TestBorderBox(t *testing.T) {
	e, tb := gridTable(t, 3, 3)
	selectCells(e, tb, 0, 0, 1, 1)
	bb := BorderBox{Line: Border{Width: 1.5, Color: "C00000"}, Shading: "FFFF00"}
	bb.On[EdgeTop], bb.On[EdgeBottom], bb.On[EdgeLeft], bb.On[EdgeRight] = true, true, true, true
	if !e.SetCellBorderBox(bb, false) {
		t.Fatal("SetCellBorderBox refused")
	}
	tb = e.Doc.Body[0].(*Table)
	c00, c11 := tb.Rows[0].Cells[0].Borders, tb.Rows[1].Cells[1].Borders
	if b := c00[EdgeTop]; b == nil || b.Width != 1.5 || b.Color != "C00000" {
		t.Errorf("top %+v", b)
	}
	if b := c00[EdgeRight]; b == nil || b.Width != 0 {
		t.Errorf("inside edge %+v, want none", b)
	}
	if b := c11[EdgeBottom]; b == nil || b.Width != 1.5 {
		t.Errorf("bottom %+v", b)
	}
	if b := tb.Rows[2].Cells[1].Borders[EdgeTop]; b == nil || b.Width != 1.5 {
		t.Errorf("neighbor below %+v", b)
	}
	if b := tb.Rows[0].Cells[2].Borders[EdgeLeft]; b == nil || b.Width != 1.5 {
		t.Errorf("neighbor right %+v", b)
	}
	if tb.Rows[1].Cells[1].Shading != "FFFF00" || tb.Rows[2].Cells[2].Shading != "" {
		t.Error("shading")
	}
	got, _ := e.CellBorderBox(false)
	if got.On != bb.On || got.Line.Width != 1.5 || got.Line.Color != "C00000" || got.Shading != "FFFF00" {
		t.Errorf("read back %+v", got)
	}
	whole, _ := e.CellBorderBox(true)
	if !whole.On[EdgeTop] || whole.On[EdgeInsideH] {
		t.Errorf("whole table %+v: read from its first cell", whole)
	}

	e = typed(t, "boxed")
	pb := BorderBox{Line: Border{Width: 0.75, Color: "2E75B6"}, Shading: "DDEBF7"}
	pb.On = [6]bool{true, true, true, true, true, true}
	e.SetParaBorderBox(pb)
	p := e.Para(0)
	for edge, b := range p.Props.Borders {
		if b == nil || b.Width != 0.75 || b.Color != "2E75B6" || b.Space == 0 {
			t.Errorf("paragraph edge %d: %+v", edge, b)
		}
	}
	if got := e.ParaBorderBox(); got.Shading != "DDEBF7" || !got.On[EdgeLeft] || got.On[EdgeInsideH] {
		t.Errorf("paragraph read back %+v", got)
	}
}

// TestTableStyle applies Grid Table 4 Accent 1: the header row gets the
// accent shading and white bold text, the body rows alternate bands, and
// turning Banded Rows off and Total Row on changes which cells get what.
func TestTableStyle(t *testing.T) {
	e, _ := gridTable(t, 4, 2)
	e.Doc.Body[0].(*Table).Rows[1].Cells[0].Shading = "123456" // cleared by the style
	if !e.SetTableStyle("Grid Table 4 Accent 1") {
		t.Fatal("SetTableStyle refused")
	}
	tb := e.Doc.Body[0].(*Table)
	if e.TableStyleName() != "Grid Table 4 Accent 1" || tb.Look != LookDefault || !tb.Borders {
		t.Fatalf("style %q look %x borders %v", e.TableStyleName(), tb.Look, tb.Borders)
	}
	if tb.Rows[1].Cells[0].Shading != "" {
		t.Error("the cell's own shading was kept")
	}
	head := e.Doc.TableCellLook(tb, 0, 1, 1)
	if head.Shading != "4472C4" || head.Run.Bold != On || head.Run.Color != "FFFFFF" {
		t.Errorf("header %+v", head)
	}
	if b := head.Borders[EdgeTop]; b == nil || b.Color != "4472C4" {
		t.Errorf("header top %+v", b)
	}
	band1, band2 := e.Doc.TableCellLook(tb, 1, 1, 1), e.Doc.TableCellLook(tb, 2, 1, 1)
	if band1.Shading != "D9E2F3" || band2.Shading != "" {
		t.Errorf("bands %q %q", band1.Shading, band2.Shading)
	}
	if first := e.Doc.TableCellLook(tb, 2, 0, 0); first.Run.Bold != On {
		t.Error("first column not bold")
	}
	e.ToggleTableLook(LookNoHBand)
	e.ToggleTableLook(LookLastRow)
	tb = e.Doc.Body[0].(*Table)
	if l := e.Doc.TableCellLook(tb, 1, 1, 1); l.Shading != "" {
		t.Errorf("banding off, still shaded %q", l.Shading)
	}
	if l := e.Doc.TableCellLook(tb, 3, 1, 1); l.Run.Bold != On || l.Borders[EdgeTop] == nil || l.Borders[EdgeTop].Width != 1.5 {
		t.Errorf("total row %+v", l)
	}
	e.Undo()
	e.Undo()
	e.Undo()
	if tb := e.Doc.Body[0].(*Table); tb.Rows[1].Cells[0].Shading != "123456" {
		t.Error("undo didn't bring the shading back")
	}
	n := 0
	for _, name := range e.Doc.TableStyleNames() {
		if name == "Grid Table 4 Accent 1" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("gallery lists the style %d times", n)
	}
}
