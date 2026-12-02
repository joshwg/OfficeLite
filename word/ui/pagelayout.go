// The Layout tab: its ribbon and menu, with the Page Setup group's
// galleries: Margins (Word's presets and the Custom Margins dialog),
// Orientation, Size (the common paper sizes and More Paper Sizes),
// Columns (Word's presets and More Columns) and Breaks (page, column and
// text-wrapping breaks, and section breaks). Page settings apply to the
// sections the selection touches (or, while a header is edited, to that
// page's section), or to the whole document from the dialogs.

package ui

import (
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"officelite/common/gui"
	"officelite/word"
	"officelite/word/model"
)

// Ribbon tabs (window.tab).
const (
	tabHome = iota
	tabLayout
	tabTable // the contextual Table tab (tablelayout.go)
)

// layoutTab is the Layout ribbon's state.
type layoutTab struct {
	ribbon                                          gui.Ribbon
	marginsDD, orientDD, sizeDD, columnsDD, breakDD gui.DropDown
	setupBtn                                        widget.Clickable // the Page Setup group's launcher
	tipsSet                                         bool
}

// layoutCmd is one Layout command: its menu item and what it does.
type layoutCmd struct {
	item gui.MenuItem
	run  func()
}

// layoutCmds lists the Layout commands in menu order: the Margins,
// Orientation, Size and Columns galleries' commands and the breaks, a
// separator between the groups, then Page Setup….
func (d *window) layoutCmds() []layoutCmd {
	sep := layoutCmd{item: gui.MenuItem{Separator: true}}
	var cmds []layoutCmd
	for i, g := range [][]layoutCmd{d.marginCmds(), d.orientCmds(), d.sizeCmds(), d.columnCmds(), d.breakMenuCmds()} {
		if i > 0 {
			cmds = append(cmds, sep)
		}
		cmds = append(cmds, g...)
	}
	return append(cmds, sep, layoutCmd{gui.MenuItem{Label: "Page Setup…",
		Tip: "Set the margins, orientation, paper size and header and footer distances."}, d.openPageSetup})
}

// marginCmds are the Margins gallery's commands: the presets, then
// Custom Margins….
func (d *window) marginCmds() []layoutCmd {
	var cmds []layoutCmd
	for _, p := range model.MarginPresets {
		cmds = append(cmds, layoutCmd{gui.MenuItem{Label: p.Name, Tip: marginSizes(p.Margins) + "."},
			func() { d.applyMargins(p.Margins, false) }})
	}
	return append(cmds, layoutCmd{item: gui.MenuItem{Separator: true}},
		layoutCmd{gui.MenuItem{Label: "Custom Margins…", Tip: "Type the top, bottom, left and right margins."}, d.openMargins})
}

// orientCmds are the Orientation gallery's commands, the changed
// sections' orientation checked.
func (d *window) orientCmds() []layoutCmd {
	land := d.layoutSection().Page.Landscape
	return []layoutCmd{
		{gui.MenuItem{Label: "Portrait", Checked: !land, Tip: "Make the pages taller than they are wide."},
			func() { d.setOrientation(false) }},
		{gui.MenuItem{Label: "Landscape", Checked: land, Tip: "Make the pages wider than they are tall."},
			func() { d.setOrientation(true) }},
	}
}

// sizeCmds are the Size gallery's commands: the paper sizes (the changed
// sections' checked), then More Paper Sizes….
func (d *window) sizeCmds() []layoutCmd {
	pg := d.layoutSection().Page
	var cmds []layoutCmd
	for _, z := range model.PaperSizes {
		cmds = append(cmds, layoutCmd{gui.MenuItem{Label: paperLabel(z), Checked: pg.SameSize(z.Width, z.Height),
			Tip: "Use " + z.Name + " paper."}, func() { d.applyPaperSize(z.Width, z.Height, false) }})
	}
	return append(cmds, layoutCmd{gui.MenuItem{Label: "More Paper Sizes…", Tip: "Type the paper's width and height."}, d.openPaperSize})
}

// columnCmds are the Columns gallery's commands: the presets (the changed
// sections' checked), then More Columns….
func (d *window) columnCmds() []layoutCmd {
	sec := d.layoutSection()
	tw := sec.Page.Width - sec.Page.MarginLeft - sec.Page.MarginRight
	var cmds []layoutCmd
	for _, c := range model.ColumnPresets {
		cmds = append(cmds, layoutCmd{gui.MenuItem{Label: columnLabel(c), Checked: c.Is(sec.Columns), Tip: columnTip(c)},
			func() { d.applyColumns(c.Columns(tw), false) }})
	}
	return append(cmds, layoutCmd{gui.MenuItem{Label: "More Columns…",
		Tip: "Set the number of columns, the space between them and a line between."}, d.openColumns})
}

