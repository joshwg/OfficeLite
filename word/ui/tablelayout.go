// The contextual Table tab, shown while the caret is in a table, as
// Word's Table Layout and Design tabs together: insert and delete rows
// and columns, Merge Cells and Split Cells…, the cells' vertical
// alignment, Table Properties…, the table styles and their options, the
// Borders gallery and Borders and Shading…, and Repeat Header Rows. Its
// menu lists
// the same commands; each change is one undo step.

package ui

import (
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"officelite/common/gui"
	"officelite/word"
	"officelite/word/model"
)

// tableTab is the Table ribbon's state.
type tableTab struct {
	ribbon                      gui.Ribbon
	insertDD, deleteDD, borders gui.DropDown
	merge, split, header        widget.Clickable
	props, distribute           widget.Clickable
	stylesDD, lookDD            gui.DropDown
	top, center, bottom         widget.Clickable
	tipsSet                     bool
}

// tableBorderWidth is the width, points, of the borders the Borders
// gallery draws: Word's default ½ pt.
const tableBorderWidth = 0.5

// tableInsertCmds are the Table tab's Insert gallery: rows and columns
// around the caret's cell.
func (d *window) tableInsertCmds() []layoutCmd {
	ed := d.ed
	return []layoutCmd{
		{gui.MenuItem{Label: "Insert Above", Tip: "Add a row above the current one."}, func() { ed.InsertRow(false) }},
		{gui.MenuItem{Label: "Insert Below", Tip: "Add a row below the current one."}, func() { ed.InsertRow(true) }},
		{gui.MenuItem{Label: "Insert Left", Tip: "Add a column to the left of the current one."}, func() { ed.InsertColumn(false) }},
		{gui.MenuItem{Label: "Insert Right", Tip: "Add a column to the right of the current one."}, func() { ed.InsertColumn(true) }},
	}
}

// tableDeleteCmds are the Table tab's Delete gallery.
func (d *window) tableDeleteCmds() []layoutCmd {
	ed := d.ed
	return []layoutCmd{
		{gui.MenuItem{Label: "Delete Rows", Tip: "Delete the selected rows."}, ed.DeleteRows},
		{gui.MenuItem{Label: "Delete Columns", Tip: "Delete the selected columns."}, ed.DeleteColumns},
		{gui.MenuItem{Label: "Delete Table", Tip: "Delete the whole table."}, ed.DeleteTable},
	}
}

// tableBorderCmds are the Borders gallery's commands, in Word's order.
func (d *window) tableBorderCmds() []layoutCmd {
	order := []model.BorderKind{model.BorderBottom, model.BorderTop, model.BorderLeft, model.BorderRight,
		model.BorderNone, model.BorderAll, model.BorderOutside, model.BorderInside, model.BorderInsideH, model.BorderInsideV}
	var cmds []layoutCmd
	for i, k := range order {
		if i == 4 || i == 8 {
			cmds = append(cmds, layoutCmd{item: gui.MenuItem{Separator: true}})
		}
		cmds = append(cmds, layoutCmd{gui.MenuItem{Label: model.BorderLabels[k], Tip: borderTip(k)},
			func() { d.ed.SetCellBorders(k, tableBorderWidth) }})
	}
	return append(cmds, layoutCmd{item: gui.MenuItem{Separator: true}},
		layoutCmd{gui.MenuItem{Label: "Borders and Shading…", Tip: "Choose the borders' width and color and the cells' shading."}, d.openBorders})
}

// borderTip is a Borders gallery entry's tip.
func borderTip(k model.BorderKind) string {
	switch k {
	case model.BorderNone:
		return "Take the borders off the selected cells."
	case model.BorderAll:
		return "Put a border on every edge of the selected cells."
	case model.BorderOutside:
		return "Put a border around the selected cells."
	case model.BorderInside:
		return "Put borders between the selected cells."
	case model.BorderInsideH:
		return "Put borders between the selected rows."
	case model.BorderInsideV:
		return "Put borders between the selected columns."
	}
	return "Put a border on the " + strings.ToLower(strings.TrimSuffix(model.BorderLabels[k], " Border")) + " of the selected cells."
}

