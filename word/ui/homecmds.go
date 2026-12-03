// Home commands added to the Home menu after Modify Style: find and
// replace, paste options, the Format Painter, style management, field
// updating and headers and footers.

package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"officelite/common/gui"
	"officelite/word/model"
)

// Home menu items after homeModify (indexes into its Items).
const (
	_ = homeModify + 1 + iota
	homeNewStyle
	homeUpdateStyle
	homeStylesPane
	homeShowMarks
	_
	homeFind
	homeReplace
	homeGoTo
	_
	homePasteSpecial
	homePastePlain
	homeCopyFormat
	homePasteFormat
	_
	homeEditHeader
	homeEditFooter
	homePageNumber
	homeRemoveHeader
	homeRemoveFooter
	_
	homeBorders
)

// homeExtraItems builds the Home menu items after Modify Style, in the
// order of the constants above.
func (d *window) homeExtraItems() []gui.MenuItem {
	styleName := styleName(d.doc.Styles.Find(d.ed.ParaStyleID(d.ed.Sel.Caret.Para)))
	return []gui.MenuItem{
		{Separator: true},
		{Label: "New Style…", Tip: "Create a style from the formatting of the selection."},
		{Label: "Update " + styleName + " to Match Selection", Tip: "Give the style the formatting of the selection."},
		{Label: "Styles Pane", Shortcut: "Ctrl+Alt+Shift+S", Checked: d.pane.open, Tip: "Show or hide the Styles pane."},
		{Label: "Show/Hide ¶", Shortcut: "Ctrl+Shift+8", Checked: d.showMarks, Tip: "Show paragraph marks and other hidden formatting symbols."},
		{Separator: true},
		{Label: "Find…", Shortcut: "Ctrl+F", Tip: "Find text in the document."},
		{Label: "Replace…", Shortcut: "Ctrl+H", Tip: "Find text and replace it with other text."},
		{Label: "Go To…", Shortcut: "Ctrl+G", Tip: "Go to a page."},
		{Separator: true},
		{Label: "Paste Special…", Shortcut: "Ctrl+Alt+V", Tip: "Choose how to paste the Clipboard: formatted or plain text."},
		{Label: "Paste as Plain Text", Tip: "Paste only the Clipboard's text, in the formatting where it goes."},
		{Label: "Copy Formatting", Shortcut: "Ctrl+Shift+C", Tip: "Copy the formatting of the selection to paste on other text."},
		{Label: "Paste Formatting", Shortcut: "Ctrl+Shift+V", Disabled: d.fmtClip == nil, Tip: "Apply the copied formatting to the selection."},
		{Separator: true},
		{Label: "Edit Header", Tip: "Edit the header at the top of the pages."},
		{Label: "Edit Footer", Tip: "Edit the footer at the bottom of the pages."},
		{Label: "Page Number (in Footer)", Tip: "Put the page number in the footer."},
		{Label: "Remove Header", Tip: "Delete the header."},
		{Label: "Remove Footer", Tip: "Delete the footer."},
		{Separator: true},
		{Label: "Borders and Shading…", Tip: "Put borders and shading around the selected paragraphs or table cells."},
	}
}

// homeExtra runs a Home menu item after homeModify.
func (d *window) homeExtra(item int) {
	switch item {
	case homeNewStyle:
		d.newStyle.openFor(d)
	case homeUpdateStyle:
		d.ed.UpdateStyleToMatch(d.ed.ParaStyleID(d.ed.Sel.Caret.Para))
	case homeStylesPane:
		d.pane.open = !d.pane.open
	case homeShowMarks:
		d.toggleMarks()
	case homeFind:
		d.openFind(findOnly)
	case homeReplace:
		d.openFind(findReplace)
	case homeGoTo:
		d.openFind(findGoTo)
	case homePasteSpecial:
		d.pasteSpec.open = true
	case homePastePlain:
		d.pastePlainText(d.gtx)
	case homeCopyFormat:
		d.fmtClip = d.ed.CopyFormat()
	case homePasteFormat:
		d.ed.PasteFormat(d.fmtClip)
	case homeEditHeader, homeEditFooter:
		d.enterHF(d.eng.PageOfPos(d.bodyEd().Sel.Caret), item == homeEditFooter)
	case homePageNumber:
		d.hfInsertField(model.FieldPage)
	case homeRemoveHeader, homeRemoveFooter:
		d.removeHF(item == homeRemoveFooter)
	case homeBorders:
		d.openBorders() // bordersdlg.go
	}
}

