// Window chrome: the menu bar and its commands, the frame layout, the
// title bar, and the status bar with its word count and zoom control.

package ui

import (
	"fmt"
	"image"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"

	"officelite/common/doctype"
	"officelite/common/gui"
	"officelite/word/model"
)

// Menu bar entries.
const (
	menuFile = iota
	menuHome
	menuInsert
	menuLayout
	menuReview // review.go
	menuView
	menuTable // the contextual Table tab, shown in a table (tablelayout.go)
)

// Home menu items (indexes into its Items).
const (
	homeUndo = iota
	homeRedo
	_
	homeCut
	homeCopy
	homePaste
	homeSelectAll
	_
	homeBold
	homeItalic
	homeUnderline
	_
	homeNormal
	homeH1
	homeH2
	homeH3
	homeClear
	homeModify
)

// menus builds the menu bar for this frame, with Undo/Redo labels and
// enabled states taken from the editor.
func (d *window) menus() []gui.Menu {
	sel := !d.ed.Sel.Empty()
	menus := []gui.Menu{
		menuFile: {Label: "File", Primary: true},
		menuHome: {Label: "Home", Tab: true, Selected: d.tab == tabHome, Items: append([]gui.MenuItem{
			{Label: gui.HistoryLabel("Undo", d.ed.UndoLabels()), Shortcut: "Ctrl+Z", Disabled: !d.ed.CanUndo(), Tip: "Undo your last action."},
			{Label: gui.HistoryLabel("Redo", d.ed.RedoLabels()), Shortcut: "Ctrl+Y", Disabled: !d.ed.CanRedo(), Tip: "Redo your last action."},
			{Separator: true},
			{Label: "Cut", Shortcut: "Ctrl+X", Disabled: !sel, Tip: "Move the selection to the Clipboard."},
			{Label: "Copy", Shortcut: "Ctrl+C", Disabled: !sel, Tip: "Copy the selection to the Clipboard."},
			{Label: "Paste", Shortcut: "Ctrl+V", Tip: "Add content from the Clipboard."},
			{Label: "Select All", Shortcut: "Ctrl+A", Tip: "Select the whole document."},
			{Separator: true},
			{Label: "Bold", Shortcut: "Ctrl+B", Tip: "Make your text bold."},
			{Label: "Italic", Shortcut: "Ctrl+I", Tip: "Italicize your text."},
			{Label: "Underline", Shortcut: "Ctrl+U", Tip: "Underline your text."},
			{Separator: true},
			{Label: "Normal", Shortcut: "Ctrl+Shift+N", Tip: "Apply the Normal paragraph style."},
			{Label: "Heading 1", Shortcut: "Ctrl+Alt+1", Tip: "Apply the Heading 1 style."},
			{Label: "Heading 2", Shortcut: "Ctrl+Alt+2", Tip: "Apply the Heading 2 style."},
			{Label: "Heading 3", Shortcut: "Ctrl+Alt+3", Tip: "Apply the Heading 3 style."},
			{Label: "Clear Formatting", Shortcut: "Ctrl+Space", Tip: "Remove character formatting from the selection."},
			{Label: "Modify Style…", Tip: "Change the formatting of the current style."},
		}, d.homeExtraItems()...)},
		menuInsert: {Label: "Insert", Items: d.insertMenu()},
		menuLayout: d.layoutMenu(),
		menuReview: d.reviewMenu(),
		menuView: {Label: "View", Items: []gui.MenuItem{
			{Label: "Zoom In", Shortcut: "Ctrl++", Tip: "Make the page bigger on screen."},
			{Label: "Zoom Out", Shortcut: "Ctrl+-", Tip: "Make the page smaller on screen."},
			{Label: "100%", Shortcut: "Ctrl+0", Tip: "Zoom to the page's actual size."},
			{Label: "Page Width", Checked: d.v.fit == fitWidth, Tip: "Zoom so the page fills the window's width."},
			{Separator: true},
			{Label: "Field Codes", Shortcut: "Alt+F9", Checked: d.showCodes, Tip: "Show field codes ({ PAGE }) instead of their results."},
		}},
	}
	return append(menus, d.tableMenus()...)
}

