// The Layout tab: its ribbon and menu, with the Margins gallery (Word's
// preset margins) and the Custom Margins dialog. Margins apply to the
// sections the selection touches (or, while a header is edited, to that
// page's section), or to the whole document from the dialog.

package ui

import (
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
)

// layoutTab is the Layout ribbon's state.
type layoutTab struct {
	ribbon    gui.Ribbon
	marginsDD gui.DropDown
	tipsSet   bool
}

// marginItems are the Layout menu's entries: the presets by name (their
// measurements in the tips, as the menu is narrow), a separator, then
// Custom Margins….
func marginItems() []gui.MenuItem {
	items := make([]gui.MenuItem, 0, len(model.MarginPresets)+2)
	for _, p := range model.MarginPresets {
		items = append(items, gui.MenuItem{Label: p.Name, Tip: marginSizes(p.Margins) + "."})
	}
	return append(items, gui.MenuItem{Separator: true},
		gui.MenuItem{Label: "Custom Margins…", Tip: "Type the top, bottom, left and right margins."})
}

// marginGallery is the ribbon's Margins gallery: marginItems with each
// preset's measurements after its name.
func marginGallery() []gui.DropItem {
	items := make([]gui.DropItem, 0, len(model.MarginPresets)+2)
	for _, p := range model.MarginPresets {
		items = append(items, gui.DropItem{Label: p.Name + " — " + marginSizes(p.Margins)})
	}
	return append(items, gui.DropItem{Separator: true}, gui.DropItem{Label: "Custom Margins…"})
}

// marginCustom is the index of Custom Margins… in marginItems and
// marginGallery.
var marginCustom = len(model.MarginPresets) + 1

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

// layoutMenu is the Layout menu-bar entry: a ribbon tab whose items are
// the Margins gallery's.
func (d *window) layoutMenu() gui.Menu {
	return gui.Menu{Label: "Layout", Tab: true, Selected: d.tab == tabLayout, Items: marginItems()}
}

// layoutChosen runs a Margins gallery entry: a preset, or Custom
// Margins….
func (d *window) layoutChosen(item int) {
	switch {
	case item >= 0 && item < len(model.MarginPresets):
		d.applyMargins(model.MarginPresets[item].Margins, false)
	case item == marginCustom:
		d.openMargins()
	}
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

// marginsFit checks margins m against the pages of sections first to
// last, returning Word's complaint when they leave less than
// word.UIMinTextArea of text across or down a page, or "" when they fit.
func (d *window) marginsFit(m model.Margins, first, last int) string {
	if m.Top < 0 || m.Bottom < 0 || m.Left < 0 || m.Right < 0 {
		return "Margins can't be negative."
	}
	secs := d.doc.Sections()
	for i := max(first, 0); i <= last && i < len(secs); i++ {
		pg := secs[i].Page
		if pg.Width-m.Left-m.Right < word.UIMinTextArea {
			return "The left and right margins are too wide for the page width."
		}
		if pg.Height-m.Top-m.Bottom < word.UIMinTextArea {
			return "The top and bottom margins are too tall for the page height."
		}
	}
	return ""
}

// applyMargins sets margins m on the sections the Layout commands change
// (or every section when whole), undoably, and reports whether they fit
// the pages; when they don't, nothing changes and the status bar says why.
func (d *window) applyMargins(m model.Margins, whole bool) bool {
	first, last := d.marginSections()
	if whole {
		first, last = 0, len(d.doc.Sections())-1
	}
	if msg := d.marginsFit(m, first, last); msg != "" {
		d.notice = msg
		return false
	}
	d.changeSections(func() { d.ed.SetMargins(first, last, m) })
	return true
}

// layoutRibbon draws the Layout ribbon: the Page Setup group's Margins
// gallery.
func (d *window) layoutRibbon(gtx layout.Context) layout.Dimensions {
	l := &d.lay
	if !l.tipsSet {
		gui.SetTip(&l.marginsDD, "Margins", "", "Set the margin sizes for the current section or the whole document.")
		l.tipsSet = true
	}
	k := &gui.RibbonKit{Th: d.th, Op: d.ed.Op}
	groups := []gui.RibbonGroup{
		{Caption: "Page Setup", Content: gui.RibbonSide(2,
			k.BigDrop(&l.marginsDD, gui.IconMargins, "Margins", marginGallery(), 380, d.layoutChosen),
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
// as typed and whether they go to the whole document.
type marginsDialog struct {
	open                     bool
	top, bottom, left, right widget.Editor
	whole                    bool
	multi                    bool // the document has more than one section: Apply to is shown
	spans                    bool // the selection touches more than one section
	this, all                widget.Clickable
	ok, cancel               widget.Clickable
	err                      string
	tag                      int
}

// openMargins shows the Custom Margins dialog with the first changed
// section's margins.
func (d *window) openMargins() {
	m := &d.margins
	first, last := d.marginSections()
	secs := d.doc.Sections()
	first = min(first, len(secs)-1)
	cur := secs[first].Page.Margins()
	for _, f := range []struct {
		ed *widget.Editor
		v  float64
	}{{&m.top, cur.Top}, {&m.bottom, cur.Bottom}, {&m.left, cur.Left}, {&m.right, cur.Right}} {
		f.ed.SingleLine, f.ed.Submit = true, true
		f.ed.SetText(gui.FormatInches(f.v))
	}
	m.multi, m.spans, m.whole = len(secs) > 1, last > first, false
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
	first, last := d.marginSections()
	if m.whole {
		first, last = 0, len(d.doc.Sections())-1
	}
	if msg := d.marginsFit(mg, first, last); msg != "" {
		m.err = msg
		return false
	}
	defer d.ed.Op("Custom Margins")()
	return d.applyMargins(mg, m.whole)
}

// layout draws the dialog and handles its input.
func (m *marginsDialog) layout(gtx layout.Context, d *window) {
	for m.this.Clicked(gtx) {
		m.whole = false
	}
	for m.all.Clicked(gtx) {
		m.whole = true
	}
	submit := submitted(gtx, &m.top, &m.bottom, &m.left, &m.right)
	for m.ok.Clicked(gtx) {
		submit = true
	}
	if submit && d.applyMarginsDialog() {
		m.open = false
		d.v.focusPending = true
		return
	}
	for m.cancel.Clicked(gtx) {
		m.open = false
		d.v.focusPending = true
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
		if m.multi {
			this := "This section"
			if m.spans {
				this = "Selected sections"
			}
			kids = append(kids, layout.Rigid(layout.Spacer{Height: 10}.Layout),
				layout.Rigid(th.Label(13, "Apply to:", gui.MutedText, font.Normal).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.Check(gtx, &m.this, this, !m.whole) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.Check(gtx, &m.all, "Whole document", m.whole) }))
		}
		if m.err != "" {
			kids = append(kids, layout.Rigid(th.Label(12, m.err, gui.ErrorText, font.Normal).Layout))
		}
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.Button(gtx, &m.ok, "OK") }),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.SecondaryButton(gtx, &m.cancel, "Cancel") }),
				)
			})
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}

// marginsHint tells what the dialog's boxes take.
const marginsHint = "Type inches (1.25) or add a unit: cm, mm or pt."
