//go:build !js

package engine

import "testing"

func TestRuntimeTooOld(t *testing.T) {
	for _, c := range []struct {
		major, minor uint16
		old          bool
	}{
		{14, 30, true}, {14, 39, true}, {14, 40, false}, {14, 44, false}, {15, 0, false}, {13, 99, true},
	} {
		if got := runtimeTooOld(c.major, c.minor, 1, 0) != ""; got != c.old {
			t.Errorf("%d.%d: too old = %v, want %v", c.major, c.minor, got, c.old)
		}
	}
}
