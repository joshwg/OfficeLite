// Table cell commands: Merge Cells, Split Cells, the Borders gallery,
// cell alignment and Repeat Header Rows. Each change is one undo step on
// the table the caret is in; the cells changed are those the selection
// covers (the caret's cell without one).

package model

import (
	"math"
	"slices"
	"sort"
)

// cellRect is a rectangle of a table's cells: rows r0..r1 and grid
// columns g0..g1, inclusive.
type cellRect struct{ r0, r1, g0, g1 int }

// cellSpan returns grid column g's cell in row r of t and the grid
// columns it covers, or ok false where the row has no cell there.
func cellSpan(t *Table, r, g int) (c *TableCell, from, to int, ok bool) {
	x := 0
	for _, c := range t.Rows[r].Cells {
		s := max(c.Span, 1)
		if g >= x && g < x+s {
			return c, x, x + s - 1, true
		}
		x += s
	}
	return nil, 0, 0, false
}

// mergeExtent returns the rows a vertical merge at grid column g through
// row r covers (r itself when the cell there isn't merged).
func mergeExtent(t *Table, r, g int) (top, bottom int) {
	top, bottom = r, r
	for top > 0 {
		c, _, _, ok := cellSpan(t, top, g)
		if !ok || c.VMerge != 2 {
			break
		}
		top--
	}
	for bottom+1 < len(t.Rows) {
		c, _, _, ok := cellSpan(t, bottom+1, g)
		if !ok || c.VMerge != 2 {
			break
		}
		bottom++
	}
	return top, bottom
}

// selectedCells returns the rectangle of cells the selection covers in
// the caret's table, widened until no cell (or vertical merge) straddles
// its edge; ok is false outside a table or where a row is too short to
// reach the rectangle.
func (e *Editor) selectedCells() (TableLoc, cellRect, bool) {
	tl, ok := e.CellAt(e.Sel.Caret)
	if !ok {
		return tl, cellRect{}, false
	}
	r0, r1, _ := e.selectedRows()
	g0, g1, _ := e.selectedGrid()
	if al, ok := e.CellAt(e.Sel.Anchor); !ok || al.Table != tl.Table {
		r0, r1 = tl.Row, tl.Row
	}
	t := tl.Table
	for changed := true; changed; {
		changed = false
		for r := r0; r <= r1; r++ {
			for g := g0; g <= g1; g++ {
				_, from, to, ok := cellSpan(t, r, g)
				if !ok {
					return tl, cellRect{}, false
				}
				top, bottom := mergeExtent(t, r, g)
				if from < g0 || to > g1 || top < r0 || bottom > r1 {
					g0, g1, r0, r1 = min(g0, from), max(g1, to), min(r0, top), max(r1, bottom)
					changed = true
				}
			}
		}
	}
	return tl, cellRect{r0, r1, g0, g1}, true
}

// cellsIn returns the distinct cells of rectangle cr, row by row.
func cellsIn(t *Table, cr cellRect) []*TableCell {
	var out []*TableCell
	for r := cr.r0; r <= cr.r1; r++ {
		for g := cr.g0; g <= cr.g1; {
			c, _, to, ok := cellSpan(t, r, g)
			if !ok {
				break
			}
			out = append(out, c)
			g = to + 1
		}
	}
	return out
}

// CanMergeCells reports whether the selection covers more than one cell
// of a table, so Merge Cells can join them.
func (e *Editor) CanMergeCells() bool {
	tl, cr, ok := e.selectedCells()
	if !ok {
		return false
	}
	n := 0
	for _, c := range cellsIn(tl.Table, cr) {
		if c.VMerge != 2 {
			n++
		}
	}
	return n > 1
}

// emptyBlock reports whether blocks hold nothing but one empty paragraph.
func emptyBlock(blocks []Block) bool {
	if len(blocks) != 1 {
		return false
	}
	p, ok := blocks[0].(*Paragraph)
	return ok && p.Len() == 0
}

