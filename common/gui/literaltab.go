// A tab character asked for by a key the toolkit does not deliver. On a
// Mac, Gio passes Tab on only alone or with Shift: AppKit reports Ctrl+Tab
// and Option+Tab to no command, and Gio drops them (found 2026-12-28 by
// typing into WordLite through AppKit's event queue). The program catches
// them before Gio (cmd/officelite/literaltab_darwin.go) and asks here; the
// window with the keyboard focus types the tab when it next draws.

package gui

import (
	"sync"
	"time"
)

// OnLiteralTab, set by the program, wakes the windows so that the
// focused one draws and takes the tab.
var OnLiteralTab func()

var literalTab struct {
	sync.Mutex
	n  int
	at time.Time
}

// literalTabWait is how long a request waits for a window to take it; a
// window without the focus never does, and a tab must not turn up later.
const literalTabWait = time.Second

// RequestLiteralTab asks the focused window for a tab character.
func RequestLiteralTab() {
	literalTab.Lock()
	literalTab.n++
	literalTab.at = time.Now()
	literalTab.Unlock()
	if f := OnLiteralTab; f != nil {
		f()
	}
}

// TakeLiteralTabs returns how many tab characters were asked for, and
// clears them: none if the last request is older than literalTabWait.
func TakeLiteralTabs() int {
	literalTab.Lock()
	defer literalTab.Unlock()
	n := literalTab.n
	literalTab.n = 0
	if time.Since(literalTab.at) > literalTabWait {
		return 0
	}
	return n
}