// breakMenuCmds are the breaks as Layout menu commands.
func (d *window) breakMenuCmds() []layoutCmd {
	var cmds []layoutCmd
	for _, b := range d.breakCmds() {
		cmds = append(cmds, layoutCmd{gui.MenuItem{Label: b.label, Disabled: b.disabled, Tip: b.tip}, b.run})
	}
	return cmds
}

// breakCmd is one of the Breaks gallery's breaks.
type breakCmd struct {
	label, tip string
	section    bool // a section break (the gallery's second group)
	disabled   bool
	run        func()
}

// breakCmds are the Breaks gallery's commands: the page, column and
// text-wrapping breaks, then the section breaks. None but the
// text-wrapping break is offered in a header or footer, nor a section
// break in a table, as in Word.
func (d *window) breakCmds() []breakCmd {
	inHF, inTable := d.hf.on, d.ed.InTable()
	special := func(k model.RunKind) func() { return func() { d.ed.InsertSpecial(k) } }
	cmds := []breakCmd{
		{label: "Page Break", tip: "Start the next page here.", disabled: inHF, run: special(model.RunPageBreak)},
		{label: "Column Break", tip: "Start the next column here (the next page after the last column).", disabled: inHF,
			run: special(model.RunColumnBreak)},
		{label: "Text Wrapping Break", tip: "Start a new line in the same paragraph.", run: special(model.RunBreak)},
	}
	tips := [...]string{
		model.BreakNextPage:   "Start a new section on the next page.",
		model.BreakContinuous: "Start a new section on the same page.",
		model.BreakEvenPage:   "Start a new section on the next even-numbered page.",
		model.BreakOddPage:    "Start a new section on the next odd-numbered page.",
	}
	for _, k := range []model.SectionBreak{model.BreakNextPage, model.BreakContinuous, model.BreakEvenPage, model.BreakOddPage} {
		cmds = append(cmds, breakCmd{label: "Section Break (" + model.BreakLabels[k] + ")", tip: tips[k], section: true,
			disabled: inHF || inTable, run: func() { d.insertSectionBreak(k) }})
	}
	return cmds
}

// insertSectionBreak ends the section at the caret with a break of kind
// k, laying the pages out again (the new section has its own pages).
func (d *window) insertSectionBreak(k model.SectionBreak) {
	d.changeSections(func() { d.ed.InsertSectionBreak(k) })
}

// paperLabel is a paper size's name and measurements: Letter (8.5" × 11").
func paperLabel(z model.PaperSize) string {
	return z.Name + " (" + gui.FormatInches(z.Width) + " × " + gui.FormatInches(z.Height) + ")"
}

// columnLabel is a column preset's menu label.
func columnLabel(c model.ColumnPreset) string {
	switch {
	case c.Narrow == 0:
		return "Two Columns, Narrow Left"
	case c.Narrow == 1:
		return "Two Columns, Narrow Right"
	case c.N == 1:
		return "One Column"
	}
	return c.Name + " Columns"
}

// columnTip is a column preset's tip.
func columnTip(c model.ColumnPreset) string {
	switch {
	case c.Narrow == 0:
		return "Two columns, the left one half as wide as the right."
	case c.Narrow == 1:
		return "Two columns, the right one half as wide as the left."
	case c.N == 1:
		return "Put the text in one column."
	}
	return "Put the text in " + strconv.Itoa(c.N) + " columns of the same width."
}

// marginSizes spells out margins: 1" all sides, or 1" top/bottom,
// 0.75" left/right, or each side when they differ.
func marginSizes(m model.Margins) string {
	in := gui.FormatInches
	switch {
	case m.Top == m.Bottom && m.Left == m.Right && m.Top == m.Left:
		return in(m.Top) + " all sides"
	case m.Top == m.Bottom && m.Left == m.Right:
		return in(m.Top) + " top/bottom, " + in(m.Left) + " left/right"
	}
	return in(m.Top) + " top, " + in(m.Bottom) + " bottom, " + in(m.Left) + " left, " + in(m.Right) + " right"
}

// marginCustom is the index of Custom Margins… in the Layout menu and
// the Margins gallery.
var marginCustom = len(model.MarginPresets) + 1

// layoutMenu is the Layout menu-bar entry: a ribbon tab whose items are
// layoutCmds'.
func (d *window) layoutMenu() gui.Menu {
	cmds := d.layoutCmds()
	items := make([]gui.MenuItem, len(cmds))
	for i, c := range cmds {
		items[i] = c.item
	}
	return gui.Menu{Label: "Layout", Tab: true, Selected: d.tab == tabLayout, Items: items}
}

