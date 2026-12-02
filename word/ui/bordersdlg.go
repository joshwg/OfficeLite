// The Borders and Shading dialog (Home ▸ Borders and Shading…, and the
// Table tab's Borders gallery): which edges of the selected paragraphs,
// the selected cells or the whole table have a border, its width and
// color, and the background shading, as Word's dialog with single lines.

package ui

import (
	"fmt"
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"officelite/common/colors"
	"officelite/common/gui"
	"officelite/word/model"
)

// borderWidths are the line widths Word's dialog offers, points.
var borderWidths = []float64{0.25, 0.5, 0.75, 1, 1.5, 2.25, 3, 4.5, 6}

// borderWidthLabel shows a width as Word does: "½ pt", "2¼ pt".
func borderWidthLabel(w float64) string {
	whole, frac := int(w), w-float64(int(w))
	f := map[float64]string{0.25: "¼", 0.5: "½", 0.75: "¾"}[frac]
	if whole == 0 && f != "" {
		return f + " pt"
	}
	return fmt.Sprintf("%d%s pt", whole, f)
}

// bordersDialog is the Borders and Shading dialog's state.
type bordersDialog struct {
	open       bool
	cells      bool // the selection is in a table: cells, or the table
	whole      widget.Bool
	edges      [6]widget.Bool // model.EdgeTop... model.EdgeInsideV
	none, boxB widget.Clickable
	all        widget.Clickable
	width      float64
	widthDD    gui.DropDown
	lineColor  gui.ColorPicker
	line       gui.ColorChoice // None: automatic
	shadeCP    gui.ColorPicker
	shade      gui.ColorChoice // None: no color
	ok, cancel widget.Clickable
	tag        int
}

// openBorders shows the Borders and Shading dialog with the selection's
// borders and shading: the cells' in a table, else the paragraph's.
func (d *window) openBorders() {
	b := &d.bdr
	b.cells = d.ed.InTable() && !d.hf.on
	b.whole.Value = false
	d.loadBorders()
	b.open = true
}

// loadBorders fills the dialog from the selection (or whole table).
func (d *window) loadBorders() {
	b := &d.bdr
	var bb model.BorderBox
	if b.cells {
		bb, _ = d.ed.CellBorderBox(b.whole.Value)
	} else {
		bb = d.ed.ParaBorderBox()
	}
	for i := range b.edges {
		b.edges[i].Value = bb.On[i]
	}
	b.width = bb.Line.Width
	if b.width <= 0 {
		b.width = 0.5
	}
	b.line = colorChoice(bb.Line.Color)
	b.shade = colorChoice(bb.Shading)
}

// colorChoice is hex as a color picker's choice ("" is the none entry).
func colorChoice(hex string) gui.ColorChoice {
	if c, ok := colors.ParseHex(hex); ok {
		return gui.ColorChoice{Color: c}
	}
	return gui.ColorChoice{None: true}
}

// box is the dialog's settings.
func (b *bordersDialog) box() model.BorderBox {
	var bb model.BorderBox
	for i := range b.edges {
		bb.On[i] = b.edges[i].Value
	}
	if !b.cells {
		bb.On[model.EdgeInsideH], bb.On[model.EdgeInsideV] = false, false
	}
	bb.Line = model.Border{Width: b.width, Color: choiceHex(b.line)}
	bb.Shading = choiceHex(b.shade)
	return bb
}

// applyBorders sets the dialog's borders and shading on the selection.
func (d *window) applyBorders() {
	b := &d.bdr
	if b.cells {
		d.ed.SetCellBorderBox(b.box(), b.whole.Value)
	} else {
		d.ed.SetParaBorderBox(b.box())
	}
	d.edited()
}

// layout draws the dialog and handles its input.
func (b *bordersDialog) layout(gtx layout.Context, d *window) {
	if b.whole.Update(gtx) {
		d.loadBorders()
	}
	set := func(on ...int) {
		for i := range b.edges {
			b.edges[i].Value = false
		}
		for _, i := range on {
			b.edges[i].Value = true
		}
	}
	for b.none.Clicked(gtx) {
		set()
	}
	for b.boxB.Clicked(gtx) {
		set(model.EdgeTop, model.EdgeLeft, model.EdgeBottom, model.EdgeRight)
	}
	for b.all.Clicked(gtx) {
		set(model.EdgeTop, model.EdgeLeft, model.EdgeBottom, model.EdgeRight, model.EdgeInsideH, model.EdgeInsideV)
	}
	for b.ok.Clicked(gtx) {
		d.applyBorders()
		d.closeDialog(&b.open)
		return
	}
	for b.cancel.Clicked(gtx) {
		d.closeDialog(&b.open)
		return
	}
	th := d.th
	f := gui.Form{Th: th, LabelW: 90, RowH: 30}
	edge := func(i int, label string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 14}.Layout(gtx, th.CheckBox(&b.edges[i], label))
		})
	}
	var widths []gui.DropItem
	for _, w := range borderWidths {
		widths = append(widths, gui.DropItem{Label: borderWidthLabel(w)})
	}
	gui.Modal(gtx, &b.tag, 520, func(gtx layout.Context) layout.Dimensions {
		title := "Borders and Shading"
		kids := []layout.FlexChild{dialogTitle(th, title)}
		if b.cells {
			kids = append(kids, f.Row(f.Label("Apply to"), layout.Rigid(th.CheckBox(&b.whole, "The whole table (not just the selected cells)"))))
		}
		presets := []layout.FlexChild{f.Label("Setting"),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.SecondaryButton(gtx, &b.none, "None") }),
			layout.Rigid(layout.Spacer{Width: 6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.SecondaryButton(gtx, &b.boxB, "Box") }),
		}
		if b.cells {
			presets = append(presets, layout.Rigid(layout.Spacer{Width: 6}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.SecondaryButton(gtx, &b.all, "All") }))
		}
		kids = append(kids, f.Row(presets...),
			f.Row(f.Label("Edges"), edge(model.EdgeTop, "Top"), edge(model.EdgeBottom, "Bottom"),
				edge(model.EdgeLeft, "Left"), edge(model.EdgeRight, "Right")))
		if b.cells {
			kids = append(kids, f.Row(f.Label(""), edge(model.EdgeInsideH, "Inside horizontal"), edge(model.EdgeInsideV, "Inside vertical")))
		}
		kids = append(kids,
			f.Row(f.Label("Width"), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if i := b.widthDD.Layout(gtx, th, 100, borderWidthLabel(b.width), widths); i >= 0 {
					b.width = borderWidths[i]
				}
				return layout.Dimensions{Size: image.Pt(gtx.Dp(100), gtx.Dp(24))}
			})),
			f.Row(f.Label("Color"), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				c, ok, dims := b.lineColor.Combo(gtx, th, 120, b.line, "Automatic")
				if ok {
					b.line = c
				}
				return dims
			})),
			f.Row(f.Label("Shading"), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				c, ok, dims := b.shadeCP.Combo(gtx, th, 120, b.shade, "No Color")
				if ok {
					b.shade = c
				}
				return dims
			})),
			layout.Rigid(th.Label(12, b.hint(), gui.MutedText, font.Normal).Layout),
			okCancel(th, &b.ok, &b.cancel))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}

// hint says what the dialog changes.
func (b *bordersDialog) hint() string {
	switch {
	case !b.cells:
		return "Applies to the selected paragraphs. Borders are single lines."
	case b.whole.Value:
		return "Applies to every cell of the table. Borders are single lines."
	}
	return "Applies to the selected cells. Borders are single lines."
}
