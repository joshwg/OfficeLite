// crash_test.go tests what a workbook window leaves behind when it
// crashes: its AutoRecover copy and a crash report.

package ui

import (
	"testing"

	"gioui.org/io/key"

	"officelite/common/crashlog"
	"officelite/excel/fileio"
)

// TestCrashKeepsRecoveryCopy: a workbook window that panics keeps its
// recovery copy, with the latest edits, and leaves a crash report; a
// normal close still deletes the copy.
func TestCrashKeepsRecoveryCopy(t *testing.T) {
	rdir := t.TempDir()
	old := crashlog.Dir
	crashlog.Dir = func() string { return rdir }
	t.Cleanup(func() { crashlog.Dir = old })
	run := func(a *App, closed bool, body func()) (r any) {
		defer func() { r = recover() }()
		defer a.endRun(&closed)
		body()
		return nil
	}

	h := newHarness(t)
	dir := t.TempDir()
	h.startRecover(dir)
	h.typeText("42")
	h.press(key.NameReturn, 0)
	h.waitRecover(dir, 2)
	r := run(h.a, false, func() {
		h.typeText("43")
		h.press(key.NameReturn, 0)
		panic("nil map in recalc")
	})
	if r != "nil map in recalc" {
		t.Fatalf("the panic didn't go on: %v", r)
	}
	h.a.ar.saver.Wait()
	var copyPath string
	for _, n := range recoverFiles(dir) {
		if len(n) > 5 && n[len(n)-5:] == ".xlsx" {
			copyPath = dir + "/" + n
		}
	}
	wb, err := fileio.Open(copyPath)
	if err != nil || wb.Sheets[0].Get(0, 0).Num != 42 || wb.Sheets[0].Get(1, 0).Num != 43 {
		t.Fatalf("copy after the crash (%v): want 42 and the later 43", err)
	}
	if rs := recoverFiles(rdir); len(rs) != 1 {
		t.Errorf("crash reports %v", rs)
	}

	h2 := newHarness(t)
	dir2 := t.TempDir()
	h2.startRecover(dir2)
	h2.typeText("1")
	h2.press(key.NameReturn, 0)
	h2.waitRecover(dir2, 2)
	if r := run(h2.a, true, func() {}); r != nil {
		t.Fatal(r)
	}
	h2.a.ar.saver.Wait()
	if f := recoverFiles(dir2); len(f) != 0 {
		t.Errorf("recovery files after a normal close: %v", f)
	}
}
