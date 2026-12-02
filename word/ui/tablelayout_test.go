// Tests for the contextual Table tab: shown only in a table, merging and
// splitting cells, borders, alignment and Repeat Header Rows from its
// menu, and the Split Cells dialog.

package ui

import (
	"testing"

	"officelite/common/gui"
	"officelite/word/model"
)

// tableItem returns the index of the Table menu item labeled label.
func tableItem(t *testing.T, d *window, label string) int {
	t.Helper()
	ms := d.menus()
	if len(ms) <= menuTable {
		t.Fatal("no Table tab")
	}
	for i, it := range ms[menuTable].Items {
		if it.Label == label {
			return i
		}
	}
	t.Fatalf("no Table item %q", label)
	return -1
}

// TestTableTab checks that the Table tab shows only in a table, merges
// two selected cells, splits one from the dialog, sets borders, aligns
// cells and repeats the header row, and goes back to Home outside it.
func TestTableTab(t *testing.T) {
	h := newHarness(t)
	d := h.d
	h.typeText("Before")
	if len(d.menus()) > menuTable {
		t.Fatal("Table tab outside a table")
	}
	d.ed.InsertTable(2, 3)
	h.frame()
	d.menuChosen(gui.MenuEvent{Menu: menuTable, Item: gui.MenuTab})
	h.frame()
	if d.tab != tabTable || !d.menus()[menuTable].Selected {
		t.Fatalf("tab %d after clicking Table", d.tab)
	}
	choose := func(label string) {
		d.menuChosen(gui.MenuEvent{Menu: menuTable, Item: tableItem(t, d, label)})
		h.frame()
	}
	tb := func() *model.Table {
		for _, b := range d.doc.Body {
			if t, ok := b.(*model.Table); ok {
				return t
			}
		}
		t.Fatal("no table")
		return nil
	}

	if d.menus()[menuTable].Items[tableItem(t, d, "Merge Cells")].Disabled != true {
		t.Error("Merge Cells enabled for one cell")
	}
	a, _, _ := d.ed.CellBounds(tb().Rows[0].Cells[0])
	b, _, _ := d.ed.CellBounds(tb().Rows[0].Cells[1])
	d.ed.SetCaret(a, false)
	d.ed.SetCaret(b, true)
	choose("Merge Cells")
	if row := tb().Rows[0]; len(row.Cells) != 2 || row.Cells[0].Span != 2 {
		t.Fatalf("merge: %d cells", len(row.Cells))
	}
	if got := d.ed.UndoLabels(); len(got) == 0 || got[0] != "Merge Cells" {
		t.Errorf("undo labels %q", got)
	}

	c, _, _ := d.ed.CellBounds(tb().Rows[1].Cells[2])
	d.ed.SetCaret(c, false)
	choose("Split Cells…")
	s := &d.split
	if !s.open {
		t.Fatal("Split Cells didn't open")
	}
	s.cols.SetText("0")
	if d.applySplitDialog() || s.err == "" {
		t.Error("0 columns were taken")
	}
	s.cols.SetText("2")
	s.rows.SetText("1")
	if !d.applySplitDialog() || len(tb().Rows[1].Cells) != 4 {
		t.Fatalf("split: %s, %d cells", s.err, len(tb().Rows[1].Cells))
	}

	choose("Outside Borders")
	if bd := tb().Rows[1].Cells[2].Borders[model.EdgeTop]; bd == nil || bd.Width != tableBorderWidth {
		t.Errorf("outside border: %+v", bd)
	}
	choose("Align Bottom")
	if tb().Rows[1].Cells[2].VAlign != 2 || !d.menus()[menuTable].Items[tableItem(t, d, "Align Bottom")].Checked {
		t.Error("cell not aligned to the bottom")
	}
	d.ed.SetCaret(a, false)
	choose("Repeat Header Rows")
	if !tb().Rows[0].Header || !d.menus()[menuTable].Items[tableItem(t, d, "Repeat Header Rows")].Checked {
		t.Error("header row not on")
	}

	d.ed.SetCaret(model.Pos{}, false) // "Before", above the table
	if d.ed.InTable() {
		t.Fatal("the first paragraph is in the table")
	}
	d.menus()
	if d.tab != tabHome || len(d.menus()) > menuTable {
		t.Errorf("outside the table: tab %d, %d menus", d.tab, len(d.menus()))
	}
}