// tableStyleCmds are the Table Styles gallery: the built-in styles and
// the document's own, the table's checked.
func (d *window) tableStyleCmds() []layoutCmd {
	cur := d.ed.TableStyleName()
	var cmds []layoutCmd
	for _, name := range d.doc.TableStyleNames() {
		cmds = append(cmds, layoutCmd{gui.MenuItem{Label: name, Checked: strings.EqualFold(name, cur),
			Tip: "Give the table the " + name + " style (its cells' own borders and shading are cleared)."},
			func() { d.ed.SetTableStyle(name) }})
	}
	return cmds
}

// tableLookCmds are the Table Style Options: which parts of the table
// its style sets apart, each checked when on.
func (d *window) tableLookCmds() []layoutCmd {
	look, _ := d.ed.TableLook()
	var cmds []layoutCmd
	for _, o := range model.LookOptions {
		on := look&o.Bit != 0 != o.Off
		cmds = append(cmds, layoutCmd{gui.MenuItem{Label: o.Label, Checked: on,
			Tip: "Show or hide the table style's formatting for the " + strings.ToLower(o.Label) + "."},
			func() { d.ed.ToggleTableLook(o.Bit) }})
	}
	return cmds
}

// tableAlignCmds are the cell alignment commands, the caret's cell's
// checked.
func (d *window) tableAlignCmds() []layoutCmd {
	cur := d.ed.CellVAlign()
	names := [...]string{"Align Top", "Align Center", "Align Bottom"}
	tips := [...]string{"top", "middle", "bottom"}
	var cmds []layoutCmd
	for v := range int8(3) {
		cmds = append(cmds, layoutCmd{gui.MenuItem{Label: names[v], Checked: cur == v,
			Tip: "Put the text at the " + tips[v] + " of the selected cells."}, func() { d.ed.SetCellVAlign(v) }})
	}
	return cmds
}

// tableCmds lists the Table menu's commands: Select Table, the Insert
// and Delete galleries, Merge and Split, the alignments, the borders and
// Repeat Header Rows, a separator between the groups.
func (d *window) tableCmds() []layoutCmd {
	ed := d.ed
	sep := layoutCmd{item: gui.MenuItem{Separator: true}}
	cmds := []layoutCmd{{gui.MenuItem{Label: "Select Table", Tip: "Select the whole table."}, ed.SelectTable}, sep}
	cmds = append(cmds, d.tableInsertCmds()...)
	cmds = append(cmds, sep)
	cmds = append(cmds, d.tableDeleteCmds()...)
	cmds = append(cmds, sep,
		layoutCmd{gui.MenuItem{Label: "Merge Cells", Disabled: !ed.CanMergeCells(), Tip: "Join the selected cells into one."},
			func() { ed.MergeCells() }},
		layoutCmd{gui.MenuItem{Label: "Split Cells…", Tip: "Split the current cell into several rows or columns."}, d.openSplitCells},
		sep,
		layoutCmd{gui.MenuItem{Label: "Distribute Columns", Tip: "Make the selected columns (or all of them) the same width."},
			func() { ed.DistributeColumns() }},
		layoutCmd{gui.MenuItem{Label: "Table Properties…", Tip: "Set exact column widths, row heights and the table's alignment."}, d.openTableProps},
		sep)
	cmds = append(cmds, d.tableAlignCmds()...)
	cmds = append(cmds, sep)
	cmds = append(cmds, d.tableStyleCmds()...)
	cmds = append(cmds, sep)
	cmds = append(cmds, d.tableLookCmds()...)
	cmds = append(cmds, sep)
	cmds = append(cmds, d.tableBorderCmds()...)
	return append(cmds, sep,
		layoutCmd{gui.MenuItem{Label: "Repeat Header Rows", Checked: ed.HeaderRowsOn(),
			Tip: "Repeat the table's first rows at the top of each page it goes on to."}, func() { ed.ToggleHeaderRows() }})
}

