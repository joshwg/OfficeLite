// FileDrop in the browser: files dragged from the user's computer onto
// the page. The page (web/server/static/drop.js) reads them and calls
// officewebDropFiles with each one's name and contents; they go to the
// window that last had an event, the one the user is looking at.

//go:build js

package gui

import (
	"sync"
	"syscall/js"

	"gioui.org/app"
	"gioui.org/io/event"
)

// pageDrop is the page's officewebDropFiles and the window it serves.
var pageDrop struct {
	once sync.Once
	mu   sync.Mutex
	to   *FileDrop // nil once that window is gone
}

// listen makes f's window the one the page's dropped files go to,
// setting up officewebDropFiles on the first call; a closed window lets
// go.
func (f *FileDrop) listen(e event.Event) {
	pageDrop.once.Do(func() {
		js.Global().Set("officewebDropFiles", js.FuncOf(dropFiles))
	})
	pageDrop.mu.Lock()
	defer pageDrop.mu.Unlock()
	if _, closed := e.(app.DestroyEvent); closed {
		if pageDrop.to == f {
			pageDrop.to = nil
		}
		return
	}
	pageDrop.to = f
}

// dropFiles is officewebDropFiles(files): files is an array of
// {name, data}, data a Uint8Array or null for one the page couldn't read
// (a folder), all from one drop.
func dropFiles(_ js.Value, args []js.Value) any {
	if len(args) == 0 {
		return nil
	}
	list := args[0]
	files := make([]droppedData, list.Length())
	for i := range files {
		v := list.Index(i)
		files[i].name = v.Get("name").String()
		if b := v.Get("data"); b.Truthy() {
			files[i].data = make([]byte, b.Get("length").Int())
			js.CopyBytesToGo(files[i].data, b)
		}
	}
	pageDrop.mu.Lock()
	f := pageDrop.to
	pageDrop.mu.Unlock()
	if f != nil {
		f.addData(files)
	}
	return nil
}
