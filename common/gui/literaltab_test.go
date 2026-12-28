package gui

import (
	"testing"
	"time"
)

// TestLiteralTabExpires: requests add up, are taken once, and a request
// no window took in time is dropped.
func TestLiteralTabExpires(t *testing.T) {
	RequestLiteralTab()
	RequestLiteralTab()
	if n := TakeLiteralTabs(); n != 2 {
		t.Errorf("took %d, want 2", n)
	}
	if n := TakeLiteralTabs(); n != 0 {
		t.Errorf("taken twice: %d", n)
	}
	RequestLiteralTab()
	literalTab.at = time.Now().Add(-2 * literalTabWait)
	if n := TakeLiteralTabs(); n != 0 {
		t.Errorf("a stale request was taken: %d", n)
	}
}
