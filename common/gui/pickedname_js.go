// The name of the file the browser's file picker gave. gioui.org/x/explorer
// returns only the file's contents, so a CSV or other plain-text file
// could not be told from its bytes and opened in whichever app asked
// (WordLite showed a .csv as text). A capturing listener on the page sees
// each file input's change before explorer's own listener does and keeps
// the chosen file's name.

//go:build js

package gui

import (
	"sync"
	"syscall/js"
)

var (
	pickedOnce sync.Once
	pickedMu   sync.Mutex
	pickedName string // the last file the picker gave, "" for none
)

// watchPicked installs the listener once and forgets the last name, ahead
// of showing the picker.
func watchPicked() {
	pickedOnce.Do(func() {
		onChange := js.FuncOf(func(_ js.Value, args []js.Value) any {
			t := args[0].Get("target")
			if t.Get("tagName").String() != "INPUT" || t.Get("type").String() != "file" {
				return nil
			}
			name := ""
			if files := t.Get("files"); files.Truthy() && files.Get("length").Int() > 0 {
				name = files.Index(0).Get("name").String()
			}
			pickedMu.Lock()
			pickedName = name
			pickedMu.Unlock()
			return nil
		})
		opts := js.Global().Get("Object").New()
		opts.Set("capture", true)
		js.Global().Call("addEventListener", "change", onChange, opts)
	})
	pickedMu.Lock()
	pickedName = ""
	pickedMu.Unlock()
}

// picked is the name of the file the picker last gave.
func picked() string {
	pickedMu.Lock()
	defer pickedMu.Unlock()
	return pickedName
}