// menuChosen runs the menu item ev names, or switches to the ribbon tab
// whose header was clicked.
func (d *window) menuChosen(ev gui.MenuEvent) {
	if ev.Menu == gui.MenuApp {
		d.showSettings()
		return
	}
	if ev.Item == gui.MenuTab {
		tab := d.tab
		switch ev.Menu {
		case menuHome:
			tab = tabHome
		case menuLayout:
			tab = tabLayout
		case menuTable:
			tab = tabTable
		}
		d.fold.Tab(tab == d.tab)
		d.tab = tab
		return
	}
	if d.opening() && (ev.Menu == menuHome || ev.Menu == menuInsert || ev.Menu == menuLayout || ev.Menu == menuReview || ev.Menu == menuTable) {
		return // editing commands wait for the document (ui.go)
	}
	switch ev.Menu {
	case menuFile:
		d.back.Show(gui.PageHome)
		return
	case menuHome:
		switch ev.Item {
		case homeUndo:
			d.ed.Undo()
		case homeRedo:
			d.ed.Redo()
		case homeCut:
			d.copy(d.gtx, true)
		case homeCopy:
			d.copy(d.gtx, false)
		case homePaste:
			d.paste(d.gtx)
		case homeSelectAll:
			d.ed.SelectAll()
		case homeBold:
			d.ed.ToggleBold()
		case homeItalic:
			d.ed.ToggleItalic()
		case homeUnderline:
			d.ed.ToggleUnderline()
		case homeNormal:
			d.applyStyle(d.normalID())
		case homeH1, homeH2, homeH3:
			d.applyHeading(ev.Item - homeH1 + 1)
		case homeClear:
			d.ed.ClearCharFormatting()
		case homeModify:
			d.dlg.openFor(d, d.ed.ParaStyleID(d.ed.Sel.Caret.Para))
		default:
			d.homeExtra(ev.Item)
		}
	case menuInsert:
		d.insertChosen(ev.Item)
	case menuLayout:
		d.layoutChosen(ev.Item) // pagelayout.go
	case menuReview:
		d.reviewChosen(ev.Item) // review.go
	case menuTable:
		d.tableChosen(ev.Item) // tablelayout.go
	case menuView:
		switch ev.Item {
		case 0:
			d.setZoom(d.v.zoom + 0.1)
		case 1:
			d.setZoom(d.v.zoom - 0.1)
		case 2:
			d.setZoom(1)
		case 3:
			d.v.fit = fitWidth // touch.go
		case 5:
			d.toggleFieldCodes()
		}
	}
	d.edited()
}

// layout draws one frame: title bar, menu, toolbar, bars, the page view
// with its scrollbar and styles pane, the status bar, then any open
// dialogs on top. While a document is still opening the editing chrome
// is disabled.
func (d *window) layout(gtx layout.Context) {
	d.gtx = gtx
	d.takeDrops() // drop.go
	d.globalKeys(gtx)
	if d.settings.Asked() {
		d.showSettings() // from the Mac's application menu
	}
	opening := d.opening() // a placeholder document: no editing (ui.go)
	if !opening {
		d.extraKeys(gtx)
	}
	// edit is gtx for the editing chrome, disabled while opening.
	edit := func(w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if opening {
				gtx = gtx.Disabled()
			}
			return w(gtx)
		}
	}
	defer d.autoSaveFrame() // after this frame's edits (autosave.go)
	gui.FillRect(gtx.Ops, image.Rectangle{Max: gtx.Constraints.Max}, gui.ChromeBG)
	d.relayout()
	d.fold.Update(gtx)
	d.menu.Folded = !d.fold.Shown()
	title := func(gtx layout.Context) layout.Dimensions { return d.fold.Title(gtx, d.titleBar) }
	if d.back.Visible {
		layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(title),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return d.back.Layout(gtx, d.th, d.backstageConfig(), d.handleBackstage)
			}),
		)
	} else {
		layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(title),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return d.menu.Layout(gtx, d.th, d.menus(), d.menuChosen)
			}),
			layout.Rigid(edit(func(gtx layout.Context) layout.Dimensions {
				return d.fold.Layout(gtx, d.toolbar)
			})),
			layout.Rigid(edit(d.hfBar)),
			layout.Rigid(edit(d.findBarLayout)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Flexed(1, d.layoutDoc),
							layout.Rigid(d.hScrollbar), // touch.go
						)
					}),
					layout.Rigid(d.vScrollbar),
					layout.Rigid(edit(d.stylesPaneLayout)),
					layout.Rigid(edit(d.commentsPaneLayout)),
				)
			}),
			layout.Rigid(d.statusBar),
		)
	}
	if d.dlg.open {
		d.dlg.layout(gtx, d)
	}
	d.ins.layout(gtx, d)
	d.extraDialogs(gtx)
	if d.confirm.show {
		d.confirm.layout(gtx, d)
	}
	if d.lossy.Visible {
		d.lossyLayout(gtx)
	}
	d.lockLayout(gtx)            // lock.go
	d.th.Spell.Layout(gtx, d.th) // the text boxes' spelling menu, over everything
	d.look.Layout(gtx, d.th)     // the first start's light-or-dark question, over all
	d.askModel.Layout(gtx, d.th) // then whether to download the grammar model
	d.updateTitle()
}

