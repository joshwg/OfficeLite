// On a Mac the system does not put a double-clicked file on the command
// line. It starts the application (or finds it running) and hands it the
// file as a request to open a file: URL, which Gio passes on as an
// app.URLEvent. The same goes for a file dropped on the application's
// icon and for "Open With" in the Finder. The request comes only to an
// application bundle whose Info.plist names the kinds of file it opens:
// officelite.sh --app makes one.

package main

import (
	"sync"
	"time"

	"gioui.org/app"

	"officelite/common/limits"
)

// handed is what is known of files from the system so far.
var handed struct {
	sync.Mutex
	any    bool            // a file has been handed over
	decide func(file bool) // blankUnlessFile's, until it is called
}

// blankUnlessFile calls decide once: with true as soon as the system
// hands over a file, or with false if none has come after a moment. A
// program started for a file gets it just after it starts, and should not
// open an empty workbook beside it; one started by itself opens the empty
// workbook a moment later than it used to.
func blankUnlessFile(decide func(file bool)) {
	handed.Lock()
	handed.decide = decide
	handed.Unlock()
	time.AfterFunc(limits.MacOpenFileWait, func() { decided(false) })
}

// decided calls the waiting decide, if it has not been called.
func decided(file bool) {
	handed.Lock()
	decide := handed.decide
	handed.decide = nil
	handed.Unlock()
	if decide != nil {
		decide(file)
	}
}

// runApp runs the windows until the program exits, opening the files the
// system hands over.
func runApp(openPath func(path string)) {
	for e := range app.Events {
		u, ok := e.(app.URLEvent)
		if !ok || u.URL == nil || u.URL.Scheme != "file" || u.URL.Path == "" {
			continue
		}
		openPath(u.URL.Path)
		decided(true)
	}
}
