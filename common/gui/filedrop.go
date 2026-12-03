// FileDrop, which takes files dragged onto a window, and the sorting and
// opening of what was dropped.

package gui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"gioui.org/io/event"

	"officelite/common/doctype"
	"officelite/common/limits"
)

// FileDrop takes files dragged onto a window from Explorer, which Gio
// doesn't pass on: on Windows the window accepts dropped files
// (filedrop_windows.go); in the browser the page hands it the files
// dropped on it, by name and contents (filedrop_js.go); elsewhere nothing
// is ever dropped. Feed it every window event and open what was dropped
// with Take during layout.
type FileDrop struct {
	// Window is the window the files are dropped on: it is woken after a
	// drop, and the drop target is set up on its thread. Nil in tests.
	Window DropWindow

	mu    sync.Mutex
	paths []string
	data  []droppedData // files dropped on a browser page, without paths
	hwnd  uintptr //nolint:unused // read by the Windows implementation and tests
	msg   string  // the last drop's message, waiting for a load to finish
}

// DropWindow is the part of *app.Window FileDrop uses (named so that
// this file builds without Gio's platform code).
type DropWindow interface {
	Invalidate()
	Run(f func())
}

// Event watches for the native window; call it with every window event.
func (f *FileDrop) Event(e event.Event) { f.listen(e) }

// droppedData is a file dropped on a browser page: the browser gives its
// name and contents but no path. Nil data is one it couldn't read (a
// folder).
type droppedData struct {
	name string
	data []byte
}

// Add queues dropped paths and wakes the window.
func (f *FileDrop) Add(paths ...string) {
	if len(paths) == 0 {
		return
	}
	f.mu.Lock()
	f.paths = append(f.paths, paths...)
	f.mu.Unlock()
	f.wake()
}

// addData queues files dropped on a browser page, all of one drop, and
// wakes the window.
func (f *FileDrop) addData(files []droppedData) {
	if len(files) == 0 {
		return
	}
	f.mu.Lock()
	f.data = append(f.data, files...)
	f.mu.Unlock()
	f.wake()
}

// wake has the window lay out again, to take what was dropped.
func (f *FileDrop) wake() {
	if f.Window != nil {
		// Not from the window procedure (or page event) that dropped.
		go f.Window.Invalidate()
	}
}

// Dropped takes the paths dropped since the last call.
func (f *FileDrop) Dropped() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.paths
	f.paths = nil
	return p
}

// takeData takes the files dropped on a browser page since the last call.
func (f *FileDrop) takeData() []droppedData {
	f.mu.Lock()
	defer f.mu.Unlock()
	d := f.data
	f.data = nil
	return d
}

// Take opens the files dropped since the last call when ready says the
// window can take them; while a dialog is open a drop is ignored. Paths
// go to open (see OpenDropped); files dropped on a browser page go to
// read, as the Open dialog's file without a path (see openDroppedData).
// It returns the message about files left out once busy (a file loading
// into the window, which clears the status line) is over, and ""
// otherwise.
func (f *FileDrop) Take(ready func() bool, open func(path string), read func(rc io.ReadCloser), busy func() bool) (errMsg string) {
	paths, data := f.Dropped(), f.takeData()
	if len(paths)+len(data) > 0 && ready() {
		msgs := []string{OpenDropped(paths, open), openDroppedData(data, read)}
		if msg := strings.Join(slices.DeleteFunc(msgs, func(m string) bool { return m == "" }), "; "); msg != "" {
			f.msg = msg
		}
	}
	if f.msg == "" || busy() {
		return ""
	}
	errMsg, f.msg = f.msg, ""
	return errMsg
}

// OpenDropped opens dropped files as File ▸ Open does, calling open (the
// window's openFile, which routes each file to the right app) for each
// document or workbook, the first limits.DropFiles of them. It returns
// the message for the files left out ("" when there are none); it never
// runs anything.
func OpenDropped(paths []string, open func(path string)) (errMsg string) {
	files, bad := sortDrop(paths)
	errMsg = dropMessage(bad, len(files))
	for _, p := range files[:min(len(files), limits.DropFiles)] {
		open(p)
	}
	return errMsg
}

// openDroppedData opens files dropped on a browser page as File ▸ Open
// ▸ Browse does, the first limits.DropFiles documents and workbooks of
// them: the first goes to read (the window's openReader, which loads it
// here while the window is pristine, else opens it in a new tab of the
// right app); the rest each open in a new tab, as the window can hold
// only one. It returns the message for the files left out ("" when
// there are none).
func openDroppedData(files []droppedData, read func(rc io.ReadCloser)) (errMsg string) {
	type kindData struct {
		droppedData
		kind doctype.Kind
	}
	var ok []kindData
	var bad []string
	for _, d := range files {
		kind := doctype.Unknown
		if d.data != nil {
			kind = doctype.Detect(d.name, d.data)
		}
		if kind == doctype.Unknown {
			bad = append(bad, d.name)
			continue
		}
		ok = append(ok, kindData{d, kind})
	}
	errMsg = dropMessage(bad, len(ok))
	for i, d := range ok[:min(len(ok), limits.DropFiles)] {
		if i == 0 {
			read(namedFile{io.NopCloser(bytes.NewReader(d.data)), d.name})
			continue
		}
		OpenDataInTab(d.data, d.kind)
	}
	return errMsg
}

// dropMessage is the message for a drop of n files OfficeLite opens and
// bad, the names of those it can't: "" when every file opens.
func dropMessage(bad []string, n int) string {
	var msgs []string
	if len(bad) > 0 {
		names := bad
		if len(names) > limits.DropBadNamed {
			names = append(names[:limits.DropBadNamed:limits.DropBadNamed], fmt.Sprintf("%d more", len(bad)-limits.DropBadNamed))
		}
		msgs = append(msgs, "OfficeLite can't open "+strings.Join(names, ", "))
	}
	if n > limits.DropFiles {
		msgs = append(msgs, fmt.Sprintf("Opened the first %d of %d files dropped", limits.DropFiles, n))
	}
	return strings.Join(msgs, "; ")
}

// sortDrop splits dropped paths into the files OfficeLite opens, without
// repeats, and the names of the rest: folders, missing files and files
// that are neither a document nor a workbook.
func sortDrop(paths []string) (files, bad []string) {
	seen := map[string]bool{}
	for _, p := range paths {
		p = trimLongPrefix(p)
		k := filepath.Clean(p)
		if runtime.GOOS == "windows" {
			k = strings.ToLower(k)
		}
		if p == "" || seen[k] {
			continue
		}
		seen[k] = true
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			bad = append(bad, dropName(p))
			continue
		}
		if kind, err := doctype.DetectFile(p); err != nil || kind == doctype.Unknown {
			bad = append(bad, dropName(p))
			continue
		}
		files = append(files, p)
	}
	return files, bad
}

// dropName is a dropped path's file name, for messages.
func dropName(p string) string {
	p = strings.TrimRight(p, `\/`)
	if i := strings.LastIndexAny(p, `\/`); i >= 0 {
		p = p[i+1:]
	}
	return p
}

// trimLongPrefix drops the \\?\ of a long Windows path (\\?\UNC\server\x
// becomes \\server\x), so the path matches the one File ▸ Open gives for
// the same file; Go adds the prefix itself where it is needed.
func trimLongPrefix(p string) string {
	switch {
	case strings.HasPrefix(p, `\\?\UNC\`):
		return `\\` + p[len(`\\?\UNC\`):]
	case strings.HasPrefix(p, `\\?\`) && len(p) > 6 && p[5] == ':':
		return p[len(`\\?\`):]
	}
	return p
}