// updateFields is Word's Update Field (F9): the fields in the selection,
// or the one at the caret, are computed again (page numbers, dates and
// times, the file name, statistics); with a selection, or with no field
// at the caret, the table of contents it touches (or the first one) is
// rebuilt from the headings too.
func (d *window) updateFields() {
	d.relayout()
	found, changed, skipped := d.ed.UpdateFields(d.fieldContext)
	if changed > 0 {
		d.edited()
		d.relayout()
	}
	sel := d.ed.Sel.Anchor != d.ed.Sel.Caret
	toc := false
	if !d.hf.on && (found+len(skipped) == 0 || sel) {
		pg := d.doc.Page
		if toc = d.ed.UpdateTOC(pg.Width-pg.MarginLeft-pg.MarginRight, d.eng.PageNumberOf); toc {
			d.edited()
		}
	}
	d.notice = ""
	switch {
	case toc && found > 0:
		d.notice = fmt.Sprintf("Table of contents and %d %s updated", found, plural(found, "field", "fields"))
	case toc:
		d.notice = "Table of contents updated"
	case found > 0:
		d.notice = fmt.Sprintf("%d %s updated", found, plural(found, "field", "fields"))
	case len(skipped) == 0:
		d.notice = "There are no fields to update here. Select text with fields in it (Ctrl+A for all) and press F9."
	}
	if len(skipped) > 0 {
		if d.notice != "" {
			d.notice += ". "
		}
		d.notice += "WordLite doesn't compute " + strings.Join(skipped, ", ") + " fields; they show their last result."
	}
}

// fieldContext is the context of a field at p in the editor's text: the
// page it's on, the time, and the document's file and statistics.
func (d *window) fieldContext(p model.Pos) model.FieldContext {
	page := d.hf.page
	if !d.hf.on {
		page = d.eng.PageOfPos(p)
	}
	c := d.eng.PageFieldContext(page)
	c.Now, c.FilePath, c.Doc = time.Now(), d.path, d.doc
	return c
}

// plural is one when n is 1, else many.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// extraKeys handles the shortcuts of these commands.
func (d *window) extraKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: "F", Required: key.ModShortcut},
			key.Filter{Name: "H", Required: key.ModShortcut},
			key.Filter{Name: "G", Required: key.ModShortcut},
			key.Filter{Name: key.NameF3, Optional: key.ModShift},
			key.Filter{Name: key.NameF9, Optional: key.ModAlt | key.ModShortcut},
			key.Filter{Name: "C", Required: key.ModShortcut | key.ModShift},
			key.Filter{Name: "V", Required: key.ModShortcut | key.ModShift},
			key.Filter{Name: "V", Required: key.ModShortcut | key.ModAlt},
			key.Filter{Name: "S", Required: key.ModShortcut | key.ModAlt | key.ModShift},
			key.Filter{Name: ".", Required: key.ModShortcut | key.ModShift},
			key.Filter{Name: ",", Required: key.ModShortcut | key.ModShift},
			key.Filter{Name: "8", Required: key.ModShortcut | key.ModShift},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || d.modalOpen() || d.back.Visible {
			continue
		}
		shift := e.Modifiers.Contain(key.ModShift)
		alt := e.Modifiers.Contain(key.ModAlt)
		switch e.Name {
		case "F":
			d.openFind(findOnly)
		case "H":
			d.openFind(findReplace)
		case "G":
			d.openFind(findGoTo)
		case key.NameF9:
			if e.Modifiers.Contain(key.ModShortcut) {
				d.openFieldDialog() // Ctrl+F9: Word's new field; fielddlg.go
			} else if alt {
				d.toggleFieldCodes()
			} else {
				d.updateFields()
			}
			continue
		case key.NameF3:
			if d.find.what.Text() != "" {
				d.findNext(shift)
			} else {
				d.openFind(findOnly)
			}
			continue
		case "C":
			d.fmtClip = d.ed.CopyFormat()
			d.notice = "Formatting copied"
		case "V":
			if alt {
				d.pasteSpec.open = true
			} else if d.fmtClip != nil {
				d.ed.PasteFormat(d.fmtClip)
				d.edited()
			}
		case "S":
			d.pane.open = !d.pane.open
		case "8":
			// Ctrl+Shift+8 (Ctrl+* in Word).
			d.toggleMarks()
		case ".", ",":
			// Ctrl+Shift+> and < (the shifted keys).
			dir := 1
			if e.Name == "," {
				dir = -1
			}
			d.ed.GrowFont(dir)
			d.edited()
		}
	}
}