// tableMenus is the contextual Table tab, shown while the caret is in a
// table (none while a header is edited); leaving the table goes back to
// Home.
func (d *window) tableMenus() []gui.Menu {
	if d.hf.on || !d.ed.InTable() {
		if d.tab == tabTable {
			d.tab = tabHome
		}
		return nil
	}
	cmds := d.tableCmds()
	items := make([]gui.MenuItem, len(cmds))
	for i, c := range cmds {
		items[i] = c.item
	}
	return []gui.Menu{{Label: "Table", Tab: true, Selected: d.tab == tabTable, Items: items}}
}

// tableChosen runs Table menu item i.
func (d *window) tableChosen(item int) {
	runOf(d.tableCmds())(item)
}

// tableRibbon draws the Table ribbon: Rows & Columns, Merge, Alignment,
// Cell Size, Table Styles, Borders and Data (Repeat Header Rows) groups.
func (d *window) tableRibbon(gtx layout.Context) layout.Dimensions {
	l := &d.tbl
	if !l.tipsSet {
		gui.SetTip(&l.insertDD, "Insert", "", "Add rows or columns next to the current cell.")
		gui.SetTip(&l.deleteDD, "Delete", "", "Delete rows, columns or the whole table.")
		gui.SetTip(&l.merge, "Merge Cells", "", "Join the selected cells into one.")
		gui.SetTip(&l.split, "Split Cells", "", "Split the current cell into several rows or columns.")
		gui.SetTip(&l.top, "Align Top", "", "Put the text at the top of the selected cells.")
		gui.SetTip(&l.center, "Align Center", "", "Put the text in the middle of the selected cells.")
		gui.SetTip(&l.bottom, "Align Bottom", "", "Put the text at the bottom of the selected cells.")
		gui.SetTip(&l.borders, "Borders", "", "Choose which edges of the selected cells have borders.")
		gui.SetTip(&l.header, "Repeat Header Rows", "", "Repeat the table's first rows at the top of each page it goes on to.")
		gui.SetTip(&l.props, "Table Properties", "", "Set exact column widths, row heights and the table's alignment.")
		gui.SetTip(&l.distribute, "Distribute Columns", "", "Make the selected columns (or all of them) the same width.")
		gui.SetTip(&l.stylesDD, "Table Styles", "", "Give the table a style: its borders, shading and header formatting.")
		gui.SetTip(&l.lookDD, "Table Style Options", "", "Choose which parts of the table its style sets apart: header row, total row, banding and the first and last columns.")
		l.tipsSet = true
	}
	ed := d.ed
	k := &gui.RibbonKit{Th: d.th, Op: ed.Op}
	k.Click(gtx, &l.merge, func() { ed.MergeCells() })
	k.Click(gtx, &l.split, d.openSplitCells)
	k.Click(gtx, &l.header, func() { ed.ToggleHeaderRows() })
	k.Click(gtx, &l.props, d.openTableProps)
	k.Click(gtx, &l.distribute, func() { ed.DistributeColumns() })
	for v, b := range []*widget.Clickable{&l.top, &l.center, &l.bottom} {
		k.Click(gtx, b, func() { ed.SetCellVAlign(int8(v)) })
	}
	ins, del, brd := d.tableInsertCmds(), d.tableDeleteCmds(), d.tableBorderCmds()
	sty, lk := d.tableStyleCmds(), d.tableLookCmds()
	va := ed.CellVAlign()
	groups := []gui.RibbonGroup{
		{Caption: "Rows & Columns", Content: gui.RibbonSide(2,
			k.BigDrop(&l.insertDD, gui.IconInsertCells, "Insert", galleryOf(ins), 200, runOf(ins)),
			k.BigDrop(&l.deleteDD, gui.IconDeleteCells, "Delete", galleryOf(del), 200, runOf(del)),
		)},
		{Caption: "Merge", Content: gui.RibbonSide(2,
			k.BigBtn(&l.merge, gui.IconMerge, "Merge Cells", false),
			k.BigBtn(&l.split, gui.IconGrid, "Split Cells", false),
		)},
		{Caption: "Cell Size", Content: gui.RibbonSide(2,
			k.BigBtn(&l.props, gui.IconTableProps, "Properties", false),
			k.BigBtn(&l.distribute, gui.IconDistribute, "Distribute", false),
		)},
		{Caption: "Alignment", Content: gui.RibbonStack(
			gui.RibbonRow(k.Btn(&l.top, gui.IconVAlignTop, va == 0), k.Btn(&l.center, gui.IconVAlignMid, va == 1),
				k.Btn(&l.bottom, gui.IconVAlignBot, va == 2)),
		)},
		{Caption: "Table Styles", Content: gui.RibbonSide(2,
			k.BigDrop(&l.stylesDD, gui.IconTableStyles, "Styles", galleryOf(sty), 220, runOf(sty)),
			k.BigDrop(&l.lookDD, gui.IconStyleOptions, "Options", galleryOf(lk), 180, runOf(lk)),
		)},
		{Caption: "Borders", Content: gui.RibbonSide(2,
			k.BigDrop(&l.borders, gui.IconBorderAll, "Borders", galleryOf(brd), 260, runOf(brd)),
		)},
		{Caption: "Data", Content: gui.RibbonSide(2, // the button's tip gives Word's full name
			k.BigBtn(&l.header, gui.IconFieldHeaders, "Header Rows", ed.HeaderRowsOn()),
		)},
	}
	dims := l.ribbon.Layout(gtx, d.th, groups...)
	if k.Did {
		d.edited()
	}
	return dims
}

