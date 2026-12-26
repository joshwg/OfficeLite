//go:build linux

package engine

import (
	"os"
	"strings"
	"testing"

	"github.com/jupiterrider/ffi"
)

// libffiAtStart is whether libffi was in the process before any test
// ran (a repeated run, -count 2, finds it loaded by the first).
var libffiAtStart = libffiLoaded()

func libffiLoaded() bool {
	b, err := os.ReadFile("/proc/self/maps")
	return err == nil && strings.Contains(string(b), "libffi")
}

// TestLibffiLazy: importing the engine does not load libffi (a system
// without it must start as before); ffi.Ready does.
func TestLibffiLazy(t *testing.T) {
	if _, err := os.Stat("/proc/self/maps"); err != nil {
		t.Skip(err)
	}
	loaded := libffiLoaded
	if libffiAtStart {
		t.Fatal("libffi is loaded before anything asked for it")
	}
	if err := ffi.Ready(); err != nil {
		t.Skipf("no libffi on this system: %v", err)
	}
	if !loaded() {
		t.Error("ffi.Ready did not load libffi")
	}
}
