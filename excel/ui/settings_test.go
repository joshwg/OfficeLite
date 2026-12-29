// Tests for the settings shortcut.

package ui

import (
	"testing"

	"gioui.org/io/key"

	"officelite/common/gui"
)

// TestSettingsKey checks that the shortcut opens the settings page where
// the system has one, and that Esc leaves it.
func TestSettingsKey(t *testing.T) {
	h := newHarness(t)
	h.press(",", key.ModShortcut)
	if got := h.a.back.Visible && h.a.back.Page == gui.PageSettings; got != gui.SettingsKey() {
		t.Fatalf("settings shown %v, want %v", got, gui.SettingsKey())
	}
	h.frame()
	h.press(key.NameEscape, 0)
	if h.a.back.Visible {
		t.Error("Esc left the settings open")
	}
}