// MergeCells joins the cells the selection covers into one, as Word's
// Merge Cells: the top-left cell spans the rectangle's columns (and,
// across rows, starts a vertical merge the rows below continue), and
// takes the text of every cell that has any, in reading order. It
// reports whether it merged anything.
func (e *Editor) MergeCells() bool {
	if !e.CanMergeCells() {
		return false
	}
	defer e.Op("Merge Cells")()
	tl, cr, _ := e.selectedCells()
	return e.tableEdit("table", func(_ TableLoc) {
		t := tl.Table
		cols := gridWidths(t)
		width := 0.0
		for g := cr.g0; g <= cr.g1 && g < len(cols); g++ {
			width += cols[g]
		}
		var text []Block
		for _, c := range cellsIn(t, cr) {
			if c.VMerge != 2 && !emptyBlock(c.Blocks) {
				text = append(text, c.Blocks...)
			}
		}
		var first *TableCell
		for r := cr.r0; r <= cr.r1; r++ {
			row := t.Rows[r]
			i := cellAtGrid(row, cr.g0)
			j := cellAtGrid(row, cr.g1)
			keep := row.Cells[i]
			if r == cr.r0 {
				first = keep
				if len(text) == 0 {
					text = keep.Blocks[:1]
				}
				keep.Blocks = text
				keep.VMerge = 0
				if cr.r1 > cr.r0 {
					keep.VMerge = 1
				}
			} else {
				keep.Blocks = emptyCellLike(keep).Blocks
				keep.VMerge = 2
			}
			keep.Span, keep.Width = cr.g1-cr.g0+1, width
			row.Cells = slices.Delete(row.Cells, i+1, j+1)
		}
		e.reindex()
		a, _, _ := e.CellBounds(first)
		e.Sel = Selection{a, a}
	})
}

// SplitCells splits the caret's cell into cols columns and rows rows, as
// Word's Split Cells. Its columns are split evenly: grid columns the cell
// spans are shared out when there are enough, else the table's grid is
// divided where the new cells' edges fall (other rows' cells span the
// new grid columns, so they stay as they were). A cell merged across
// rows splits into groups of those rows, so rows must divide them; an
// unmerged cell gets rows-1 new rows below its own, which the row's other
// cells continue into. The cell's text stays in the first new cell. It
// reports false when the numbers can't be used.
func (e *Editor) SplitCells(cols, rows int) bool {
	tl, ok := e.CellAt(e.Sel.Caret)
	if !ok || cols < 1 || rows < 1 || cols*rows == 1 {
		return false
	}
	t := tl.Table
	top, bottom := mergeExtent(t, tl.Row, tl.Grid)
	merged := bottom - top + 1
	if merged > 1 && merged%rows != 0 {
		return false
	}
	defer e.Op("Split Cells")()
	return e.tableEdit("table", func(_ TableLoc) {
		g := tl.Grid
		// The cells to split into columns: a stack of rows cells.
		stack := e.splitRows(t, top, bottom, g, rows)
		if cols > 1 {
			splitColumns(t, stack, cols)
		}
		e.reindex()
		a, _, _ := e.CellBounds(stack[0])
		e.Sel = Selection{a, a}
	})
}

// splitRows splits the cell at grid column g covering rows top..bottom of
// t into n cells stacked in rows, and returns them, top first.
func (e *Editor) splitRows(t *Table, top, bottom, g, n int) []*TableCell {
	first, _, _, _ := cellSpan(t, top, g)
	if n == 1 {
		return []*TableCell{first}
	}
	if merged := bottom - top + 1; merged > 1 {
		// A merged cell splits into groups of merged/n rows.
		per := merged / n
		var out []*TableCell
		for k := range n {
			r := top + k*per
			c, _, _, _ := cellSpan(t, r, g)
			c.VMerge = 0
			if per > 1 {
				c.VMerge = 1
			}
			if k > 0 {
				c.Blocks = emptyCellLike(first).Blocks
			}
			out = append(out, c)
		}
		return out
	}
	// An unmerged cell: new rows below it, the row's other cells merged
	// down into them.
	src := t.Rows[top]
	out := []*TableCell{first}
	for k := 1; k < n; k++ {
		nr := &TableRow{Height: src.Height, DocxXML: src.DocxXML}
		for _, c := range src.Cells {
			nc := emptyCellLike(c)
			nc.VMerge = 0
			if c != first {
				nc.VMerge = 2
				if c.VMerge == 0 {
					c.VMerge = 1
				}
			} else {
				out = append(out, nc)
			}
			nr.Cells = append(nr.Cells, nc)
		}
		t.Rows = slices.Insert(t.Rows, top+k, nr)
	}
	return out
}

