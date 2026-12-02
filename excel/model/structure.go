// Structural edits: inserting and deleting rows and columns moves the
// cells and everything positioned by row or column (sizes, merged cells,
// frozen panes, spill areas). Formula text is not touched here; see
// formula.AdjustRows. Also deep copies of sheets and workbooks.

package model

import (
	"maps"
	"slices"

	"officelite/excel"
)

// InsertRows inserts n empty rows before row at. Cells pushed past
// excel.MaxRows are dropped.
func (s *Sheet) InsertRows(at, n int) {
	if n <= 0 || at >= excel.MaxRows {
		return
	}
	if at < len(s.rows) {
		s.rows = slices.Insert(s.rows, at, make([][]Cell, n)...)
		if len(s.rows) > excel.MaxRows {
			s.rows = s.rows[:excel.MaxRows]
		}
	}
	s.RowHeight = shiftKeys(s.RowHeight, at, n)
	s.shift(true, at, n)
}

// DeleteRows deletes rows at..at+n-1, moving the rows below up.
func (s *Sheet) DeleteRows(at, n int) {
	if n <= 0 {
		return
	}
	s.clearOrphanSpills(true, at, n)
	if at < len(s.rows) {
		s.rows = slices.Delete(s.rows, at, min(at+n, len(s.rows)))
	}
	s.RowHeight = shiftKeys(s.RowHeight, at, -n)
	s.shift(true, at, -n)
}

// InsertCols inserts n empty columns before column at. Cells pushed past
// excel.MaxCols are dropped.
func (s *Sheet) InsertCols(at, n int) {
	if n <= 0 || at >= excel.MaxCols {
		return
	}
	for i, r := range s.rows {
		if at < len(r) {
			r = slices.Insert(r, at, make([]Cell, n)...)
			s.rows[i] = r[:min(len(r), excel.MaxCols)]
		}
	}
	s.ColWidth = shiftKeys(s.ColWidth, at, n)
	s.shift(false, at, n)
}

// DeleteCols deletes columns at..at+n-1, moving the columns to the right
// left.
func (s *Sheet) DeleteCols(at, n int) {
	if n <= 0 {
		return
	}
	s.clearOrphanSpills(false, at, n)
	for i, r := range s.rows {
		if at < len(r) {
			s.rows[i] = slices.Delete(r, at, min(at+n, len(r)))
		}
	}
	s.ColWidth = shiftKeys(s.ColWidth, at, -n)
	s.shift(false, at, -n)
}

// ShiftIndex moves a row or column index for an insertion (n > 0) of n
// entries before at, or a deletion (n < 0) of entries at..at-n-1. It
// reports false for a deleted index.
func ShiftIndex(i, at, n int) (int, bool) {
	switch {
	case i < at:
		return i, true
	case n > 0:
		return i + n, true
	case i < at-n:
		return at, false
	default:
		return i + n, true
	}
}

// ShiftSpan moves the span lo..hi like ShiftIndex, clipping it when part
// of it is deleted. It reports false when all of it is.
func ShiftSpan(lo, hi, at, n int) (int, int, bool) {
	l, lok := ShiftIndex(lo, at, n)
	h, hok := ShiftIndex(hi, at, n)
	if !hok {
		h = at - 1
	}
	if !lok {
		l = at
	}
	return l, h, l <= h
}

// shiftKeys returns m re-keyed by ShiftIndex, dropping deleted keys.
func shiftKeys(m map[int]float32, at, n int) map[int]float32 {
	out := make(map[int]float32, len(m))
	for k, v := range m {
		if k2, ok := ShiftIndex(k, at, n); ok {
			out[k2] = v
		}
	}
	return out
}

// shiftRange moves r along rows or columns; false if it was deleted or
// pushed off the sheet. An insertion clips the part pushed past the
// sheet's last row (column), so a whole-column range stays one.
func shiftRange(r Range, rows bool, at, n int) (Range, bool) {
	var ok bool
	if rows {
		r.R1, r.R2, ok = ShiftSpan(r.R1, r.R2, at, n)
		r.R2 = min(r.R2, excel.MaxRows-1)
		ok = ok && r.R1 <= r.R2
	} else {
		r.C1, r.C2, ok = ShiftSpan(r.C1, r.C2, at, n)
		r.C2 = min(r.C2, excel.MaxCols-1)
		ok = ok && r.C1 <= r.C2
	}
	return r, ok
}

