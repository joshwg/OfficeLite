// Table styles: the borders, shading and character formatting a table
// style gives the whole table and its conditional regions (header row,
// total row, first and last columns, banded rows and columns), which of
// those regions a table turns on (Word's Table Style Options, tblLook),
// how a cell's look is worked out from them, and the commands that apply
// a style and change the options.

package model

import (
	"slices"
	"strings"
)

// Table style regions, in Word's order of precedence: a later region's
// formatting wins over an earlier one's in a cell both cover.
const (
	RegionWhole = iota
	RegionBand1Vert
	RegionBand2Vert
	RegionBand1Horz
	RegionBand2Horz
	RegionFirstCol
	RegionLastCol
	RegionFirstRow
	RegionLastRow
	NumRegions
)

// RegionNames are the regions' names in .docx (w:tblStylePr w:type).
var RegionNames = [NumRegions]string{"wholeTable", "band1Vert", "band2Vert", "band1Horz", "band2Horz",
	"firstCol", "lastCol", "firstRow", "lastRow"}

// TableRegion is the formatting a table style gives one region: borders
// on its outside edges (EdgeTop...) and between its cells (EdgeInsideH,
// EdgeInsideV), nil leaving an edge as it is, the cells' shading
// (RRGGBB, "" for none) and the text's character formatting.
type TableRegion struct {
	Borders [6]*Border
	Shading string
	Run     RunProps
}

// TableStyleProps is a table style's formatting by region (nil where
// the style gives a region none).
type TableStyleProps struct {
	Regions [NumRegions]*TableRegion
}

// Table Style Options (a table's Look, .docx's tblLook bits): which of
// its style's conditional regions a table shows.
const (
	LookFirstRow = 0x0020 // Header Row
	LookLastRow  = 0x0040 // Total Row
	LookFirstCol = 0x0080 // First Column
	LookLastCol  = 0x0100 // Last Column
	LookNoHBand  = 0x0200 // no Banded Rows
	LookNoVBand  = 0x0400 // no Banded Columns
	// LookDefault is a new table's: header row, first column and banded
	// rows, as Word's.
	LookDefault = 0x04A0
)

// LookOptions are the Table Style Options in Word's order, with the bit
// each sets and whether the bit turns the option off.
var LookOptions = []struct {
	Label string
	Bit   uint16
	Off   bool // the bit turns the option off (banding)
}{
	{"Header Row", LookFirstRow, false},
	{"Total Row", LookLastRow, false},
	{"Banded Rows", LookNoHBand, true},
	{"First Column", LookFirstCol, false},
	{"Last Column", LookLastCol, false},
	{"Banded Columns", LookNoVBand, true},
}

// CellLook is the formatting a cell gets from its table's style: its
// borders (nil where the style sets none), shading and character
// formatting; Regions has a bit for each region it is in (1 << Region...).
type CellLook struct {
	Borders [4]*Border
	Shading string
	Run     RunProps
	Regions uint16
}

// tableStyleRegions returns the regions of table style id (the default
// table style when id isn't one) merged down the styles it is based on.
func (s *StyleSheet) tableStyleRegions(id string) [NumRegions]*TableRegion {
	var out [NumRegions]*TableRegion
	for _, st := range s.chain(id, TableStyle) {
		if st.Table == nil {
			continue
		}
		for i, r := range st.Table.Regions {
			if r == nil {
				continue
			}
			if out[i] == nil {
				out[i] = &TableRegion{}
			}
			o := out[i]
			for e, b := range r.Borders {
				if b != nil {
					o.Borders[e] = b
				}
			}
			if r.Shading != "" {
				o.Shading = r.Shading
			}
			o.Run = o.Run.Merge(r.Run)
		}
	}
	return out
}

// TableCellLook returns the look of the cell in row r spanning grid
// columns g0 to g1 of t from its table style and Table Style Options.
// The style's whole-table borders count only when the table has borders
// (a table whose own borders are none keeps them off).
func (d *Document) TableCellLook(t *Table, r, g0, g1 int) CellLook {
	return d.TableLooker(t)(r, g0, g1)
}

// TableLooker returns TableCellLook for the cells of t, its style worked
// out once; it returns zero looks when the style has no regions.
func (d *Document) TableLooker(t *Table) func(r, g0, g1 int) CellLook {
	regions := d.Styles.tableStyleRegions(t.Style)
	nRows, nCols := len(t.Rows), len(gridWidths(t))
	if regions == ([NumRegions]*TableRegion{}) || nRows == 0 || nCols == 0 {
		return func(int, int, int) CellLook { return CellLook{} }
	}
	return func(r, g0, g1 int) CellLook { return cellLook(t, regions, nRows, nCols, r, g0, g1) }
}