// layoutChosen runs Layout menu item i.
func (d *window) layoutChosen(item int) {
	if cmds := d.layoutCmds(); item >= 0 && item < len(cmds) && cmds[item].run != nil && !cmds[item].item.Disabled {
		cmds[item].run()
	}
}

// layoutSection is the first section the Layout commands change, whose
// settings the menu and galleries check.
func (d *window) layoutSection() *model.Section {
	first, _ := d.marginSections()
	secs := d.doc.Sections()
	return secs[min(max(first, 0), len(secs)-1)]
}

// marginSections returns the first and last sections (indexes into
// model.Document.Sections) the Layout commands change: the page's whose
// header is edited, else those the selection touches.
func (d *window) marginSections() (first, last int) {
	if d.hf.on {
		s := d.pageSection(d.hf.page)
		return s, s
	}
	return d.ed.SelectedSections()
}

// layoutRange is the sections the Layout commands change, or every
// section when whole.
func (d *window) layoutRange(whole bool) (first, last int) {
	if whole {
		return 0, len(d.doc.Sections()) - 1
	}
	return d.marginSections()
}

// pagesFit checks the page setups of sections first to last as f would
// change them, returning Word's complaint when a page's margins leave
// less than word.UIMinTextArea of text across or down it, or "" when
// they all fit.
func (d *window) pagesFit(first, last int, f func(pg *model.PageSetup)) string {
	secs := d.doc.Sections()
	for i := max(first, 0); i <= last && i < len(secs); i++ {
		pg := secs[i].Page
		f(&pg)
		if pg.MarginTop < 0 || pg.MarginBottom < 0 || pg.MarginLeft < 0 || pg.MarginRight < 0 {
			return "Margins can't be negative."
		}
		if pg.Width-pg.MarginLeft-pg.MarginRight < word.UIMinTextArea {
			return "The left and right margins are too wide for the page width."
		}
		if pg.Height-pg.MarginTop-pg.MarginBottom < word.UIMinTextArea {
			return "The top and bottom margins are too tall for the page height."
		}
	}
	return ""
}

// marginsFit checks margins m against the pages of sections first to
// last (see pagesFit).
func (d *window) marginsFit(m model.Margins, first, last int) string {
	return d.pagesFit(first, last, func(pg *model.PageSetup) { pg.SetMargins(m) })
}

// applyMargins sets margins m on the sections the Layout commands change
// (or every section when whole), undoably, and reports whether they fit
// the pages; when they don't, nothing changes and the status bar says why.
func (d *window) applyMargins(m model.Margins, whole bool) bool {
	first, last := d.layoutRange(whole)
	if msg := d.marginsFit(m, first, last); msg != "" {
		d.notice = msg
		return false
	}
	d.changeSections(func() { d.ed.SetMargins(first, last, m) })
	return true
}

// setOrientation turns the changed sections' pages to landscape (or
// portrait), undoably; their margins turn with them, so they always fit.
func (d *window) setOrientation(landscape bool) {
	first, last := d.marginSections()
	d.changeSections(func() {
		d.ed.ChangePages("Orientation", first, last, func(s *model.Section) { s.Page.SetLandscape(landscape) })
	})
}

// paperFit checks a w × h page (points) for More Paper Sizes and the
// margins of sections first to last on it, returning the complaint or "".
func (d *window) paperFit(w, h float64, first, last int) string {
	if msg := paperSidesFit(w, h); msg != "" {
		return msg
	}
	return d.pagesFit(first, last, func(pg *model.PageSetup) { pg.SetSize(w, h) })
}

// paperSidesFit checks a page's sides (points) against Word's limits,
// returning the complaint or "".
func paperSidesFit(w, h float64) string {
	if w <= 0 || h <= 0 || w > word.UIMaxPaperSide || h > word.UIMaxPaperSide {
		return "The width and height must be more than 0 and at most " + gui.FormatInches(word.UIMaxPaperSide) + "."
	}
	return ""
}

// applyPaperSize makes the changed sections' pages (or every page when
// whole) w × h points, keeping their orientation, undoably, and reports
// whether the margins fit the new size; when they don't, nothing changes
// and the status bar says why.
func (d *window) applyPaperSize(w, h float64, whole bool) bool {
	first, last := d.layoutRange(whole)
	if msg := d.paperFit(w, h, first, last); msg != "" {
		d.notice = msg
		return false
	}
	d.changeSections(func() {
		d.ed.ChangePages("Size", first, last, func(s *model.Section) { s.Page.SetSize(w, h) })
	})
	return true
}