// toggleMarks turns Show/Hide ¶ on or off: formatting marks are drawn
// and hidden text is laid out and shown (dotted underline). Exported
// and printed pages never have either.
func (d *window) toggleMarks() {
	d.showMarks = !d.showMarks
	d.eng.SetShowHidden(d.showMarks)
	d.laidOut = -1
}

// toggleFieldCodes shows field codes in place of their results, or the
// results again (Alt+F9); exported and printed pages show results.
func (d *window) toggleFieldCodes() {
	d.showCodes = !d.showCodes
	d.eng.SetShowFieldCodes(d.showCodes)
	d.laidOut = -1
}

// handleEscape closes what Esc closes among these features (their
// dialogs, the Format Painter, the find bar, header editing) and reports
// whether it did.
func (d *window) handleEscape() bool {
	switch {
	case d.cancelMouse():
	case d.v.m.menu.IsOpen():
		d.v.m.menu.Close()
	case d.pasteSpec.open:
		d.pasteSpec.open = false
	case d.newStyle.open:
		d.newStyle.open = false
	case d.hf.nums.open: // before header editing, which it is over
		d.hf.nums.open = false
	case d.pic.open: // Layout or Format Picture, as Cancel
		d.pic.open = false
	case d.margins.open:
		d.margins.open = false
	case d.paper.open:
		d.paper.open = false
	case d.cols.open:
		d.cols.open = false
	case d.split.open:
		d.split.open = false
	case d.psetup.open:
		d.psetup.open = false
	case d.tprops.open:
		d.tprops.open = false
	case d.bdr.open:
		d.bdr.open = false
	case d.painter.armed:
		d.painterOff()
	case d.find.open:
		d.closeFind()
	case d.hf.on:
		d.exitHF()
	default:
		return false
	}
	return true
}

// extraModal reports whether one of these features' dialogs is open.
func (d *window) extraModal() bool {
	return d.pasteSpec.open || d.newStyle.open || d.hf.nums.open || d.pic.open || d.margins.open || d.paper.open || d.cols.open || d.split.open || d.psetup.open || d.tprops.open || d.bdr.open
}

// extraDialogs draws these features' dialogs.
func (d *window) extraDialogs(gtx layout.Context) {
	if d.pasteSpec.open {
		d.pasteSpec.layout(gtx, d)
	}
	if d.newStyle.open {
		d.newStyle.layout(gtx, d)
	}
	if d.hf.nums.open {
		d.hf.nums.layout(gtx, d) // pagenum.go
	}
	if d.pic.open {
		d.pic.layout(gtx, d) // picturedlg.go
	}
	if d.margins.open {
		d.margins.layout(gtx, d) // pagelayout.go
	}
	if d.paper.open {
		d.paper.layout(gtx, d) // pagesetup.go
	}
	if d.cols.open {
		d.cols.layout(gtx, d) // pagesetup.go
	}
	if d.split.open {
		d.split.layout(gtx, d) // tablelayout.go
	}
	if d.psetup.open {
		d.psetup.layout(gtx, d) // pagesetupdlg.go
	}
	if d.tprops.open {
		d.tprops.layout(gtx, d) // tableprops.go
	}
	if d.bdr.open {
		d.bdr.layout(gtx, d) // bordersdlg.go
	}
}

// Paste options.

// pastePlainText pastes the clipboard as text in the caret's formatting
// (Keep Text Only).
func (d *window) pastePlainText(gtx layout.Context) {
	d.pastePlain = true
	gtx.Execute(clipboard.ReadCmd{Tag: &d.v})
}