// splitColumns splits each cell of stack (cells in different rows over
// the same grid columns) into n cells of equal width, adding grid columns
// to t where the new edges need them.
func splitColumns(t *Table, stack []*TableCell, n int) {
	cols := gridWidths(t)
	edges := make([]float64, len(cols)+1) // the grid's column edges
	for i, w := range cols {
		edges[i+1] = edges[i] + w
	}
	// Each cell's left and right edge, so spans can be recounted.
	type span struct{ x0, x1 float64 }
	at := map[*TableCell]span{}
	for _, row := range t.Rows {
		g := 0
		for _, c := range row.Cells {
			s := max(c.Span, 1)
			at[c] = span{edges[min(g, len(cols))], edges[min(g+s, len(cols))]}
			g += s
		}
	}
	box := at[stack[0]]
	cut := make([]float64, n+1)
	for k := range cut {
		cut[k] = box.x0 + (box.x1-box.x0)*float64(k)/float64(n)
	}
	// The new grid: the old edges and the cuts, those within a hair of
	// each other taken as one.
	all := append(slices.Clone(edges), cut...)
	sort.Float64s(all)
	grid := []float64{all[0]}
	for _, x := range all[1:] {
		if x-grid[len(grid)-1] > 0.5 {
			grid = append(grid, x)
		}
	}
	snap := func(x float64) int {
		best, bd := 0, math.Inf(1)
		for i, gx := range grid {
			if d := math.Abs(gx - x); d < bd {
				best, bd = i, d
			}
		}
		return best
	}
	for _, row := range t.Rows {
		var cells []*TableCell
		for _, c := range row.Cells {
			sp := at[c]
			if !slices.Contains(stack, c) {
				c.Span = max(snap(sp.x1)-snap(sp.x0), 1)
				cells = append(cells, c)
				continue
			}
			for k := range n {
				nc := c
				if k > 0 {
					nc = emptyCellLike(c)
					nc.VMerge = c.VMerge
				}
				nc.Span = max(snap(cut[k+1])-snap(cut[k]), 1)
				cells = append(cells, nc)
			}
		}
		row.Cells = cells
	}
	t.Columns = make([]float64, len(grid)-1)
	for i := range t.Columns {
		t.Columns[i] = grid[i+1] - grid[i]
	}
	fixCellWidths(t)
}

// BorderKind is a Borders gallery entry: which edges of the selected
// cells get a border (or lose theirs).
type BorderKind int8

const (
	BorderAll     BorderKind = iota // every edge
	BorderNone                      // no edges
	BorderOutside                   // the rectangle's outside edges
	BorderInside                    // the edges between its cells
	BorderTop                       // its top edge
	BorderBottom                    // its bottom edge
	BorderLeft                      // its left edge
	BorderRight                     // its right edge
	BorderInsideH                   // the edges between its rows
	BorderInsideV                   // the edges between its columns
)

// BorderLabels are the Borders gallery's labels, by BorderKind.
var BorderLabels = [...]string{
	BorderAll: "All Borders", BorderNone: "No Border", BorderOutside: "Outside Borders", BorderInside: "Inside Borders",
	BorderTop: "Top Border", BorderBottom: "Bottom Border", BorderLeft: "Left Border", BorderRight: "Right Border",
	BorderInsideH: "Inside Horizontal Border", BorderInsideV: "Inside Vertical Border",
}

// sideEdge is the edge each one-sided Borders gallery entry sets.
var sideEdge = map[BorderKind]int{BorderTop: EdgeTop, BorderBottom: EdgeBottom, BorderLeft: EdgeLeft, BorderRight: EdgeRight}