// cellLook is TableCellLook with the style's regions and the table's
// size worked out.
func cellLook(t *Table, regions [NumRegions]*TableRegion, nRows, nCols, r, g0, g1 int) CellLook {
	var look CellLook
	type rect struct{ r0, r1, g0, g1 int }
	in := func(region int, rc rect) {
		reg := regions[region]
		if reg == nil {
			return
		}
		look.Regions |= 1 << region
		outer := [4]bool{EdgeTop: r == rc.r0, EdgeLeft: g0 <= rc.g0, EdgeBottom: r == rc.r1, EdgeRight: g1 >= rc.g1}
		for e := range 4 {
			b := reg.Borders[e]
			if !outer[e] {
				b = reg.Borders[EdgeInsideH]
				if e == EdgeLeft || e == EdgeRight {
					b = reg.Borders[EdgeInsideV]
				}
			}
			if region == RegionWhole && !t.Borders {
				b = nil
			}
			if b != nil {
				look.Borders[e] = b
			}
		}
		if reg.Shading != "" {
			look.Shading = reg.Shading
		}
		look.Run = look.Run.Merge(reg.Run)
	}
	lk := t.Look
	first, last := lk&LookFirstRow != 0, lk&LookLastRow != 0 && nRows > 1
	firstC, lastC := lk&LookFirstCol != 0, lk&LookLastCol != 0 && nCols > 1
	in(RegionWhole, rect{0, nRows - 1, 0, nCols - 1})
	if lk&LookNoVBand == 0 {
		band := g0
		if firstC {
			band--
		}
		if band >= 0 && !(firstC && g0 == 0) && !(lastC && g1 == nCols-1) {
			reg := RegionBand1Vert
			if band%2 == 1 {
				reg = RegionBand2Vert
			}
			in(reg, rect{0, nRows - 1, g0, g1})
		}
	}
	if lk&LookNoHBand == 0 {
		band := r
		if first {
			band--
		}
		if band >= 0 && !(first && r == 0) && !(last && r == nRows-1) {
			reg := RegionBand1Horz
			if band%2 == 1 {
				reg = RegionBand2Horz
			}
			in(reg, rect{r, r, 0, nCols - 1})
		}
	}
	if firstC && g0 == 0 {
		in(RegionFirstCol, rect{0, nRows - 1, 0, 0})
	}
	if lastC && g1 == nCols-1 {
		in(RegionLastCol, rect{0, nRows - 1, nCols - 1, nCols - 1})
	}
	if first && r == 0 {
		in(RegionFirstRow, rect{0, 0, 0, nCols - 1})
	}
	if last && r == nRows-1 {
		in(RegionLastRow, rect{nRows - 1, nRows - 1, 0, nCols - 1})
	}
	return look
}

// ResolveRunIn is ResolveRun for a run in a table cell whose style gives
// it cell (nil outside a table): the table style's character formatting
// comes after the document defaults and before the paragraph's style.
func (d *Document) ResolveRunIn(p *Paragraph, r *Run, cell *RunProps) RunProps {
	if cell == nil {
		return d.ResolveRun(p, r)
	}
	return d.resolveRun(p, r, d.Styles.DefaultRun.Merge(*cell))
}

// TableStyleNames are the table styles the Table tab's gallery offers,
// existing in the document or built in, in gallery order.
func (d *Document) TableStyleNames() []string {
	names := slices.Clone(BuiltinTableStyles)
	for _, st := range d.Styles.Styles {
		if st.Type == TableStyle && !st.Hidden && st.Table != nil && !slices.ContainsFunc(names, func(n string) bool {
			return strings.EqualFold(n, st.Name)
		}) {
			names = append(names, st.Name)
		}
	}
	return names
}

// TableStyleName is the name of the caret's table's style ("" when it
// has none or the caret isn't in a table).
func (e *Editor) TableStyleName() string {
	tl, ok := e.CellAt(e.Sel.Caret)
	if !ok {
		return ""
	}
	if st := e.Doc.Styles.Find(tl.Table.Style); st != nil {
		return st.Name
	}
	return ""
}

// TableLook is the Table Style Options of the caret's table.
func (e *Editor) TableLook() (uint16, bool) {
	tl, ok := e.CellAt(e.Sel.Caret)
	if !ok {
		return 0, false
	}
	return tl.Table.Look, true
}

// ensureTableStyle returns the ID of the table style named name, adding
// the built-in style of that name to the document when it has none.
func (e *Editor) ensureTableStyle(name string) (string, bool) {
	for _, st := range e.Doc.Styles.Styles {
		if st.Type == TableStyle && strings.EqualFold(st.Name, name) {
			if st.Table == nil {
				if b := BuiltinTableStyle(name); b != nil {
					st.Table = b.Table // a style the file named but didn't describe
				}
			}
			return st.ID, true
		}
	}
	st := BuiltinTableStyle(name)
	if st == nil {
		return "", false
	}
	for e.Doc.Styles.Find(st.ID) != nil {
		st.ID += "1"
	}
	e.Doc.Styles.Styles = append(e.Doc.Styles.Styles, st)
	return st.ID, true
}

// SetTableStyle gives the caret's table the table style named name (a
// built-in one is added to the document), clearing the cells' own
// borders and shading as Word's gallery does, as one undoable step.
func (e *Editor) SetTableStyle(name string) bool {
	if _, ok := e.CellAt(e.Sel.Caret); !ok {
		return false
	}
	defer e.Op("Table Style")()
	var ok bool
	done := e.tableEdit("table", func(tl TableLoc) {
		var id string
		if id, ok = e.ensureTableStyle(name); !ok {
			return
		}
		t := tl.Table
		t.Style = id
		t.Borders = false
		if r := e.Doc.Styles.tableStyleRegions(id)[RegionWhole]; r != nil {
			for _, b := range r.Borders {
				if b != nil && b.Width > 0 {
					t.Borders = true
				}
			}
		}
		if t.Look == 0 {
			t.Look = LookDefault
		}
		for _, row := range t.Rows {
			for _, c := range row.Cells {
				c.Borders, c.Shading = [4]*Border{}, ""
			}
		}
	})
	return done && ok
}

// ToggleTableLook turns Table Style Option bit (a Look... constant) of
// the caret's table on or off, as one undoable step.
func (e *Editor) ToggleTableLook(bit uint16) bool {
	defer e.Op("Table Style Options")()
	return e.tableEdit("table", func(tl TableLoc) {
		tl.Table.Look ^= bit
	})
}
