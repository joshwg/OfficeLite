// Command officelite opens spreadsheets (ExcelLite) and documents
// (WordLite). Each file gets its own window; all windows share one process
// and one font library, and the program exits when the last one closes.
// On a Mac, as the application OfficeLite.app (officelite.sh --app), it
// also opens the files the system hands it: one double-clicked in the
// Finder or dropped on its icon (files_darwin.go).
// A Word template (.dotx, .dot) starts a new document based on it, as
// double-clicking one in Explorer does in Word; --edit opens it instead.
// Started without a file, it asks which app to start (chooser.go), unless
// --excel or --word says.
//
//	officelite [--excel | --word] [--edit] [file ...]
//	officelite --version
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"slices"
	"sync"
	"sync/atomic"

	"gioui.org/app"
	"gioui.org/io/system"

	"officelite/common/autorecover"
	"officelite/common/autosave"
	"officelite/common/doctype"
	"officelite/common/gui"
	"officelite/common/limits"
	"officelite/common/lockfile"
	"officelite/common/proof"
	"officelite/common/version"
	excelui "officelite/excel/ui"
	wordui "officelite/word/ui"
)

// main parses the flags, offers any crashed session's copies for recovery,
// opens a window per file (or, without one, the start window or the blank
// one asked for) and runs until the last window closes.
func main() {
	excel := flag.Bool("excel", false, "open files as spreadsheets; with no files, start a blank workbook")
	word := flag.Bool("word", false, "open files as documents; with no files, start a blank document")
	editTemplate := flag.Bool("edit", false, "open Word templates (.dotx, .dot) for editing instead of starting a new document from them")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Usage = func() {
		if _, err := fmt.Fprintf(flag.CommandLine.Output(), "usage: officelite [--excel | --word] [--edit] [file ...]\n"); err != nil {
			log.Print(err)
		}
		flag.PrintDefaults()
	}
	flag.Parse()
	if *excel && *word {
		if _, err := fmt.Fprintln(flag.CommandLine.Output(), "officelite: --excel and --word can't be used together"); err != nil {
			log.Print(err)
		}
		flag.Usage()
		os.Exit(2)
	}
	if *showVersion {
		fmt.Println(version.String())
		return
	}

	gui.OfferAppearance()    // the first window asks for light or dark, if never chosen
	gui.OfferModelDownload() // and then whether to download the grammar model
	fonts := gui.NewFontLibrary(gui.DefaultFontDirs()...)
	// Quit on a Mac closes every window, each asking about its unsaved
	// changes, rather than ending the program (quit_darwin.go).
	handleQuit(openWindows.closeAll)
	// Ctrl+Tab and Option+Tab on a Mac, which Gio drops (literaltab_darwin.go).
	gui.OnLiteralTab = openWindows.invalidateAll
	handleLiteralTab()
	handleSettingsMenu() // Settings… in the Mac's application menu (settings_darwin.go)
	proof.OnModelResults = openWindows.invalidateAll
	var windows sync.WaitGroup
	var started atomic.Int32 // windows this process has started
	// Recovery copies left by an OfficeLite that crashed, found before
	// this one's windows write their own.
	// Claimed at once, so that an OfficeLite started at the same moment
	// doesn't list them too.
	orphans := autorecover.ClaimAll(autorecover.Orphans(""))
	// open starts a window; windows call it for New, Open and recent files.
	// In the browser, once a window is up, it opens a new tab instead (openTab).
	// A file already open in a window (of this process or another
	// OfficeLite's) brings that window to the front instead.
	var open func(kind doctype.Kind, path string)
	// openTemplate starts a WordLite window with a new document based on
	// a template, which may be open for editing elsewhere.
	var openTemplate func(path string)
	// start opens a window for a file or, with rec, a recovered copy, or
	// for a new document from template, or for data, a file without a
	// path (the browser's, page_js.go).
	start := func(kind doctype.Kind, path, template string, rec *autorecover.Entry, data []byte) {
		started.Add(1)
		windows.Add(1)
		closeChooser() // after the Add, so that the program does not end
		go func() {
			defer windows.Done()
			pages.opened(kind)
			defer pages.closed(kind)
			w := new(app.Window)
			ws := openWindows.add(w)
			defer ws.remove(w)
			var err error
			if kind == doctype.Document {
				err = wordui.Run(w, wordui.Config{Path: path, Template: template, Fonts: fonts,
					Launch: open, LaunchTemplate: openTemplate, Recovered: rec, Data: data})
			} else {
				err = excelui.Run(w, excelui.Config{Path: path, Fonts: fonts, Launch: open, Recovered: rec, Data: data})
			}
			if err != nil {
				log.Print(err)
			}
		}()
	}
	open = func(kind doctype.Kind, path string) {
		if path != "" && lockfile.Activate(path) {
			return
		}
		if started.Load() > 0 && openTab(kind, path) {
			return // the browser: a new tab, not a window inside this page
		}
		start(kind, path, "", nil, nil)
	}
	openTemplate = func(path string) { start(doctype.Document, "", path, nil, nil) }
	// offerRecovery shows the Document Recovery window for the orphans, or
	// releases them when no window started. It must run once the windows
	// asked for have started: on a Mac without a file that is only after
	// blankUnlessFile has decided, and before 2026-12-22 the check ran
	// first, so a Mac started from the Dock or the Finder never offered
	// recovery and quietly released the copies.
	offerRecovery := func() {
		if len(orphans) > 0 && started.Load() == 0 {
			for _, e := range orphans {
				if err := autorecover.Release(e); err != nil {
					log.Printf("release AutoRecover copy %s: %v", e.Copy, err)
				}
			}
		}
		if len(orphans) > 0 && started.Load() > 0 {
			windows.Add(1)
			go func() {
				defer windows.Done()
				w := new(app.Window)
				ws := openWindows.add(w)
				defer ws.remove(w)
				runRecovery(w, fonts, orphans, func(e autorecover.Entry) {
					kind := doctype.Spreadsheet
					if e.App == autorecover.Word {
						kind = doctype.Document
					}
					start(kind, "", "", &e, nil)
				})
			}()
		}
	}
	recoveryLater := false // offerRecovery waits for blankUnlessFile
	forced := doctype.Unknown
	switch {
	case *excel:
		forced = doctype.Spreadsheet
	case *word:
		forced = doctype.Document
	}
	// openPath opens a file named on the command line or handed over by
	// the system.
	openPath := func(path string) {
		kind := forced
		if kind == doctype.Unknown {
			// Unreadable or unrecognized files go to the spreadsheet window,
			// which reports load errors and tries unknown text as CSV.
			kind, _ = doctype.DetectFile(path)
		}
		if kind == doctype.Document && doctype.IsTemplate(path) && !*editTemplate {
			// As Word does from Explorer: a template opens a new document.
			openTemplate(path)
			return
		}
		open(kind, path)
	}
	if flag.NArg() == 0 {
		if data := localFile(); data != nil {
			kind := doctype.Spreadsheet
			if forced == doctype.Document {
				kind = doctype.Document
			}
			start(kind, "", "", nil, data) // a file from another tab
		} else {
			// Unless the system is about to hand over the file the
			// program was started for (files_darwin.go). The wait counts
			// as a window, so that the program does not end during it.
			windows.Add(1)
			recoveryLater = true
			blankUnlessFile(func(file bool) {
				defer windows.Done()
				if !file && forced == doctype.Unknown {
					// Ask which app; recovery waits for the answer.
					windows.Add(1)
					go func() {
						defer windows.Done()
						w := new(app.Window)
						ws := openWindows.add(w)
						defer ws.remove(w)
						runChooser(w, fonts, func(kind doctype.Kind) { open(kind, "") })
						offerRecovery()
					}()
					return
				}
				if !file {
					open(forced, "")
				}
				offerRecovery() // a window is up, the blank one or the handed file's
			})
		}
	}
	var opened []os.FileInfo
	for _, path := range flag.Args() {
		// A window registers its file only once it is up, so the same file
		// named twice would get two windows; open it once.
		if fi, err := os.Stat(path); err == nil {
			if slices.ContainsFunc(opened, func(o os.FileInfo) bool { return os.SameFile(o, fi) }) {
				continue
			}
			opened = append(opened, fi)
		}
		openPath(path)
	}

	// Recovery is offered only by an OfficeLite that stays: when every file
	// went to another one, the copies wait for the next start.
	if !recoveryLater {
		offerRecovery()
	}

	// With every file handed to the OfficeLite that has it open, there is
	// no window and the program ends here.
	go func() {
		windows.Wait()
		gui.FlushPrints(limits.PrintExitTimeout)   // documents on their way to a printer
		autorecover.Flush(limits.ExitFlushTimeout) // the closed windows' copies deleted
		autosave.Flush(limits.ExitFlushTimeout)    // and their AutoSaves written
		os.Exit(0)
	}()
	runApp(openPath)
}

// windowSet is the program's open windows, for Quit.
type windowSet struct {
	mu sync.Mutex
	ws map[*app.Window]bool
}

// openWindows is the program's windowSet.
var openWindows windowSet

// add records w as open and returns the set, so that the caller can defer
// its remove.
func (s *windowSet) add(w *app.Window) *windowSet {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ws == nil {
		s.ws = map[*app.Window]bool{}
	}
	s.ws[w] = true
	return s
}

// remove forgets w, which has closed.
func (s *windowSet) remove(w *app.Window) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.ws, w)
}

// invalidateAll asks every open window to draw again: when the grammar
// model has read more sentences (proof.OnModelResults).
func (s *windowSet) invalidateAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for w := range s.ws {
		w.Invalidate()
	}
}

// closeAll asks every open window to close, as its close button does: a
// window with unsaved changes asks first.
func (s *windowSet) closeAll() {
	s.mu.Lock()
	ws := make([]*app.Window, 0, len(s.ws))
	for w := range s.ws {
		ws = append(ws, w)
	}
	s.mu.Unlock()
	for _, w := range ws {
		w.Perform(system.ActionClose)
	}
}