// SetCellBorders gives the selected cells' edges of kind k a single
// border of width points (½ pt is Word's default), or takes them away
// (BorderNone sets every edge to none). The cells across an edge get the
// same border on their side, so the edge looks the same from both.
func (e *Editor) SetCellBorders(k BorderKind, width float64) bool {
	tl, cr, ok := e.selectedCells()
	if !ok {
		return false
	}
	defer e.Op(BorderLabels[k])()
	return e.tableEdit("table", func(_ TableLoc) {
		paintCellEdges(tl.Table, cr, func(edge int, outer bool) (*Border, bool) {
			horiz := edge == EdgeTop || edge == EdgeBottom
			var on bool
			switch k {
			case BorderAll:
				on = true
			case BorderNone:
				on = false
			case BorderOutside:
				if !outer {
					return nil, false // the gallery adds these, it doesn't clear the others
				}
				on = true
			case BorderInside:
				if outer {
					return nil, false
				}
				on = true
			case BorderTop, BorderBottom, BorderLeft, BorderRight:
				if edge != sideEdge[k] || !outer {
					return nil, false
				}
				on = true
			case BorderInsideH:
				if !horiz || outer {
					return nil, false
				}
				on = true
			case BorderInsideV:
				if horiz || outer {
					return nil, false
				}
				on = true
			}
			if on {
				return &Border{Width: width}, true
			}
			return &Border{}, true
		})
	})
}

// paintCellEdges sets the edges of the cells in rectangle cr of t: decide
// returns the border for an edge (outer when it is on the rectangle's
// outside) and whether to set it. The cell across an outer edge gets the
// same border on its side, so the edge looks the same from both.
func paintCellEdges(t *Table, cr cellRect, decide func(edge int, outer bool) (*Border, bool)) {
	set := func(r, g, edge int, b *Border) {
		if r < 0 || r >= len(t.Rows) {
			return
		}
		if c, _, _, ok := cellSpan(t, r, g); ok {
			bb := *b
			c.Borders[edge] = &bb
		}
	}
	for r := cr.r0; r <= cr.r1; r++ {
		for g := cr.g0; g <= cr.g1; {
			_, from, to, ok := cellSpan(t, r, g)
			if !ok {
				break
			}
			outer := [4]bool{
				EdgeTop:    r == cr.r0,
				EdgeBottom: r == cr.r1,
				EdgeLeft:   from == cr.g0,
				EdgeRight:  to == cr.g1,
			}
			for edge := range 4 {
				b, ok := decide(edge, outer[edge])
				if !ok {
					continue
				}
				set(r, g, edge, b)
				switch edge {
				case EdgeTop:
					if r == cr.r0 {
						set(r-1, g, EdgeBottom, b)
					}
				case EdgeBottom:
					if r == cr.r1 {
						set(r+1, g, EdgeTop, b)
					}
				case EdgeLeft:
					if from > 0 {
						set(r, from-1, EdgeRight, b)
					}
				case EdgeRight:
					set(r, to+1, EdgeLeft, b)
				}
			}
			g = to + 1
		}
	}
}

// Edges of a selection of cells in the Borders and Shading dialog: the
// four outside edges (EdgeTop...) and these two inside ones.
const (
	EdgeInsideH = 4 // between the selected rows
	EdgeInsideV = 5 // between the selected columns
)

// BorderBox is the Borders and Shading dialog's settings: which edges
// have a border, the line they get, and the background (RRGGBB, "" for
// none).
type BorderBox struct {
	On      [6]bool // EdgeTop, EdgeLeft, EdgeBottom, EdgeRight, EdgeInsideH, EdgeInsideV
	Line    Border
	Shading string
}

// selectionCells returns the cells Borders and Shading applies to: the
// selected rectangle, or the caret's whole table.
func (e *Editor) selectionCells(wholeTable bool) (*Table, cellRect, bool) {
	tl, cr, ok := e.selectedCells()
	if !ok {
		return nil, cr, false
	}
	t := tl.Table
	if wholeTable {
		cr = cellRect{0, len(t.Rows) - 1, 0, len(gridWidths(t)) - 1}
	}
	return t, cr, true
}

