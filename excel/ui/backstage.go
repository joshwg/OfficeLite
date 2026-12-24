// The File backstage for spreadsheets: New, Open, Info, Save, Save As and
// Export, and the saving behind them.

package ui

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/x/explorer"

	"officelite/common/doctype"
	"officelite/common/gui"
	"officelite/common/lockfile"
	"officelite/common/recent"
	"officelite/common/version"
	"officelite/excel/fileio"
	"officelite/excel/model"
)

// Tiles in the New section.
var templates = []gui.Template{
	{Name: "Blank workbook", Kind: recent.Spreadsheet},
	{Name: "Blank document", Kind: recent.Document},
}

// Formats offered by Save As, and by Export (text formats only).
var (
	saveFormats   = []fileio.Format{fileio.XLSX, fileio.XLS, fileio.CSV, fileio.TSV}
	exportFormats = []fileio.Format{fileio.CSV, fileio.TSV}
)

// backstageState holds the widgets of ExcelLite's own backstage pages.
type backstageState struct {
	saveFmt    int // index into saveFormats
	saveOpts   [4]widget.Clickable
	saveBtn    widget.Clickable
	exportOpts [2]widget.Clickable
	pdfOpt     widget.Clickable
	printBtn   widget.Clickable
	viaPDFBtn  widget.Clickable
	pdf        pdfState // PDF export and Print via PDF (pdfexport.go)
	info       infoCache
}

// infoCache keeps the Info page's counts, which need a pass over the cells.
type infoCache struct {
	wb       *model.Workbook
	formulas int
	cells    int
}

// backstageConfig is the backstage's templates, recent files and page
// content.
func (a *App) backstageConfig() gui.BackstageConfig {
	return gui.BackstageConfig{
		Templates: templates,
		Recent:    a.recent.Entries(),
		Content:   a.backstagePage,
	}
}

// handleBackstage carries out a backstage action: back, new, open, save
// or close.
func (a *App) handleBackstage(ev gui.BackstageEvent) {
	if ev.Action != gui.ActSave && ev.Action != gui.ActClose {
		// Anything but saving abandons a close waiting for the save
		// (the Save As page "Save changes?" showed), so a later Save As
		// doesn't close the window.
		a.closing = false
	}
	switch ev.Action {
	case gui.ActBack:
		a.grid.focusPending = true
	case gui.ActNew:
		if ev.Template < 0 || ev.Template >= len(templates) {
			return
		}
		a.back.Hide()
		kind := doctype.Spreadsheet
		if templates[ev.Template].Kind == recent.Document {
			kind = doctype.Document
		}
		a.launch(kind, "")
	case gui.ActOpenRecent:
		a.openFile(ev.Entry.Path)
	case gui.ActBrowse:
		a.openDialog()
	case gui.ActBrowseLocal:
		a.openLocal()
	case gui.ActSave:
		a.save()
	case gui.ActClose:
		a.win.Perform(system.ActionClose)
	}
}

// pristine reports whether the window holds an untouched new workbook,
// which Excel replaces when a file is opened.
func (a *App) pristine() bool {
	// Not while a Save As or export runs: its result belongs to this workbook.
	return a.path == "" && !a.modified && !a.loading.Load() && !a.saving.Load()
}

// openFile opens path in this window if it is pristine, otherwise in a new
// window; documents go to a WordLite window (gui.OpenFile).
func (a *App) openFile(path string) {
	a.back.Hide()
	msg := gui.OpenFile(gui.OpenRequest{
		Path:     path,
		Recent:   a.recent,
		Own:      doctype.Spreadsheet,
		Takes:    func(k doctype.Kind) bool { return k != doctype.Document },
		Pristine: a.pristine,
		OpenHere: a.openPath,
		Launch:   a.launch,
	})
	if msg != "" {
		a.errMsg = msg
	}
}

// save writes the workbook back to its file in the file's format, or
// asks where to save it (a new workbook).
func (a *App) save() {
	if a.opening() {
		a.closing = false
		return // nothing to save until the workbook arrives
	}
	if a.ed.active && !a.commitEdit(0, 0) {
		a.closing = false
		return
	}
	f, ok := fileio.FormatFor(a.path)
	if a.path == "" || !ok || a.lk.readOnly {
		a.back.Show(gui.PageSaveAs)
		return
	}
	a.back.Hide()
	a.grid.focusPending = true
	if !a.modified {
		a.notice = "No changes to save"
		a.closeIfClosing()
		return
	}
	path := a.path
	a.confirmMacros(true, func() { a.saveInPlace(f, path) })
}

