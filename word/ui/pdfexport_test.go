// Tests for PDF export, and that dark mode leaves it alone.

package ui

import (
	"bytes"
	"regexp"
	"testing"

	"officelite/common/colors"
	"officelite/common/gui"
)

// TestPDFExportBuild checks that buildPDF makes a one-page PDF 1.7 naming
// its producer, and that the Export and Print pages lay out.
func TestPDFExportBuild(t *testing.T) {
	h := newHarness(t)
	h.typeText("Hello PDF")
	b, pages, err := h.d.buildPDF()
	if err != nil {
		t.Fatal(err)
	}
	if pages != 1 || !bytes.HasPrefix(b, []byte("%PDF-1.7")) || !bytes.Contains(b, []byte("/Producer (OfficeLite ")) {
		t.Fatalf("%d pages, starts %q", pages, b[:min(len(b), 8)])
	}
	for _, p := range []gui.Page{gui.PageExport, gui.PagePrint} {
		h.d.back.Show(p)
		h.frame()
		h.frame()
	}
}

// TestDarkModeScreenOnly checks that dark mode only changes the screen:
// the document drawn dark exports the same PDF as when drawn light, and
// its text keeps its colors.
func TestDarkModeScreenOnly(t *testing.T) {
	h := newHarness(t)
	h.typeText("Dark page, the same file")
	stamp := regexp.MustCompile(`/CreationDate \([^)]*\)`)
	export := func() []byte {
		b, _, err := h.d.buildPDF()
		if err != nil {
			t.Fatal(err)
		}
		return stamp.ReplaceAll(b, nil)
	}
	light := export()
	gui.UsePalette(true)
	t.Cleanup(func() { gui.UsePalette(false) })
	h.frame() // drawn dark
	if gui.DocColor(colors.Black) == colors.Black {
		t.Fatal("dark mode didn't turn the text color")
	}
	if dark := export(); !bytes.Equal(light, dark) {
		t.Error("the PDF exported in dark mode differs from the light one")
	}
	for _, r := range h.para(0).Runs {
		if r.Props.Color != "" {
			t.Errorf("run %q has color %q after drawing dark", r.Text, r.Props.Color)
		}
	}
}
