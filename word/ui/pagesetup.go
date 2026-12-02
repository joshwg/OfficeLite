// The Layout tab's More Paper Sizes and More Columns dialogs, and the
// parts the page setup dialogs share with Custom Margins (pagelayout.go):
// the Apply to choice and the OK and Cancel buttons.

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

// applyTo is a page setup dialog's Apply to choice: the sections the
// Layout commands change, or the whole document. It is shown only when
// the document has more than one section.
type applyTo struct {
	whole     bool
	multi     bool // the document has more than one section: the choice is shown
	spans     bool // the selection touches more than one section
	this, all widget.Clickable
}

// reset readies the choice for a dialog being opened: this section.
func (a *applyTo) reset(d *window) {
	first, last := d.marginSections()
	a.multi, a.spans, a.whole = len(d.doc.Sections()) > 1, last > first, false
}

// update handles clicks on the choice.
func (a *applyTo) update(gtx layout.Context) {
	for a.this.Clicked(gtx) {
		a.whole = false
	}
	for a.all.Clicked(gtx) {
		a.whole = true
	}
}

// rows are the choice's rows in a dialog (none with one section).
func (a *applyTo) rows(th *gui.Theme) []layout.FlexChild {
	if !a.multi {
		return nil
	}
	this := "This section"
	if a.spans {
		this = "Selected sections"
	}
	return []layout.FlexChild{layout.Rigid(layout.Spacer{Height: 10}.Layout),
		layout.Rigid(th.Label(13, "Apply to:", gui.MutedText, font.Normal).Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.Check(gtx, &a.this, this, !a.whole) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.Check(gtx, &a.all, "Whole document", a.whole) })}
}

// okCancel is a dialog's row of OK and Cancel buttons.
func okCancel(th *gui.Theme, ok, cancel *widget.Clickable) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.Button(gtx, ok, "OK") }),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.SecondaryButton(gtx, cancel, "Cancel") }),
			)
		})
	})
}

// errorRow is a dialog's error line, or nothing when err is "".
func errorRow(th *gui.Theme, err string) []layout.FlexChild {
	if err == "" {
		return nil
	}
	return []layout.FlexChild{layout.Rigid(th.Label(12, err, gui.ErrorText, font.Normal).Layout)}
}

// closeDialog closes a dialog whose open flag is open, giving the page
// the keyboard back.
func (d *window) closeDialog(open *bool) {
	*open = false
	d.v.focusPending = true
}

// More Paper Sizes dialog.

// paperDialog is the More Paper Sizes dialog's state: the width and
// height as typed.
type paperDialog struct {
	open          bool
	width, height widget.Editor
	to            applyTo
	ok, cancel    widget.Clickable
	err           string
	tag           int
}

// openPaperSize shows the More Paper Sizes dialog with the first changed
// section's page size.
func (d *window) openPaperSize() {
	p := &d.paper
	pg := d.layoutSection().Page
	for _, f := range []struct {
		ed *widget.Editor
		v  float64
	}{{&p.width, pg.Width}, {&p.height, pg.Height}} {
		f.ed.SingleLine, f.ed.Submit = true, true
		f.ed.SetText(gui.FormatInches(f.v))
	}
	p.to.reset(d)
	p.err, p.open = "", true
}

// applyPaperDialog reads the dialog's size and sets it, reporting false
// (with the dialog's error set) when one isn't a length or the margins
// don't fit it. The width and height are as typed: a width greater than
// the height makes the pages landscape, as in Word.
func (d *window) applyPaperDialog() bool {
	p := &d.paper
	w, okW := gui.ParseLength(p.width.Text())
	h, okH := gui.ParseLength(p.height.Text())
	if !okW || !okH {
		p.err = `The width and height must be measurements, such as 8.5" or 21 cm.`
		return false
	}
	first, last := d.layoutRange(p.to.whole)
	msg := paperSidesFit(w, h)
	if msg == "" {
		msg = d.pagesFit(first, last, func(pg *model.PageSetup) { setPaper(pg, w, h) })
	}
	if msg != "" {
		p.err = msg
		return false
	}
	d.changeSections(func() {
		d.ed.ChangePages("Size", first, last, func(s *model.Section) { setPaper(&s.Page, w, h) })
	})
	return true
}

// setPaper makes page pg w × h points as typed in More Paper Sizes: a
// page wider than it is tall is landscape.
func setPaper(pg *model.PageSetup, w, h float64) {
	pg.SetLandscape(w > h)
	pg.Width, pg.Height = w, h
}

