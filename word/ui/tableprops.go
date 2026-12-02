// The Table tab's Table Properties dialog: exact widths for the selected
// columns, heights for the selected rows and the table's alignment on
// the page, as on Word's Table Properties Table, Row and Column tabs.

package ui

import (
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"officelite/common/gui"
	"officelite/word"
	"officelite/word/model"
)

// tablePropsDialog is the Table Properties dialog's state: the column
// width and row height as typed and the alignment.
type tablePropsDialog struct {
	open                bool
	width, height       widget.Editor
	align               model.Align
	left, center, right widget.Clickable
	ok, cancel          widget.Clickable
	err                 string
	tag                 int
}

// openTableProps shows the Table Properties dialog with the first
// selected column's width, row's height ("Auto" when it has none) and
// the table's alignment.
func (d *window) openTableProps() {
	s, ok := d.ed.TableSizeAt()
	if !ok {
		return
	}
	p := &d.tprops
	for _, ed := range []*widget.Editor{&p.width, &p.height} {
		ed.SingleLine, ed.Submit = true, true
	}
	p.width.SetText(gui.FormatInches(s.ColWidth))
	p.height.SetText("Auto")
	if s.RowHeight > 0 {
		p.height.SetText(gui.FormatInches(s.RowHeight))
	}
	p.align = s.Align
	if p.align != model.AlignCenter && p.align != model.AlignRight {
		p.align = model.AlignLeft
	}
	p.err, p.open = "", true
}

// applyTableProps reads the dialog and sets the sizes, reporting false
// (with the dialog's error set) when a box can't be used. A blank or
// "Auto" height makes the rows as tall as their text.
func (d *window) applyTableProps() bool {
	p := &d.tprops
	w, ok := gui.ParseLength(p.width.Text())
	if !ok || w < model.MinColumnWidth || w > word.UIMaxPaperSide {
		p.err = `The column width must be a measurement between 0.1" and 22", such as 1.5" or 4 cm.`
		return false
	}
	h := 0.0
	if t := strings.TrimSpace(p.height.Text()); t != "" && !strings.EqualFold(t, "auto") {
		h, ok = gui.ParseLength(t)
		if !ok || h < model.MinRowHeight || h > word.UIMaxPaperSide {
			p.err = `The row height must be "Auto" or a measurement, such as 0.3" or 1 cm.`
			return false
		}
	}
	p.err = ""
	d.ed.SetTableSize(model.TableSize{ColWidth: w, RowHeight: h, Align: p.align})
	d.edited()
	return true
}

// layout draws the dialog and handles its input.
func (p *tablePropsDialog) layout(gtx layout.Context, d *window) {
	for a, b := range map[model.Align]*widget.Clickable{model.AlignLeft: &p.left, model.AlignCenter: &p.center, model.AlignRight: &p.right} {
		for b.Clicked(gtx) {
			p.align = a
		}
	}
	submit := submitted(gtx, &p.width, &p.height)
	for p.ok.Clicked(gtx) {
		submit = true
	}
	if submit && d.applyTableProps() {
		d.closeDialog(&p.open)
		return
	}
	for p.cancel.Clicked(gtx) {
		d.closeDialog(&p.open)
		return
	}
	th := d.th
	check := func(b *widget.Clickable, label string, a model.Align) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return th.Check(gtx, b, label, p.align == a)
			})
		})
	}
	gui.Modal(gtx, &p.tag, 380, func(gtx layout.Context) layout.Dimensions {
		kids := []layout.FlexChild{dialogTitle(th, "Table Properties"),
			field(th, "Column width:", &p.width, 100),
			field(th, "Row height (at least):", &p.height, 100),
			layout.Rigid(th.Label(12, `For each selected column and row; "Auto" fits the text.`, gui.MutedText, font.Normal).Layout),
			layout.Rigid(th.Label(12, marginsHint, gui.MutedText, font.Normal).Layout),
			layout.Rigid(layout.Spacer{Height: 8}.Layout),
			layout.Rigid(th.Label(13, "Table alignment:", gui.MutedText, font.Normal).Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx, check(&p.left, "Left", model.AlignLeft),
					check(&p.center, "Center", model.AlignCenter), check(&p.right, "Right", model.AlignRight))
			}),
		}
		kids = append(kids, errorRow(th, p.err)...)
		kids = append(kids, okCancel(th, &p.ok, &p.cancel))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}
