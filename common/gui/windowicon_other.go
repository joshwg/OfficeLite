// The window icon stub: Windows takes it from the .exe's resource, the Mac
// from the application, Wayland from the .desktop file, and the browser
// from the page.

//go:build !(linux && !android && !nox11)

package gui

import "gioui.org/io/event"

// setWindowIcon does nothing here.
func setWindowIcon(event.Event) {}
