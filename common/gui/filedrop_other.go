// The FileDrop stub for platforms other than Windows and the browser.

//go:build !windows && !js

package gui

import "gioui.org/io/event"

// listen does nothing: files dragged onto a window aren't taken outside
// Windows and the browser.
func (f *FileDrop) listen(event.Event) {}