// pasteSpecial is the Paste Special dialog (Ctrl+Alt+V): paste as
// formatted text (keep source formatting) or unformatted text.
type pasteSpecial struct {
	open       bool
	choice     int
	opts       [2]widget.Clickable
	ok, cancel widget.Clickable
	tag        int
}

// layout draws the dialog and pastes the chosen way on OK.
func (p *pasteSpecial) layout(gtx layout.Context, d *window) {
	for i := range p.opts {
		for p.opts[i].Clicked(gtx) {
			p.choice = i
		}
	}
	for p.ok.Clicked(gtx) {
		p.open = false
		if p.choice == 1 {
			d.pastePlainText(gtx)
		} else {
			d.paste(gtx)
		}
		d.v.focusPending = true
	}
	for p.cancel.Clicked(gtx) {
		p.open = false
		d.v.focusPending = true
	}
	th := d.th
	gui.Modal(gtx, &p.tag, 440, func(gtx layout.Context) layout.Dimensions {
		opt := func(i int, ic *gui.Icon, title, desc string) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return th.Option(gtx, &p.opts[i], ic, title, desc, p.choice == i)
				})
			})
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(th.Label(18, "Paste Special", gui.ChromeText, font.SemiBold).Layout),
			layout.Rigid(layout.Spacer{Height: 12}.Layout),
			layout.Rigid(th.Label(13, "As:", gui.MutedText, font.Normal).Layout),
			layout.Rigid(layout.Spacer{Height: 6}.Layout),
			opt(0, gui.IconContentPaste, "Formatted Text", "Keep the copied text's fonts, styles and paragraph formatting."),
			opt(1, gui.IconClearFormat, "Unformatted Text", "Paste only the text, in the formatting where it goes."),
			layout.Rigid(layout.Spacer{Height: 14}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.Button(gtx, &p.ok, "OK") }),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.SecondaryButton(gtx, &p.cancel, "Cancel") }),
				)
			}),
		)
	})
}

// Format Painter.

// painterState is the Format Painter: armed after a click on its button
// (once) or a double-click (sticky, until Esc or another click).
type painterState struct {
	armed, sticky bool
}

// painterClick runs a click on the Format Painter button.
func (d *window) painterClick(clicks int) {
	p := &d.painter
	if p.armed && clicks < 2 {
		d.painterOff()
		return
	}
	d.fmtClip = d.ed.CopyFormat()
	p.armed, p.sticky = true, clicks >= 2
	d.notice = "Format Painter: select the text to format"
	if p.sticky {
		d.notice += " (Esc to stop)"
	}
}

// painterOff disarms the Format Painter and clears its notice.
func (d *window) painterOff() {
	if d.painter.armed {
		d.painter.armed, d.painter.sticky = false, false
		d.notice = ""
	}
}

// painterRelease applies the painter after a mouse selection.
func (d *window) painterRelease() {
	if !d.painter.armed || d.fmtClip == nil {
		return
	}
	d.ed.PasteFormat(d.fmtClip)
	if !d.painter.sticky {
		d.painterOff()
	}
	d.edited()
}

// previewHome sets up the wordshot preview of these features: the find
// bar (with "the" searched), header or footer editing, the Styles pane,
// New Style or Paste Special.
func (d *window) previewHome(what string) {
	d.relayout()
	switch what {
	case "find", "replace":
		mode := findOnly
		if what == "replace" {
			mode = findReplace
		}
		d.openFind(mode)
		d.find.what.SetText("the")
		d.find.with.SetText("a")
		d.findNext(false)
	case "goto":
		d.openFind(findGoTo)
	case "header", "footer":
		d.enterHF(0, what == "footer")
		if len(d.ed.Para(0).Runs) == 0 {
			d.ed.InsertText("Quarterly report\tDraft\tPage ")
			d.hfInsertField(model.FieldPage)
		}
		d.relayout()
	case "styles":
		d.pane.open = true
	case "newstyle":
		d.newStyle.openFor(d)
	case "paste":
		d.pasteSpec.open = true
	case "marks":
		d.toggleMarks()
	}
}