// relayout brings the page layout up to date with the document.
func (d *window) relayout() {
	if d.laidOut == d.ed.Version {
		return
	}
	ps, all := d.ed.TakeDirty()
	d.hfSync()
	d.eng.Invalidate(ps, all)
	d.eng.Layout()
	d.laidOut = d.ed.Version
	d.hfAfterLayout()
}

// edited runs after any command: the layout catches up, the caret is
// shown and kept in view.
func (d *window) edited() {
	d.relayout()
	d.v.ensureCaret = true
	d.v.focusPending = !d.back.Visible
	d.v.resetBlink()
}

// showSettings opens the settings page (gui/settings.go), unless a dialog
// is open.
func (d *window) showSettings() {
	if d.modalOpen() {
		return
	}
	d.menu.Close()
	d.back.Show(gui.PageSettings)
}

// globalKeys handles shortcuts that work regardless of focus.
func (d *window) globalKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: "N", Required: key.ModShortcut},
			key.Filter{Name: "O", Required: key.ModShortcut},
			key.Filter{Name: "S", Required: key.ModShortcut},
			key.Filter{Name: "P", Required: key.ModShortcut},
			key.Filter{Name: "W", Required: key.ModShortcut},
			key.Filter{Name: ",", Required: key.ModShortcut},
			key.Filter{Name: key.NameF12, Optional: key.ModShortcut},
			key.Filter{Name: key.NameEscape},
			key.Filter{Name: "+", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: "=", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: "-", Required: key.ModShortcut},
			key.Filter{Name: "0", Required: key.ModShortcut},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameEscape && d.th.Spell.Close() {
			continue // Esc closed a text box's spelling menu, and nothing else
		}
		switch e.Name {
		case "O", "S", "P", key.NameF12:
			if d.modalOpen() {
				continue // the dialog has the keyboard
			}
		}
		if e.Name != key.NameEscape && d.nameEd.Active() {
			// The title bar's name being typed is taken first, as when it
			// loses the focus; one that breaks a rule keeps it open.
			if name, ok := d.nameEd.Finish(d.doc.Name); ok {
				d.renameUntitled(name)
			} else if d.nameEd.Active() {
				continue
			}
		}
		switch e.Name {
		case "N":
			d.cfg.Launch(doctype.Document, "")
		case "O":
			d.menu.Close()
			d.back.Show(gui.PageOpen)
		case "S":
			d.menu.Close()
			d.save()
		case "P":
			d.menu.Close()
			d.back.Show(gui.PagePrint)
		case ",":
			if gui.SettingsKey() {
				d.showSettings()
			}
		case "W":
			d.close()
		case key.NameF12:
			d.menu.Close()
			if e.Modifiers.Contain(key.ModShortcut) {
				d.openDialog() // Ctrl+F12, as in Word
			} else {
				d.back.Show(gui.PageSaveAs)
			}
		case key.NameEscape:
			switch {
			case d.nameEd.Active():
				d.nameEd.Cancel() // the title bar's name keeps its old one
			case d.lk.dlg.Visible:
				d.lk.dlg.Hide()
				d.lockAnswer(-1)
			case d.lossy.Visible:
				d.lossy.Hide()
				d.lossyGo = nil
				d.closeAfterSave = false
			case d.confirm.show:
				d.confirm.show = false
				d.closeAfterSave = false
			case d.dlg.open:
				d.dlg.open = false
			case d.ins.modal():
				d.ins.close(d)
			case d.menu.IsOpen():
				d.menu.Close()
			case d.back.Visible:
				d.back.Hide()
				d.closeAfterSave = false // as the Back arrow does
			case d.handleEscape():
			}
			d.v.focusPending = true
		case "+", "=":
			d.setZoom(d.v.zoom + 0.1)
		case "-":
			d.setZoom(d.v.zoom - 0.1)
		case "0":
			d.setZoom(1)
		}
	}
}

