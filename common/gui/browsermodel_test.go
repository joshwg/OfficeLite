package gui

import (
	"strings"
	"testing"

	"officelite/common/proof"
)

// TestBrowserModelNotes checks what the settings page says before the
// grammar model is turned on in a browser: whether it is supported, and
// the caution about speed.
func TestBrowserModelNotes(t *testing.T) {
	support, caution := BrowserModelNotes(proof.BrowserModelState{Why: "needs a newer browser"})
	if !strings.Contains(support, "not supported in this browser. It needs a newer browser.") || caution != "" {
		t.Errorf("unsupported: %q, %q", support, caution)
	}
	support, caution = BrowserModelNotes(proof.BrowserModelState{Supported: true, Threads: 16, MemoryGB: 8})
	if strings.Contains(support, "not supported") || !strings.Contains(caution, "very slow") || strings.Contains(caution, "reports only") {
		t.Errorf("fast computer: %q, %q", support, caution)
	}
	_, caution = BrowserModelNotes(proof.BrowserModelState{Supported: true, Threads: 4, MemoryGB: 4})
	if !strings.Contains(caution, "only 4 processor threads") || !strings.Contains(caution, "only about 4 GB") {
		t.Errorf("slow computer: %q", caution)
	}
	if _, caution = BrowserModelNotes(proof.BrowserModelState{Supported: true, Threads: 16}); strings.Contains(caution, "GB") {
		t.Errorf("memory not reported: %q", caution)
	}
}