// columnsFit checks columns c against the text areas of sections first
// to last, returning the complaint when a column would be narrower than
// word.UIMinColumnWidth, or "".
func (d *window) columnsFit(c model.Columns, first, last int) string {
	secs := d.doc.Sections()
	for i := max(first, 0); i <= last && i < len(secs); i++ {
		pg := secs[i].Page
		tw := pg.Width - pg.MarginLeft - pg.MarginRight
		n := float64(c.N())
		sp := c.Space
		if sp <= 0 {
			sp = 36
		}
		narrow := (tw - sp*(n-1)) / n
		if len(c.Widths) == c.N() {
			_, ws := c.Layout(tw)
			narrow = min(ws[0], ws[len(ws)-1])
		}
		if narrow < word.UIMinColumnWidth-0.01 {
			return "The columns would be narrower than " + gui.FormatInches(word.UIMinColumnWidth) + "; use fewer columns or less space between them."
		}
	}
	return ""
}

// applyColumns gives the changed sections (or every section when whole)
// columns c, undoably, and reports whether they fit; when they don't,
// nothing changes and the status bar says why.
func (d *window) applyColumns(c model.Columns, whole bool) bool {
	first, last := d.layoutRange(whole)
	if msg := d.columnsFit(c, first, last); msg != "" {
		d.notice = msg
		return false
	}
	d.changeSections(func() {
		d.ed.ChangePages("Columns", first, last, func(s *model.Section) {
			s.Columns = c
			s.Columns.Widths = append([]float64(nil), c.Widths...)
			s.Columns.Spaces = append([]float64(nil), c.Spaces...)
		})
	})
	return true
}

// galleryOf turns menu commands into a ribbon gallery, the current
// setting marked with a check and a disabled command saying so.
func galleryOf(cmds []layoutCmd) []gui.DropItem {
	items := make([]gui.DropItem, len(cmds))
	for i, c := range cmds {
		label := c.item.Label
		switch {
		case c.item.Checked:
			label = "✓ " + label
		case c.item.Disabled:
			label += " (not here)"
		}
		items[i] = gui.DropItem{Label: label, Separator: c.item.Separator}
	}
	return items
}

// runOf returns what runs gallery item i of cmds (galleryOf's).
func runOf(cmds []layoutCmd) func(int) {
	return func(i int) {
		if i >= 0 && i < len(cmds) && cmds[i].run != nil && !cmds[i].item.Disabled {
			cmds[i].run()
		}
	}
}

// breakGallery is the Breaks gallery: Word's Page Breaks and Section
// Breaks headings over their commands, and what runs item i.
func (d *window) breakGallery() ([]gui.DropItem, func(int)) {
	bcmds := d.breakCmds()
	var items []gui.DropItem
	var cmds []layoutCmd // parallel to items; headings run nothing
	for i, b := range bcmds {
		if i == 0 || b.section != bcmds[i-1].section {
			h := "Page Breaks"
			if b.section {
				h = "Section Breaks"
			}
			items, cmds = append(items, gui.DropItem{Label: h, Header: true}), append(cmds, layoutCmd{})
		}
		c := layoutCmd{gui.MenuItem{Label: b.label, Disabled: b.disabled}, b.run}
		items, cmds = append(items, galleryOf([]layoutCmd{c})...), append(cmds, c)
	}
	return items, runOf(cmds)
}