// close asks the window to close; the close handler (ui.go) may still
// ask about unsaved changes.
func (d *window) close() {
	if d.win != nil {
		d.win.Perform(system.ActionClose)
	}
}

// setZoom sets the page zoom, clamped to 10%–500%, keeping the caret in view.
func (d *window) setZoom(z float64) {
	d.v.zoom = min(max(z, 0.1), 5)
	d.v.fit = fitNone // the user's zoom stays (touch.go)
	d.v.ensureCaret = true
}

// titleBar draws the accent bar: app name, AutoSave switch, and the
// document name with its modified dot and save status.
func (d *window) titleBar(gtx layout.Context) layout.Dimensions {
	can := d.canRenameUntitled()
	if name, ok := d.nameEd.Update(gtx, d.doc.Name, can); ok {
		d.renameUntitled(name)
	}
	return gui.TitleBar(gtx, d.th, accent, appName, d.docName(), d.modified(), d.autoSaveStatus(gtx), d.autoSaveSwitch, &d.nameEd, can)
}

// canRenameUntitled reports whether the title bar may rename the
// document: one never saved to a file (Document1), not being loaded or
// saved.
func (d *window) canRenameUntitled() bool {
	return d.path == "" && !d.opening() && !d.saving.Load() && !d.lk.readOnly
}

// renameUntitled gives a document that has never been saved a new name,
// which the window title shows and the first Save offers.
func (d *window) renameUntitled(name string) {
	d.doc.Name = name
	d.updateTitle()
	d.v.focusPending = true
}

// statsCache keeps the word count, which needs a pass over the text.
type statsCache struct {
	version             int
	valid               bool
	paras, words, chars int
}

// docStats returns the document's counts, recomputed only when the
// document version has changed.
func (d *window) docStats() *statsCache {
	if !d.stats.valid || d.stats.version != d.ed.Version {
		d.stats.paras, d.stats.words, d.stats.chars = d.doc.Stats()
		d.stats.version, d.stats.valid = d.ed.Version, true
	}
	return &d.stats
}

// statusBar draws the bottom bar: page and word counts (of the selection
// when there is one), the current message — loading, saving, error,
// notice or the first load warning — and the zoom control.
func (d *window) statusBar(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(24)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	w := gtx.Constraints.Max.X
	gui.FillRect(gtx.Ops, image.Rect(0, 0, w, h), gui.ChromeBG)
	gui.HLine(gtx.Ops, 0, w, 0, 1, gui.ChromeLine)

	left := fmt.Sprintf("Page %d of %d", d.ceng().PageOfPos(d.ed.Sel.Caret)+1, max(len(d.eng.Pages), 1))
	words := d.docStats().words
	left += fmt.Sprintf("     %d words", words)
	if !d.ed.Sel.Empty() {
		left = fmt.Sprintf("Page %d of %d     %d of %d words", d.ceng().PageOfPos(d.ed.Sel.Caret)+1, len(d.eng.Pages),
			countWords(d.ed.Copy()), words)
	}
	msg, msgColor := "", gui.MutedText
	switch {
	case d.loading.Load():
		msg = "Loading…"
	case d.saving.Load():
		msg = "Saving…"
	case d.errMsg != "":
		msg, msgColor = d.errMsg, gui.ErrorText
	case d.notice != "":
		msg = d.notice
	case len(d.doc.Warnings) > 0:
		msg = d.doc.Warnings[0]
		if n := len(d.doc.Warnings); n > 1 {
			msg += fmt.Sprintf(" (+%d more)", n-1)
		}
	}
	return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return gui.Middle(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(d.th.Label(12, left, gui.ChromeText, font.Normal).Layout),
				layout.Rigid(layout.Spacer{Width: 24}.Layout),
				layout.Flexed(1, d.th.Label(12, msg, msgColor, font.Normal).Layout),
				layout.Rigid(layout.Spacer{Width: 16}.Layout),
				layout.Rigid(d.zoomControl),
			)
		})
	})
}

// countWords returns the number of words in a copied fragment.
func countWords(f *model.Fragment) int {
	n := 0
	for _, p := range f.Paras {
		_, w, _ := (&model.Document{Body: []model.Block{p}}).Stats()
		n += w
	}
	return n
}

// zoomControl is the status bar's "−  100%  +".
func (d *window) zoomControl(gtx layout.Context) layout.Dimensions {
	next, changed, dims := d.v.zoomCtl.Layout(gtx, d.th, d.v.zoom)
	if changed {
		d.setZoom(next)
	}
	return dims
}