// Split Cells dialog.

// splitDialog is the Split Cells dialog's state: the numbers of columns
// and rows as typed.
type splitDialog struct {
	open       bool
	cols, rows widget.Editor
	ok, cancel widget.Clickable
	err        string
	tag        int
}

// openSplitCells shows the Split Cells dialog: 2 columns, 1 row, as Word
// starts it.
func (d *window) openSplitCells() {
	s := &d.split
	for _, ed := range []*widget.Editor{&s.cols, &s.rows} {
		ed.SingleLine, ed.Submit = true, true
	}
	s.cols.SetText("2")
	s.rows.SetText("1")
	s.err, s.open = "", true
}

// applySplitDialog reads the dialog's numbers and splits the cell,
// reporting false (with the dialog's error set) when they can't be used.
func (d *window) applySplitDialog() bool {
	s := &d.split
	c, err1 := strconv.Atoi(strings.TrimSpace(s.cols.Text()))
	r, err2 := strconv.Atoi(strings.TrimSpace(s.rows.Text()))
	s.err = ""
	switch {
	case err1 != nil || err2 != nil || c < 1 || r < 1:
		s.err = "The numbers of columns and rows must be whole numbers, 1 or more."
	case c > word.MaxTableSize || r > word.MaxTableRows:
		s.err = "That's more columns or rows than a table can have."
	case c*r == 1:
		s.err = "Split into more than one column or row."
	case !d.ed.SplitCells(c, r):
		s.err = "The number of rows must divide the rows the cell spans."
	}
	if s.err != "" {
		return false
	}
	d.edited()
	return true
}

// layout draws the dialog and handles its input.
func (s *splitDialog) layout(gtx layout.Context, d *window) {
	submit := submitted(gtx, &s.cols, &s.rows)
	for s.ok.Clicked(gtx) {
		submit = true
	}
	if submit && d.applySplitDialog() {
		d.closeDialog(&s.open)
		return
	}
	for s.cancel.Clicked(gtx) {
		d.closeDialog(&s.open)
		return
	}
	th := d.th
	gui.Modal(gtx, &s.tag, 340, func(gtx layout.Context) layout.Dimensions {
		kids := []layout.FlexChild{dialogTitle(th, "Split Cells"),
			field(th, "Number of columns:", &s.cols, 80),
			field(th, "Number of rows:", &s.rows, 80),
			layout.Rigid(th.Label(12, "The cell's text stays in the first new cell.", gui.MutedText, font.Normal).Layout),
		}
		kids = append(kids, errorRow(th, s.err)...)
		kids = append(kids, okCancel(th, &s.ok, &s.cancel))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}