// CellBorderBox reads the selected cells' (or whole table's) borders and
// shading for the dialog: an edge is on when its first cell's border is,
// the line is the first one found, and the shading the first cell's.
func (e *Editor) CellBorderBox(wholeTable bool) (BorderBox, bool) {
	t, cr, ok := e.selectionCells(wholeTable)
	if !ok {
		return BorderBox{}, false
	}
	var bb BorderBox
	found := false
	look := func(r, g, edge, slot int) {
		if r < 0 || r >= len(t.Rows) {
			return
		}
		c, _, _, ok := cellSpan(t, r, g)
		if !ok {
			return
		}
		b := c.Borders[edge]
		on := b != nil && b.Width > 0 || b == nil && t.Borders
		if on {
			bb.On[slot] = true
			if !found && b != nil {
				bb.Line, found = Border{Width: b.Width, Color: b.Color}, true
			}
		}
	}
	look(cr.r0, cr.g0, EdgeTop, EdgeTop)
	look(cr.r1, cr.g0, EdgeBottom, EdgeBottom)
	look(cr.r0, cr.g0, EdgeLeft, EdgeLeft)
	look(cr.r0, cr.g1, EdgeRight, EdgeRight)
	if cr.r1 > cr.r0 {
		look(cr.r0, cr.g0, EdgeBottom, EdgeInsideH)
	}
	if _, _, to, ok := cellSpan(t, cr.r0, cr.g0); ok && to < cr.g1 {
		look(cr.r0, cr.g0, EdgeRight, EdgeInsideV)
	}
	if !found {
		bb.Line = Border{Width: 0.5}
	}
	if c, _, _, ok := cellSpan(t, cr.r0, cr.g0); ok {
		bb.Shading = c.Shading
	}
	return bb, true
}

// SetCellBorderBox gives the selected cells (or the caret's whole table)
// the dialog's borders, each edge on or explicitly off, and shading, as
// one undo step.
func (e *Editor) SetCellBorderBox(bb BorderBox, wholeTable bool) bool {
	t, cr, ok := e.selectionCells(wholeTable)
	if !ok {
		return false
	}
	defer e.Op("Borders and Shading")()
	return e.tableEdit("table", func(_ TableLoc) {
		paintCellEdges(t, cr, func(edge int, outer bool) (*Border, bool) {
			slot := edge
			if !outer {
				slot = EdgeInsideV
				if edge == EdgeTop || edge == EdgeBottom {
					slot = EdgeInsideH
				}
			}
			if bb.On[slot] {
				l := bb.Line
				return &l, true
			}
			return &Border{}, true
		})
		for _, c := range cellsIn(t, cr) {
			c.Shading = bb.Shading
		}
	})
}

// ParaBorderBox reads the caret paragraph's borders and shading for the
// dialog (its own, over its style's).
func (e *Editor) ParaBorderBox() BorderBox {
	pp := e.Doc.ResolvePara(e.locs[e.Sel.Caret.Para].P)
	bb := BorderBox{Line: Border{Width: 0.5}}
	found := false
	for edge, b := range pp.Borders {
		if b != nil && b.Width > 0 {
			bb.On[edge] = true
			if !found {
				bb.Line, found = Border{Width: b.Width, Color: b.Color}, true
			}
		}
	}
	if pp.Shading != "auto" {
		bb.Shading = pp.Shading
	}
	return bb
}

// SetParaBorderBox gives the selected paragraphs the dialog's borders
// (the four outside edges; Word keeps a box around consecutive bordered
// paragraphs, as the layout draws them) and shading, as one undo step.
func (e *Editor) SetParaBorderBox(bb BorderBox) {
	defer e.Op("Borders and Shading")()
	e.FormatParas(func(p *Paragraph) {
		for edge := range 4 {
			l := bb.Line
			if !bb.On[edge] {
				l = Border{}
			} else if edge == EdgeTop || edge == EdgeBottom {
				l.Space = 1 // Word's 1 pt between the text and a top or bottom border
			} else {
				l.Space = 4 // and 4 pt beside it
			}
			p.Props.Borders[edge] = &l
		}
		e.shadePara(p, bb.Shading)
	})
}

// SetCellVAlign aligns the selected cells' text to their top (0), center
// (1) or bottom (2).
func (e *Editor) SetCellVAlign(v int8) bool {
	tl, cr, ok := e.selectedCells()
	if !ok {
		return false
	}
	defer e.Op("Cell Alignment")()
	return e.tableEdit("table", func(_ TableLoc) {
		for _, c := range cellsIn(tl.Table, cr) {
			c.VAlign = v
		}
	})
}

