// crashlog_test.go tests crash reports: their contents and pruning.

package crashlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"officelite/common/limits"
)

// TestWrite: a report names the app, the version and the panic and holds
// the stack; only the newest limits.CrashLogKeep are kept, across apps.
func TestWrite(t *testing.T) {
	dir := t.TempDir()
	old := Dir
	Dir = func() string { return dir }
	t.Cleanup(func() { Dir = old })

	path, err := Write("WordLite", "index out of range", []byte("goroutine 1 [running]:\nmain.typeText()"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	for _, want := range []string{"WordLite crashed", "OfficeLite", "panic: index out of range", "main.typeText()"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("report lacks %q:\n%s", want, b)
		}
	}
	if !strings.HasPrefix(filepath.Base(path), "WordLite-") {
		t.Errorf("report name %s", path)
	}
	for i := 0; i < limits.CrashLogKeep+5; i++ {
		app := "ExcelLite"
		if i%2 == 0 {
			app = "WordLite"
		}
		if _, err := Write(app, i, nil); err != nil {
			t.Fatal(err)
		}
	}
	des, _ := os.ReadDir(dir)
	if len(des) != limits.CrashLogKeep {
		t.Errorf("%d reports kept, want %d", len(des), limits.CrashLogKeep)
	}
	for _, de := range des {
		if de.Name() == filepath.Base(path) {
			t.Error("the oldest report was kept")
		}
	}
}
