// The Page Setup dialog (the Layout tab's Page Setup launcher, or Layout
// ▸ Page Setup…): the margins, orientation, paper size and header and
// footer distances of the current sections (or the whole document) in
// one place, as Word's Page Setup dialog has them on its Margins, Paper
// and Layout tabs.

package ui

import (
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"officelite/common/gui"
	"officelite/word/model"
)

// pageSetupDialog is the Page Setup dialog's state: the lengths as typed,
// the orientation and the sections they go to.
type pageSetupDialog struct {
	open                     bool
	top, bottom, left, right widget.Editor
	width, height            widget.Editor
	header, footer           widget.Editor
	landscape                bool
	portraitBtn, landBtn     widget.Clickable
	to                       applyTo // pagesetup.go
	ok, cancel               widget.Clickable
	err                      string
	tag                      int
}

// eds are the dialog's length boxes with their names, in reading order.
func (p *pageSetupDialog) eds() []struct {
	name string
	ed   *widget.Editor
} {
	return []struct {
		name string
		ed   *widget.Editor
	}{{"Top", &p.top}, {"Bottom", &p.bottom}, {"Left", &p.left}, {"Right", &p.right},
		{"Width", &p.width}, {"Height", &p.height}, {"Header", &p.header}, {"Footer", &p.footer}}
}

// openPageSetup shows the Page Setup dialog with the first changed
// section's page setup.
func (d *window) openPageSetup() {
	p := &d.psetup
	pg := d.layoutSection().Page
	vals := []float64{pg.MarginTop, pg.MarginBottom, pg.MarginLeft, pg.MarginRight, pg.Width, pg.Height, pg.Header, pg.Footer}
	for i, f := range p.eds() {
		f.ed.SingleLine, f.ed.Submit = true, true
		f.ed.SetText(gui.FormatInches(vals[i]))
	}
	p.landscape = pg.Width > pg.Height
	p.to.reset(d)
	p.err, p.open = "", true
}

// turn switches the dialog's orientation as Word's does: the width and
// height trade places, and the top and left margins trade places, as do
// the bottom and right (as model.PageSetup.SetLandscape).
func (p *pageSetupDialog) turn(landscape bool) {
	if landscape == p.landscape {
		return
	}
	p.landscape = landscape
	w, h := p.width.Text(), p.height.Text()
	p.width.SetText(h)
	p.height.SetText(w)
	t, b, l, r := p.top.Text(), p.bottom.Text(), p.left.Text(), p.right.Text()
	p.top.SetText(l)
	p.left.SetText(t)
	p.bottom.SetText(r)
	p.right.SetText(b)
}

// applyPageSetup reads the dialog and sets it, reporting false (with the
// dialog's error set) when a box isn't a length or the setup doesn't fit
// the page. The pages are landscape when wider than tall.
func (d *window) applyPageSetup() bool {
	p := &d.psetup
	var v [8]float64
	for i, f := range p.eds() {
		pt, ok := gui.ParseLength(f.ed.Text())
		if !ok {
			p.err = f.name + ` must be a measurement, such as 1" or 2.5 cm.`
			return false
		}
		v[i] = pt
	}
	m := model.Margins{Top: v[0], Bottom: v[1], Left: v[2], Right: v[3]}
	w, h, hd, ft := v[4], v[5], v[6], v[7]
	if msg := paperSidesFit(w, h); msg != "" {
		p.err = msg
		return false
	}
	if hd < 0 || ft < 0 || hd > h/2 || ft > h/2 {
		p.err = "The header and footer distances must be between 0 and half the page height."
		return false
	}
	set := func(pg *model.PageSetup) {
		setPaper(pg, w, h)
		pg.SetMargins(m)
		pg.Header, pg.Footer = hd, ft
	}
	first, last := d.layoutRange(p.to.whole)
	if msg := d.pagesFit(first, last, set); msg != "" {
		p.err = msg
		return false
	}
	defer d.ed.Op("Page Setup")()
	d.changeSections(func() {
		d.ed.ChangePages("Page Setup", first, last, func(s *model.Section) { set(&s.Page) })
	})
	return true
}

// layout draws the dialog and handles its input.
func (p *pageSetupDialog) layout(gtx layout.Context, d *window) {
	p.to.update(gtx)
	for p.portraitBtn.Clicked(gtx) {
		p.turn(false)
	}
	for p.landBtn.Clicked(gtx) {
		p.turn(true)
	}
	var eds []*widget.Editor
	for _, f := range p.eds() {
		eds = append(eds, f.ed)
	}
	submit := submitted(gtx, eds...)
	for p.ok.Clicked(gtx) {
		submit = true
	}
	if submit && d.applyPageSetup() {
		d.closeDialog(&p.open)
		return
	}
	for p.cancel.Clicked(gtx) {
		d.closeDialog(&p.open)
		return
	}
	th := d.th
	heading := func(s string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8, Bottom: 2}.Layout(gtx, th.Label(13, s, gui.ChromeText, font.SemiBold).Layout)
		})
	}
	gui.Modal(gtx, &p.tag, 400, func(gtx layout.Context) layout.Dimensions {
		kids := []layout.FlexChild{dialogTitle(th, "Page Setup"),
			heading("Margins"),
			field(th, "Top:", &p.top, 100),
			field(th, "Bottom:", &p.bottom, 100),
			field(th, "Left:", &p.left, 100),
			field(th, "Right:", &p.right, 100),
			heading("Orientation"),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return th.Check(gtx, &p.portraitBtn, "Portrait", !p.landscape)
					}),
					layout.Rigid(layout.Spacer{Width: 16}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.Check(gtx, &p.landBtn, "Landscape", p.landscape) }))
			}),
			heading("Paper size"),
			field(th, "Width:", &p.width, 100),
			field(th, "Height:", &p.height, 100),
			heading("From edge"),
			field(th, "Header:", &p.header, 100),
			field(th, "Footer:", &p.footer, 100),
			layout.Rigid(th.Label(12, marginsHint, gui.MutedText, font.Normal).Layout),
		}
		kids = append(kids, p.to.rows(th)...)
		kids = append(kids, errorRow(th, p.err)...)
		kids = append(kids, okCancel(th, &p.ok, &p.cancel))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}