// shift moves everything but the cells and sizes for inserted or deleted
// rows (columns): merges, spill areas, notes and links, the AutoFilter,
// validations, the outline, pivot tables, charts and frozen panes.
func (s *Sheet) shift(rows bool, at, n int) {
	merges := s.Merges[:0]
	for _, m := range s.Merges {
		if m, ok := shiftRange(m, rows, at, n); ok && (m.R1 != m.R2 || m.C1 != m.C2) {
			merges = append(merges, m)
		}
	}
	s.Merges = merges

	spills := make(map[[2]int]Range, len(s.Spills))
	for a, rng := range s.Spills {
		i := a[1]
		if rows {
			i = a[0]
		}
		limit := excel.MaxCols
		if rows {
			limit = excel.MaxRows
		}
		i2, ok := ShiftIndex(i, at, n)
		if !ok || i2 >= limit {
			continue // deleted, or pushed off the sheet with its cell
		}
		if rows {
			a[0] = i2
		} else {
			a[1] = i2
		}
		if rng, ok := shiftRange(rng, rows, at, n); ok {
			spills[a] = rng
		}
	}
	s.Spills = spills
	s.shiftAnnots(rows, at, n)
	s.shiftFilter(rows, at, n)
	s.shiftValidations(rows, at, n)
	s.shiftOutline(rows, at, n)
	s.shiftPivots(rows, at, n)
	s.shiftCharts(rows, at, n)
	s.shiftPictures(rows, at, n)

	freeze := &s.FreezeCols
	if rows {
		freeze = &s.FreezeRows
	}
	if *freeze > at {
		if n > 0 {
			*freeze += n
		} else {
			*freeze -= min(-n, *freeze-at)
		}
	}
}

// clearOrphanSpills empties the spilled values of formulas about to be
// deleted.
func (s *Sheet) clearOrphanSpills(rows bool, at, n int) {
	for a, rng := range s.Spills {
		i := a[1]
		if rows {
			i = a[0]
		}
		if i < at || i >= at+n {
			continue
		}
		for r := rng.R1; r <= rng.R2; r++ {
			for c := rng.C1; c <= rng.C2; c++ {
				if cell := s.Get(r, c); cell.Formula == "" && cell.Kind != KindEmpty {
					s.Set(r, c, Cell{Style: cell.Style})
				}
			}
		}
		delete(s.Spills, a)
	}
}

// SpillAnchor returns the dynamic-array formula cell whose result spilled
// into row, col (not counting the formula's own cell).
func (s *Sheet) SpillAnchor(row, col int) (r, c int, ok bool) {
	for a, rng := range s.Spills {
		if rng.Contains(row, col) && a != [2]int{row, col} {
			return a[0], a[1], true
		}
	}
	return 0, 0, false
}

// Clone returns a deep copy of the workbook, for writing it in the
// background (AutoRecover) while editing goes on. The theme is shared:
// editing doesn't change it.
func (wb *Workbook) Clone() *Workbook {
	c := *wb
	c.Sheets = make([]*Sheet, len(wb.Sheets))
	for i, sh := range wb.Sheets {
		c.Sheets[i] = sh.Clone()
	}
	c.Styles = slices.Clone(wb.Styles)
	c.Warnings = slices.Clone(wb.Warnings)
	c.Names = slices.Clone(wb.Names)
	return &c
}

// Clone returns a deep copy of the sheet.
func (s *Sheet) Clone() *Sheet {
	c := *s
	c.rows = make([][]Cell, len(s.rows))
	for i, r := range s.rows {
		c.rows[i] = slices.Clone(r)
	}
	c.ColWidth = cloneMap(s.ColWidth)
	c.RowHeight = cloneMap(s.RowHeight)
	c.Merges = slices.Clone(s.Merges)
	c.Spills = make(map[[2]int]Range, len(s.Spills))
	for k, v := range s.Spills {
		c.Spills[k] = v
	}
	c.Notes = maps.Clone(s.Notes)
	c.Links = maps.Clone(s.Links)
	c.AutoFilter = s.AutoFilter.Clone()
	c.Filtered = cloneFiltered(s.Filtered)
	c.Validations = CloneValidations(s.Validations)
	c.Outline = s.Outline.Clone()
	c.Pivots = ClonePivots(s.Pivots)
	c.Charts = CloneCharts(s.Charts)
	c.ChartSheet = s.ChartSheet.Clone()
	c.Pictures = ClonePictures(s.Pictures)
	return &c
}

// cloneMap copies m; nil becomes an empty map.
func cloneMap(m map[int]float32) map[int]float32 {
	out := make(map[int]float32, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
