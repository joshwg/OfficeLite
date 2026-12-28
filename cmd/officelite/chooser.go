// The start window's event loop: WordLite or ExcelLite, when OfficeLite is
// started without a file.

package main

import (
	"log"
	"sync"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"

	"officelite/common/doctype"
	"officelite/common/gui"
	"officelite/common/version"
)

// chooser is the start window while it is open. Any other window that
// starts closes it: the one chosen, or on a Mac a file opened from the
// Finder meanwhile.
var chooser struct {
	sync.Mutex
	w *app.Window
}

// closeChooser closes the start window, if it is open.
func closeChooser() {
	chooser.Lock()
	w := chooser.w
	chooser.w = nil
	chooser.Unlock()
	if w != nil {
		w.Perform(system.ActionClose)
	}
}

// runChooser shows the start window in w until it closes. choose starts a
// blank window of the kind the user picks, which closes this one.
func runChooser(w *app.Window, fonts *gui.FontLibrary, choose func(doctype.Kind)) {
	w.Option(app.Title(version.Product), app.Size(gui.ChooserWidth, gui.ChooserHeight),
		app.MinSize(gui.ChooserWidth, gui.ChooserHeight), app.MaxSize(gui.ChooserWidth, gui.ChooserHeight))
	w.Perform(system.ActionCenter)
	chooser.Lock()
	chooser.w = w
	chooser.Unlock()
	defer func() {
		chooser.Lock()
		defer chooser.Unlock()
		if chooser.w == w {
			chooser.w = nil // closed by the user
		}
	}()
	c := gui.NewChooser(fonts, choose, closeChooser)
	defer gui.WatchAppearance(w.Invalidate)() // redraw when it turns dark or light
	var ops op.Ops
	for {
		e := w.Event()
		gui.WindowIcon(e)
		switch e := e.(type) {
		case app.DestroyEvent:
			if e.Err != nil {
				log.Print(e.Err)
			}
			return
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			release := c.Frame() // in the light or dark palette
			c.Layout(gtx)
			release()
			e.Frame(gtx.Ops)
		}
	}
}