// layoutRibbon draws the Layout ribbon: the Page Setup group's Margins,
// Orientation, Size, Columns and Breaks galleries, each the Layout menu's
// commands for it.
func (d *window) layoutRibbon(gtx layout.Context) layout.Dimensions {
	l := &d.lay
	if !l.tipsSet {
		gui.SetTip(&l.marginsDD, "Margins", "", "Set the margin sizes for the current section or the whole document.")
		gui.SetTip(&l.orientDD, "Orientation", "", "Give the pages a portrait or landscape layout.")
		gui.SetTip(&l.sizeDD, "Size", "", "Choose a paper size for the current section.")
		gui.SetTip(&l.columnsDD, "Columns", "", "Split the text into two or more columns.")
		gui.SetTip(&l.breakDD, "Breaks", "", "Add a page, column or section break.")
		l.tipsSet = true
	}
	margins, orient, size, cols := d.marginCmds(), d.orientCmds(), d.sizeCmds(), d.columnCmds()
	// The Margins gallery shows each preset's measurements after its name.
	mitems := galleryOf(margins)
	for i, p := range model.MarginPresets {
		mitems[i].Label = p.Name + " — " + marginSizes(p.Margins)
	}
	bitems, brun := d.breakGallery()
	k := &gui.RibbonKit{Th: d.th, Op: d.ed.Op}
	for l.setupBtn.Clicked(gtx) {
		d.openPageSetup() // pagesetupdlg.go
	}
	groups := []gui.RibbonGroup{
		{Caption: "Page Setup", Launcher: &l.setupBtn, Content: gui.RibbonSide(2,
			k.BigDrop(&l.marginsDD, gui.IconMargins, "Margins", mitems, 380, runOf(margins)),
			k.BigDrop(&l.orientDD, gui.IconOrientation, "Orientation", galleryOf(orient), 180, runOf(orient)),
			k.BigDrop(&l.sizeDD, gui.IconPaperSize, "Size", galleryOf(size), 280, runOf(size)),
			k.BigDrop(&l.columnsDD, gui.IconColumns, "Columns", galleryOf(cols), 260, runOf(cols)),
			k.BigDrop(&l.breakDD, gui.IconBreaks, "Breaks", bitems, 280, brun),
		)},
	}
	dims := l.ribbon.Layout(gtx, d.th, groups...)
	if k.Did {
		d.edited()
	}
	return dims
}

// Custom Margins dialog.

// marginsDialog is the Custom Margins dialog's state: the four margins
// as typed and the sections they go to.
type marginsDialog struct {
	open                     bool
	top, bottom, left, right widget.Editor
	to                       applyTo // pagesetup.go
	ok, cancel               widget.Clickable
	err                      string
	tag                      int
}

// openMargins shows the Custom Margins dialog with the first changed
// section's margins.
func (d *window) openMargins() {
	m := &d.margins
	cur := d.layoutSection().Page.Margins()
	for _, f := range []struct {
		ed *widget.Editor
		v  float64
	}{{&m.top, cur.Top}, {&m.bottom, cur.Bottom}, {&m.left, cur.Left}, {&m.right, cur.Right}} {
		f.ed.SingleLine, f.ed.Submit = true, true
		f.ed.SetText(gui.FormatInches(f.v))
	}
	m.to.reset(d)
	m.err, m.open = "", true
}

// applyMarginsDialog reads the dialog's margins and sets them, reporting
// false (with the dialog's error set) when one isn't a length or they
// don't fit the page.
func (d *window) applyMarginsDialog() bool {
	m := &d.margins
	var v [4]float64
	for i, f := range []struct {
		name string
		ed   *widget.Editor
	}{{"Top", &m.top}, {"Bottom", &m.bottom}, {"Left", &m.left}, {"Right", &m.right}} {
		pt, ok := gui.ParseLength(f.ed.Text())
		if !ok {
			m.err = f.name + ` must be a measurement, such as 1" or 2.5 cm.`
			return false
		}
		v[i] = pt
	}
	mg := model.Margins{Top: v[0], Bottom: v[1], Left: v[2], Right: v[3]}
	first, last := d.layoutRange(m.to.whole)
	if msg := d.marginsFit(mg, first, last); msg != "" {
		m.err = msg
		return false
	}
	defer d.ed.Op("Custom Margins")()
	return d.applyMargins(mg, m.to.whole)
}

// layout draws the dialog and handles its input.
func (m *marginsDialog) layout(gtx layout.Context, d *window) {
	m.to.update(gtx)
	submit := submitted(gtx, &m.top, &m.bottom, &m.left, &m.right)
	for m.ok.Clicked(gtx) {
		submit = true
	}
	if submit && d.applyMarginsDialog() {
		d.closeDialog(&m.open)
		return
	}
	for m.cancel.Clicked(gtx) {
		d.closeDialog(&m.open)
		return
	}
	th := d.th
	gui.Modal(gtx, &m.tag, 380, func(gtx layout.Context) layout.Dimensions {
		kids := []layout.FlexChild{dialogTitle(th, "Custom Margins"),
			field(th, "Top:", &m.top, 100),
			field(th, "Bottom:", &m.bottom, 100),
			field(th, "Left:", &m.left, 100),
			field(th, "Right:", &m.right, 100),
			layout.Rigid(th.Label(12, marginsHint, gui.MutedText, font.Normal).Layout),
		}
		kids = append(kids, m.to.rows(th)...)
		kids = append(kids, errorRow(th, m.err)...)
		kids = append(kids, okCancel(th, &m.ok, &m.cancel))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}

// marginsHint tells what the dialogs' length boxes take.
const marginsHint = "Type inches (1.25) or add a unit: cm, mm or pt."
