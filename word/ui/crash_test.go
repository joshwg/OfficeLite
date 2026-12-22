// crash_test.go tests what a window leaves behind when it crashes: its
// AutoRecover copy, kept for Document Recovery, and a crash report.

package ui

import (
	"os"
	"strings"
	"testing"

	"officelite/common/crashlog"
	"officelite/word/fileio"
	"officelite/word/model"
)

// crashReports points crash reports at a test directory and lists them.
func crashReports(t *testing.T) func() []string {
	dir := t.TempDir()
	old := crashlog.Dir
	crashlog.Dir = func() string { return dir }
	t.Cleanup(func() { crashlog.Dir = old })
	return func() []string { return recoverFiles(dir) }
}

// crashRun runs body as Run's event loop does, with Run's deferred endRun,
// and returns what it panicked with.
func crashRun(d *window, closed bool, body func()) (r any) {
	defer func() { r = recover() }()
	defer d.endRun(&closed)
	body()
	return nil
}

// TestCrashKeepsRecoveryCopy: a document window that panics keeps its
// recovery copy (it used to delete it, as on a normal close), with the
// latest text, and leaves a crash report with the panic's stack; the panic
// goes on.
func TestCrashKeepsRecoveryCopy(t *testing.T) {
	reports := crashReports(t)
	h := newHarness(t)
	dir := t.TempDir()
	h.startRecover(dir)
	h.typeText("Hours of unsaved work")
	h.waitRecover(dir, 2)
	r := crashRun(h.d, false, func() {
		h.typeText(", and then some")
		panic("index out of range in layout")
	})
	if r != "index out of range in layout" {
		t.Fatalf("the panic didn't go on: %v", r)
	}
	h.d.ar.saver.Wait()
	if f := recoverFiles(dir); len(f) != 2 {
		t.Fatalf("recovery files after the crash: %v, want the copy and its sidecar", f)
	}
	doc, err := fileio.Open(h.sidecar(dir).Copy)
	if err != nil || len(doc.Body) == 0 {
		t.Fatalf("copy: %v", err)
	}
	if p, ok := doc.Body[0].(*model.Paragraph); !ok || p.Text() != "Hours of unsaved work, and then some" {
		t.Errorf("copy's text %v, want the latest edits", doc.Body[0])
	}
	rs := reports()
	if len(rs) != 1 || !strings.HasPrefix(rs[0], "WordLite-") {
		t.Fatalf("crash reports %v", rs)
	}
	b, _ := os.ReadFile(crashlog.Dir() + "/" + rs[0])
	if !strings.Contains(string(b), "index out of range in layout") || !strings.Contains(string(b), "TestCrashKeepsRecoveryCopy") {
		t.Errorf("report lacks the panic or its stack:\n%s", b)
	}
}

// TestNormalCloseDeletesRecoveryCopy: closing (after Don't Save) still
// deletes the copy, and writes no crash report.
func TestNormalCloseDeletesRecoveryCopy(t *testing.T) {
	reports := crashReports(t)
	h := newHarness(t)
	dir := t.TempDir()
	h.startRecover(dir)
	h.typeText("Thrown away")
	h.waitRecover(dir, 2)
	if r := crashRun(h.d, true, func() {}); r != nil {
		t.Fatal(r)
	}
	h.d.ar.saver.Wait()
	if f := recoverFiles(dir); len(f) != 0 {
		t.Errorf("recovery files after a normal close: %v", f)
	}
	if rs := reports(); len(rs) != 0 {
		t.Errorf("crash reports after a normal close: %v", rs)
	}
}