// saveInPlace writes the workbook to path, its file, in format f, once
// the user has agreed to lose what f can't hold.
func (a *App) saveInPlace(f fileio.Format, path string) {
	a.confirmFormat(f, path, func() {
		// After an AutoSave still writing, never under it (autosave.go).
		if err := a.as.Saver.Save(func() error { return fileio.SaveFile(a.wb, path, f, a.active) }); err != nil {
			a.errMsg = lockfile.SaveError(path, err)
			a.closing = false
			return
		}
		a.modified = false
		a.wb.DropMacros() // the file has none now
		a.dropRecovery()  // recover.go
		a.fileInfo, _ = os.Stat(path)
		a.errMsg = ""
		a.notice = "Saved " + filepath.Base(path) + lossNote(a.wb, f, a.active)
		a.closeIfClosing()
	})
}

// confirmFormat runs save, first asking (once per file) whether to go on
// when format f can't hold everything in the workbook, as Excel warns
// before saving a CSV.
func (a *App) confirmFormat(f fileio.Format, path string, save func()) {
	if path != "" && a.warned == path {
		save()
		return
	}
	warnings := saveWarnings(a.wb, f, a.active)
	if len(warnings) == 0 {
		save()
		return
	}
	msg := "Some features of this workbook can't be saved in " + f.String() + ":\n\n• " +
		strings.Join(warnings, "\n• ") + "\n\nTo keep them, save as an Excel Workbook (*.xlsx)."
	a.dialog.Show("Save as "+strings.TrimPrefix(f.Ext(), ".")+"?", msg, "Save", "Cancel")
	a.answer = func(i int) {
		if i != 0 {
			a.closing = false
			return
		}
		a.warned = path
		save()
	}
}

// saveWarnings lists what saving wb in format f would lose.
func saveWarnings(wb *model.Workbook, f fileio.Format, sheet int) []string {
	var out []string
	if !f.MultiSheet() {
		if len(wb.Sheets) > 1 {
			out = append(out, fmt.Sprintf("Only the active sheet (%q) is saved", wb.Sheets[sheet].Name))
		}
		out = append(out, "Formulas are saved as their values, and formatting is lost")
	}
	return append(out, fileio.Fits(wb, f)...)
}

// lossNote reminds what a single-sheet text format left out.
func lossNote(wb *model.Workbook, f fileio.Format, sheet int) string {
	if f.MultiSheet() {
		return ""
	}
	if len(wb.Sheets) > 1 {
		return fmt.Sprintf(" (values of sheet %q only)", wb.Sheets[sheet].Name)
	}
	return " (values only)"
}

// askSaveBeforeClose asks what to do with unsaved changes when the window
// is being closed.
func (a *App) askSaveBeforeClose() {
	a.menu.Close()
	a.dialog.Show(appName, "Want to save your changes to "+a.wb.Name+"?", "Save", "Don't Save", "Cancel")
	a.answer = func(i int) {
		switch i {
		case 0:
			a.closing = true
			a.save()
		case 1:
			a.mayClose = true
			a.ar.saver.Close() // the changes and their recovery copy go
			if a.win != nil {
				a.win.Perform(system.ActionClose)
			}
		default:
			a.closing = false
		}
	}
}

// closeIfClosing closes the window after the save that a close started.
func (a *App) closeIfClosing() {
	if a.closing && !a.modified && a.win != nil {
		a.win.Perform(system.ActionClose)
	}
}

// baseName is the workbook name without its extension.
func (a *App) baseName() string {
	return strings.TrimSuffix(a.wb.Name, filepath.Ext(a.wb.Name))
}

// saveAs asks for a file name and writes the workbook in format f. A Save
// As makes the new file the window's document; an export does not.
func (a *App) saveAs(f fileio.Format, export bool) {
	if a.saving.Load() || a.opening() {
		return
	}
	if a.ed.active && !a.commitEdit(0, 0) {
		return
	}
	if !export {
		a.confirmMacros(false, func() {
			a.confirmFormat(f, "", func() { a.writeAs(f, false) })
		})
		return
	}
	a.writeAs(f, true)
}

// writeAs asks for a file name, then writes a workbook snapshot in the
// background (gui.SaveAs).
func (a *App) writeAs(f fileio.Format, export bool) {
	a.saveAsJob(f, export).Start()
}

// saveSnap is a Save As or export in progress: wb, a clone of owner taken
// at revision with sheet active, written in format f.
type saveSnap struct {
	owner, wb *model.Workbook
	revision  uint64
	sheet     int
	f         fileio.Format
	export    bool
}