// CellVAlign is the caret's cell's vertical alignment (see SetCellVAlign),
// or -1 outside a table.
func (e *Editor) CellVAlign() int8 {
	tl, ok := e.CellAt(e.Sel.Caret)
	if !ok {
		return -1
	}
	return tl.Table.Rows[tl.Row].Cells[tl.Cell].VAlign
}

// HeaderRowsOn reports whether the caret's row repeats as a header row.
func (e *Editor) HeaderRowsOn() bool {
	tl, ok := e.CellAt(e.Sel.Caret)
	return ok && tl.Table.Rows[tl.Row].Header
}

// ToggleHeaderRows is Word's Repeat Header Rows: on, the table's rows
// from the first through the last selected one repeat at the top of each
// page the table goes on to; off (the caret's row already repeats), the
// selected rows and the header rows after them stop repeating.
func (e *Editor) ToggleHeaderRows() bool {
	r0, r1, ok := e.selectedRows()
	if !ok {
		return false
	}
	on := !e.HeaderRowsOn()
	defer e.Op("Repeat Header Rows")()
	return e.tableEdit("table", func(tl TableLoc) {
		t := tl.Table
		if on {
			for r := 0; r <= r1; r++ {
				t.Rows[r].Header = true
			}
			return
		}
		for r := r0; r < len(t.Rows) && (r <= r1 || t.Rows[r].Header); r++ {
			t.Rows[r].Header = false
		}
	})
}

// TableSize is what Table Properties shows and sets for the selection:
// the width of the selected grid columns (each), the height of the
// selected rows (at least, 0 for automatic) and the table's alignment.
type TableSize struct {
	ColWidth  float64
	RowHeight float64
	Align     Align
}

// TableSizeAt returns the table properties at the selection: the first
// selected column's width and row's height.
func (e *Editor) TableSizeAt() (TableSize, bool) {
	tl, ok := e.CellAt(e.Sel.Caret)
	g0, _, gok := e.selectedGrid()
	r0, _, rok := e.selectedRows()
	if !ok || !gok || !rok {
		return TableSize{}, false
	}
	cols := gridWidths(tl.Table)
	w := 0.0
	if g0 < len(cols) {
		w = cols[g0]
	}
	return TableSize{ColWidth: w, RowHeight: tl.Table.Rows[r0].Height, Align: tl.Table.Align}, true
}

// SetTableSize gives each selected grid column width s.ColWidth (when
// above 0), each selected row height s.RowHeight (at least; 0 for
// automatic, below 0 to leave it) and the table alignment s.Align, as
// one undoable step.
func (e *Editor) SetTableSize(s TableSize) bool {
	defer e.Op("Table Properties")()
	g0, g1, ok := e.selectedGrid()
	r0, r1, rok := e.selectedRows()
	if !ok || !rok {
		return false
	}
	return e.tableEdit("table", func(tl TableLoc) {
		t := tl.Table
		if s.ColWidth > 0 {
			cols := gridWidths(t)
			for g := g0; g <= g1 && g < len(cols); g++ {
				cols[g] = max(s.ColWidth, MinColumnWidth)
			}
			t.Columns = cols
			fixCellWidths(t)
		}
		if s.RowHeight >= 0 {
			for r := r0; r <= r1 && r < len(t.Rows); r++ {
				t.Rows[r].Height = s.RowHeight
				if s.RowHeight > 0 {
					t.Rows[r].Height = max(s.RowHeight, MinRowHeight)
				}
			}
		}
		t.Align = s.Align
		if s.Align != AlignLeft {
			t.Indent = 0
		}
	})
}

// DistributeColumns makes the selected grid columns (every column when
// the selection is in one) share their total width equally.
func (e *Editor) DistributeColumns() bool {
	defer e.Op("Distribute Columns")()
	g0, g1, ok := e.selectedGrid()
	if !ok {
		return false
	}
	return e.tableEdit("table", func(tl TableLoc) {
		t := tl.Table
		cols := gridWidths(t)
		if g0 == g1 {
			g0, g1 = 0, len(cols)-1
		}
		g1 = min(g1, len(cols)-1)
		total := 0.0
		for g := g0; g <= g1; g++ {
			total += cols[g]
		}
		for g := g0; g <= g1; g++ {
			cols[g] = total / float64(g1-g0+1)
		}
		t.Columns = cols
		fixCellWidths(t)
	})
}