// layout draws the dialog and handles its input.
func (p *paperDialog) layout(gtx layout.Context, d *window) {
	p.to.update(gtx)
	submit := submitted(gtx, &p.width, &p.height)
	for p.ok.Clicked(gtx) {
		submit = true
	}
	if submit && d.applyPaperDialog() {
		d.closeDialog(&p.open)
		return
	}
	for p.cancel.Clicked(gtx) {
		d.closeDialog(&p.open)
		return
	}
	th := d.th
	gui.Modal(gtx, &p.tag, 380, func(gtx layout.Context) layout.Dimensions {
		kids := []layout.FlexChild{dialogTitle(th, "Paper Size"),
			field(th, "Width:", &p.width, 100),
			field(th, "Height:", &p.height, 100),
			layout.Rigid(th.Label(12, marginsHint, gui.MutedText, font.Normal).Layout),
		}
		kids = append(kids, p.to.rows(th)...)
		kids = append(kids, errorRow(th, p.err)...)
		kids = append(kids, okCancel(th, &p.ok, &p.cancel))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}

// More Columns dialog.

// columnsDialog is the More Columns dialog's state: the number of equal
// columns and the space between them as typed, and the line between.
type columnsDialog struct {
	open        bool
	count       widget.Editor
	space       widget.Editor
	line        bool
	lineBtn     widget.Clickable
	to          applyTo
	ok, cancel  widget.Clickable
	err         string
	tag         int
	keepUnequal bool // the section's unequal columns are kept while count and space are unchanged
	orig        model.Columns
}

// openColumns shows the More Columns dialog with the first changed
// section's columns.
func (d *window) openColumns() {
	c := &d.cols
	cur := d.layoutSection().Columns
	for _, ed := range []*widget.Editor{&c.count, &c.space} {
		ed.SingleLine, ed.Submit = true, true
	}
	c.count.SetText(strconv.Itoa(cur.N()))
	sp := cur.Space
	if sp <= 0 {
		sp = 36
	}
	if len(cur.Spaces) > 0 && cur.Spaces[0] > 0 {
		sp = cur.Spaces[0]
	}
	c.space.SetText(gui.FormatInches(sp))
	c.line, c.orig = cur.Separator, cur
	c.to.reset(d)
	c.err, c.open = "", true
}

// dialogColumns reads the dialog into columns, or returns the complaint
// when the number or the space can't be used. A section's unequal
// columns (Left, Right) stay as they are when the number and space are
// unchanged, so the dialog can switch the line between them on or off.
func (c *columnsDialog) dialogColumns() (model.Columns, string) {
	n, err := strconv.Atoi(strings.TrimSpace(c.count.Text()))
	if err != nil || n < 1 {
		return model.Columns{}, "The number of columns must be a whole number, 1 or more."
	}
	sp, ok := gui.ParseLength(c.space.Text())
	if !ok || sp < 0 || sp > word.UIMaxColumnSpace {
		return model.Columns{}, `The spacing must be a measurement of 0 or more, such as 0.5" or 1.27 cm.`
	}
	o := c.orig
	osp := o.Space
	if len(o.Spaces) > 0 && o.Spaces[0] > 0 {
		osp = o.Spaces[0]
	}
	if len(o.Widths) > 1 && n == o.N() && gui.FormatInches(sp) == gui.FormatInches(osp) {
		o.Separator = c.line
		o.Widths, o.Spaces = append([]float64(nil), o.Widths...), append([]float64(nil), o.Spaces...)
		return o, ""
	}
	if n == 1 {
		return model.Columns{}, ""
	}
	return model.Columns{Count: n, Space: sp, Separator: c.line}, ""
}

// applyColumnsDialog reads the dialog's columns and sets them, reporting
// false (with the dialog's error set) when they can't be used.
func (d *window) applyColumnsDialog() bool {
	c := &d.cols
	cols, msg := c.dialogColumns()
	if msg == "" {
		first, last := d.layoutRange(c.to.whole)
		msg = d.columnsFit(cols, first, last)
	}
	if msg != "" {
		c.err = msg
		return false
	}
	return d.applyColumns(cols, c.to.whole)
}

// layout draws the dialog and handles its input.
func (c *columnsDialog) layout(gtx layout.Context, d *window) {
	c.to.update(gtx)
	for c.lineBtn.Clicked(gtx) {
		c.line = !c.line
	}
	submit := submitted(gtx, &c.count, &c.space)
	for c.ok.Clicked(gtx) {
		submit = true
	}
	if submit && d.applyColumnsDialog() {
		d.closeDialog(&c.open)
		return
	}
	for c.cancel.Clicked(gtx) {
		d.closeDialog(&c.open)
		return
	}
	th := d.th
	gui.Modal(gtx, &c.tag, 380, func(gtx layout.Context) layout.Dimensions {
		kids := []layout.FlexChild{dialogTitle(th, "Columns"),
			field(th, "Number of columns:", &c.count, 100),
			field(th, "Spacing:", &c.space, 100),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.Check(gtx, &c.lineBtn, "Line between", c.line) }),
			layout.Rigid(th.Label(12, "The columns are of equal width, each at least "+gui.FormatInches(word.UIMinColumnWidth)+".",
				gui.MutedText, font.Normal).Layout),
		}
		kids = append(kids, c.to.rows(th)...)
		kids = append(kids, errorRow(th, c.err)...)
		kids = append(kids, okCancel(th, &c.ok, &c.cancel))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}