// saveAsJob is the Save As (or export, which leaves the window's file as
// it is) of the workbook in format f.
func (a *App) saveAsJob(f fileio.Format, export bool) gui.SaveAs[saveSnap] {
	j := gui.SaveAs[saveSnap]{
		Name:     a.saveAsName(f), // recover.go
		Save:     a.files.Save,
		Filters:  []gui.FileFilter{gui.FormatFilter(f.String(), f.Ext()), gui.AllFilter},
		Create:   a.expl.CreateFile,
		Declined: explorer.ErrUserDecline,
		Calls:    a.calls,
		Busy:     &a.saving,
		Snapshot: func() saveSnap {
			return saveSnap{owner: a.wb, wb: a.wb.Clone(), revision: a.revision, sheet: a.active, f: f, export: export}
		},
		Write:  func(s saveSnap, w io.Writer) error { return fileio.Write(s.wb, w, s.f, s.sheet) },
		Done:   a.savedSnapshot,
		Cancel: func() { a.closing = false },
	}
	if !export {
		j.Ask = a.askSaveLocked // lock.go
	}
	return j
}

// savedSnapshot runs on the UI goroutine after the Save As or export of
// snapshot s finishes as r says.
func (a *App) savedSnapshot(s saveSnap, r gui.SaveAsResult) {
	path := r.Path
	if r.Err != nil {
		a.errMsg = "Save failed: " + r.Err.Error()
		a.closing = false
		return
	}
	a.errMsg = ""
	a.back.Hide()
	a.grid.focusPending = true
	what := "Saved "
	if s.export {
		what = "Exported "
	}
	a.notice = what + filepath.Base(path) + lossNote(s.wb, s.f, s.sheet)
	if s.export {
		// An export isn't the save a close waits for, and it leaves the
		// backstage, which abandons the close.
		a.closing = false
		return
	}
	if s.owner != a.wb {
		return
	}
	a.wb.DropMacros() // the window's file is the new one, without them
	if a.revision == s.revision {
		a.modified = false
		a.dropRecovery()
	}
	if filepath.IsAbs(path) {
		a.path = path
		a.fileInfo, _ = os.Stat(path)
		if err := a.recent.Add(path, recent.Spreadsheet); err != nil {
			log.Printf("add %s to recent workbooks: %v", path, err)
		}
		a.lk.readOnly = false
		a.lk.doc.Set(path, true)  // the new file's registration and owner file
		a.as.Elsewhere = r.Shared // saved over a file open elsewhere: no AutoSave
		// No longer a recovered workbook, even with edits made during the
		// write (which keep their recovery copy, now for this file).
		a.ar.recovered = nil
	}
	a.wb.Name = filepath.Base(path)
	a.warned = path
	if a.win != nil {
		a.win.Option(windowTitle(a.wb.Name))
	}
	if !a.as.Saver.On() {
		a.autoSaveLoaded() // on for a .xlsx when that's the default (autosave.go)
	}
	a.closeIfClosing()
}

// backstagePage returns the rows of the Info, Save As, Print and Export
// pages.
func (a *App) backstagePage(p gui.Page) []layout.Widget {
	th := a.ui
	bs := &a.bs
	switch p {
	case gui.PageInfo:
		return a.infoPage()
	case gui.PageSaveAs:
		for i := range saveFormats {
			for bs.saveOpts[i].Clicked(a.gtx) {
				bs.saveFmt = i
			}
		}
		for bs.saveBtn.Clicked(a.gtx) {
			a.saveAs(saveFormats[bs.saveFmt], false)
		}
		f := saveFormats[bs.saveFmt]
		rows := []layout.Widget{
			th.Property("File name", a.baseName()+f.Ext()),
			th.Property("Current file", gui.OrNone(a.path, "Not saved yet")),
			th.Heading("Save as type"),
		}
		for i, sf := range saveFormats {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return th.Option(gtx, &bs.saveOpts[i], formatIcon(sf), sf.String(), formatDesc(sf), i == bs.saveFmt)
			})
		}
		rows = append(rows, layout.Spacer{Height: 16}.Layout, func(gtx layout.Context) layout.Dimensions {
			if a.saving.Load() {
				gtx = gtx.Disabled()
			}
			return th.Button(gtx, &bs.saveBtn, "Save")
		})
		if a.errMsg != "" {
			rows = append(rows, layout.Spacer{Height: 12}.Layout, th.Paragraph(a.errMsg, gui.ErrorText))
		}
		return rows
	case gui.PagePrint:
		return a.printPageRows()
	case gui.PageExport:
		for i := range exportFormats {
			for bs.exportOpts[i].Clicked(a.gtx) {
				a.saveAs(exportFormats[i], true)
			}
		}
		rows := []layout.Widget{th.Heading("Change file type")}
		for i, ef := range exportFormats {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return th.Option(gtx, &bs.exportOpts[i], formatIcon(ef), ef.String(), formatDesc(ef), false)
			})
		}
		return append(rows, a.pdfExportRows()...)
	}
	return nil
}

