// The program icon on a window's title bar and in the taskbar, where the
// platform takes it from the window (X11; see windowicon_x11.go).

package gui

import "gioui.org/io/event"

// AppIcon is the program icon as a PNG, set by the program before it opens
// a window. Without it, windows get no icon of their own.
var AppIcon []byte

// WindowIcon gives the window the program icon when e is the event that
// introduces its platform window. Every window's event loop passes it its
// events.
func WindowIcon(e event.Event) { setWindowIcon(e) }