// infoPage returns the rows of the Info page: the file's properties and
// counts, warnings about what isn't shown, AutoRecover, AutoSave and About.
func (a *App) infoPage() []layout.Widget {
	th := a.ui
	wb := a.wb
	if a.bs.info.wb != wb {
		a.bs.info = infoCache{wb: wb}
		for _, sh := range wb.Sheets {
			for r := 0; r < sh.UsedRows(); r++ {
				for c := 0; c < sh.RowLen(r); c++ {
					cell := sh.Get(r, c)
					if cell.Formula != "" {
						a.bs.info.formulas++
					}
					if cell.Formula != "" || cell.Kind != model.KindEmpty {
						a.bs.info.cells++
					}
				}
			}
		}
	}
	sheets := fmt.Sprint(len(wb.Sheets))
	hidden := 0
	for _, sh := range wb.Sheets {
		if sh.Hidden {
			hidden++
		}
	}
	if hidden > 0 {
		sheets += fmt.Sprintf(" (%d hidden)", hidden)
	}
	sh := wb.Sheets[a.active]
	used := "Empty"
	if rows, cols := sh.UsedRows(), sh.UsedCols(); rows > 0 && cols > 0 {
		used = "A1:" + model.CellName(rows-1, cols-1)
	}
	dates := "1900"
	if wb.Date1904 {
		dates = "1904"
	}
	rows := []layout.Widget{
		th.Heading(wb.Name),
		th.Paragraph(gui.OrNone(a.path, "This workbook hasn't been saved yet."), gui.MutedText),
		th.Heading("Properties"),
		th.Property("Type", fileType(a.path)),
	}
	if fi := a.fileInfo; fi != nil {
		rows = append(rows,
			th.Property("Size", gui.ByteSize(fi.Size())),
			th.Property("Modified", fi.ModTime().Format("January 2, 2006 3:04 PM")))
	}
	rows = append(rows,
		th.Property("Sheets", sheets),
		th.Property("Used range", fmt.Sprintf("%s (%s)", used, sh.Name)),
		th.Property("Cells", fmt.Sprint(a.bs.info.cells)),
		th.Property("Formulas", fmt.Sprint(a.bs.info.formulas)),
		th.Property("Defined names", fmt.Sprint(len(wb.Names))),
		th.Property("Date system", dates),
	)
	if len(wb.Warnings) > 0 {
		rows = append(rows, th.Heading("Not shown"))
		for _, w := range wb.Warnings {
			rows = append(rows, th.Paragraph("• "+w, gui.ChromeText))
		}
	}
	rows = append(rows, a.back.AutoRecoverRows(th)...)
	rows = append(rows, a.back.AutoSaveRows(th, ".xlsx")...)
	rows = append(rows, a.back.AppearanceRows(th)...)
	rows = append(rows, a.back.ProofingRows(th)...)
	rows = append(rows, th.Heading("About"),
		th.Paragraph(version.String()+" · "+appName+" · MIT License", gui.MutedText))
	return rows
}

// fileType is the Info page's description of path's file type, by its
// extension.
func fileType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case "":
		return "Excel Workbook (not saved)"
	case ".xlsx":
		return "Excel Workbook"
	case ".xlsm":
		return "Excel Macro-Enabled Workbook (macros are not run)"
	case ".xls":
		return "Excel 97-2003 Workbook"
	case ".csv":
		return "CSV (Comma delimited)"
	case ".tsv", ".txt":
		return "Text (Tab delimited)"
	case ".numbers":
		return "Apple Numbers Spreadsheet (imported; Save As to keep changes)"
	}
	return "Text"
}

// formatIcon is format f's icon: a grid for workbook formats, text for the
// single-sheet text formats.
func formatIcon(f fileio.Format) *gui.Icon {
	if f.MultiSheet() {
		return gui.IconGrid
	}
	return gui.IconText
}

// formatDesc is the line under format f's name in Save As and Export.
func formatDesc(f fileio.Format) string {
	switch f {
	case fileio.XLSX:
		return "All sheets, formulas and formatting"
	case fileio.XLS:
		return "For Excel 97-2003: up to 65,536 rows and 256 columns per sheet"
	case fileio.CSV:
		return "Values of the active sheet, separated by commas"
	case fileio.TSV:
		return "Values of the active sheet, separated by tabs"
	}
	return ""
}

// windowTitle is the window title option for a workbook named name.
func windowTitle(name string) app.Option { return app.Title(name + " - " + appName) }
