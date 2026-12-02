// Tests for the Layout tab: switching ribbons, the Margins gallery's
// presets and the Custom Margins dialog.

package ui

import (
	"math"
	"testing"

	"gioui.org/io/key"

	"officelite/common/gui"
	"officelite/word/model"
)

// TestLayoutTabMargins switches to the Layout ribbon, applies the Narrow
// preset undoably, and sets custom margins from the dialog, which rejects
// a non-length and margins wider than the page.
func TestLayoutTabMargins(t *testing.T) {
	h := newHarness(t)
	d := h.d
	h.typeText("Body")
	d.menuChosen(gui.MenuEvent{Menu: menuLayout, Item: gui.MenuTab})
	h.frame()
	if ms := d.menus(); d.tab != tabLayout || !ms[menuLayout].Selected || ms[menuHome].Selected {
		t.Fatalf("tab %d after clicking Layout", d.tab)
	}

	narrow := model.MarginPresets[1]
	d.menuChosen(gui.MenuEvent{Menu: menuLayout, Item: 1})
	h.frame()
	if got := d.doc.Page.Margins(); got != narrow.Margins {
		t.Fatalf("after Narrow: %+v", got)
	}
	if got := d.ed.UndoLabels(); len(got) == 0 || got[0] != "Margins" {
		t.Errorf("undo labels %q", got)
	}
	d.ed.Undo()
	d.edited()
	h.frame()
	if got := d.doc.Page.Margins(); got != model.LetterPage().Margins() {
		t.Fatalf("after undo: %+v", got)
	}

	d.menuChosen(gui.MenuEvent{Menu: menuLayout, Item: marginCustom})
	m := &d.margins
	if !m.open || m.top.Text() != `1"` || m.left.Text() != `1"` || m.to.multi {
		t.Fatalf("dialog: open %v top %q left %q multi %v", m.open, m.top.Text(), m.left.Text(), m.to.multi)
	}
	h.frame()
	m.left.SetText("wide")
	if d.applyMarginsDialog() || m.err == "" {
		t.Fatal("a non-length was taken")
	}
	m.left.SetText("5")
	m.right.SetText("4") // 9" of an 8.5" page
	if d.applyMarginsDialog() || m.err == "" {
		t.Fatal("margins wider than the page were taken")
	}
	m.left.SetText("2.54 cm")
	m.right.SetText("1.5")
	if !d.applyMarginsDialog() {
		t.Fatalf("apply: %s", m.err)
	}
	if pg := d.doc.Page; pg.MarginLeft < 71.99 || pg.MarginLeft > 72.01 || pg.MarginRight != 108 {
		t.Errorf("custom margins: left %v right %v", pg.MarginLeft, pg.MarginRight)
	}
	if got := d.ed.UndoLabels(); len(got) == 0 || got[0] != "Custom Margins" {
		t.Errorf("undo labels %q", got)
	}

	d.menuChosen(gui.MenuEvent{Menu: menuHome, Item: gui.MenuTab})
	h.frame()
	if d.tab != tabHome {
		t.Error("Home didn't switch back")
	}
}

// TestEscapeClosesMargins closes the Custom Margins dialog with Esc,
// changing nothing.
func TestEscapeClosesMargins(t *testing.T) {
	h := newHarness(t)
	d := h.d
	d.openMargins()
	h.frame()
	d.margins.top.SetText("3")
	h.press(key.NameEscape, 0)
	if d.margins.open {
		t.Fatal("Esc left the dialog open")
	}
	if d.doc.Page.MarginTop != 72 {
		t.Errorf("top margin %v after Esc", d.doc.Page.MarginTop)
	}
}

// layoutItem returns the index of the Layout menu item labeled label.
func layoutItem(t *testing.T, d *window, label string) int {
	t.Helper()
	for i, it := range d.layoutMenu().Items {
		if it.Label == label {
			return i
		}
	}
	t.Fatalf("no Layout item %q", label)
	return -1
}

// TestLayoutTabPageSetup turns the page to landscape, changes its size,
// splits the text into columns (a preset, then More Columns), inserts a
// column break and a section break, each one undo step, and checks that
// the dialogs refuse what doesn't fit.
func TestLayoutTabPageSetup(t *testing.T) {
	h := newHarness(t)
	d := h.d
	h.typeText("Body")
	choose := func(label string) {
		d.menuChosen(gui.MenuEvent{Menu: menuLayout, Item: layoutItem(t, d, label)})
		h.frame()
	}

	choose("Landscape")
	if pg := d.doc.Page; !pg.Landscape || pg.Width != 792 || pg.Height != 612 {
		t.Fatalf("landscape: %+v", pg)
	}
	if items := d.layoutMenu().Items; !items[layoutItem(t, d, "Landscape")].Checked {
		t.Error("Landscape isn't checked")
	}
	if got := d.ed.UndoLabels(); len(got) == 0 || got[0] != "Orientation" {
		t.Errorf("undo labels %q", got)
	}
	choose("A4 (8.27\" × 11.69\")")
	if pg := d.doc.Page; !pg.SameSize(595.3, 841.9) || pg.Width < pg.Height {
		t.Errorf("A4 landscape: %v × %v", pg.Width, pg.Height)
	}
	d.ed.Undo()
	d.ed.Undo()
	d.edited()
	h.frame()
	if pg := d.doc.Page; pg.Landscape || pg.Width != 612 {
		t.Fatalf("after undo: %+v", pg)
	}

	choose("Two Columns")
	if c := d.doc.Columns; c.N() != 2 || len(c.Widths) != 0 {
		t.Errorf("two columns: %+v", c)
	}
	choose("More Columns…")
	c := &d.cols
	if !c.open || c.count.Text() != "2" {
		t.Fatalf("More Columns: open %v count %q", c.open, c.count.Text())
	}
	c.count.SetText("20") // 20 columns of 6.5" can't each be 0.5"
	if d.applyColumnsDialog() || c.err == "" {
		t.Fatal("columns narrower than 0.5\" were taken")
	}
	c.count.SetText("3")
	c.space.SetText("0.25")
	c.line = true
	if !d.applyColumnsDialog() {
		t.Fatalf("More Columns: %s", c.err)
	}
	if got := d.doc.Columns; got.N() != 3 || got.Space != 18 || !got.Separator {
		t.Errorf("More Columns: %+v", got)
	}

	choose("More Paper Sizes…")
	p := &d.paper
	if !p.open || p.width.Text() != `8.5"` {
		t.Fatalf("Paper Size: open %v width %q", p.open, p.width.Text())
	}
	p.width.SetText("2") // 2" less 2" of margins leaves no text
	if d.applyPaperDialog() || p.err == "" {
		t.Fatal("a page narrower than its margins was taken")
	}
	p.width.SetText("11")
	p.height.SetText("8.5")
	if !d.applyPaperDialog() {
		t.Fatalf("Paper Size: %s", p.err)
	}
	if pg := d.doc.Page; pg.Width != 792 || pg.Height != 612 || !pg.Landscape {
		t.Errorf("11 × 8.5 is landscape Letter: %+v", pg)
	}

	d.ed.SetCaret(model.Pos{Para: 0, Off: 2}, false)
	choose("Column Break")
	if r := d.doc.Body[0].(*model.Paragraph).Runs; len(r) < 2 || r[1].Kind != model.RunColumnBreak {
		t.Errorf("column break: %+v", r)
	}
	choose("Section Break (Next Page)")
	if secs := d.doc.Sections(); len(secs) != 2 || secs[1].Break != model.BreakNextPage || secs[0].Columns.N() != 3 {
		t.Errorf("section break: %d sections", len(secs))
	}
	// Columns now change the caret's (second) section only.
	choose("One Column")
	if secs := d.doc.Sections(); secs[0].Columns.N() != 3 || secs[1].Columns.N() != 1 {
		t.Errorf("one column in the second section: %d, %d", secs[0].Columns.N(), secs[1].Columns.N())
	}
}

// TestPageSetupDialog checks that Page Setup shows the section's setup,
// turns the page with its margins, refuses a header distance past half
// the page and sets everything as one undo step.
func TestPageSetupDialog(t *testing.T) {
	h := newHarness(t)
	d := h.d
	h.typeText("Body")
	d.menuChosen(gui.MenuEvent{Menu: menuLayout, Item: layoutItem(t, d, "Page Setup…")})
	h.frame()
	p := &d.psetup
	if !p.open || p.width.Text() != `8.5"` || p.header.Text() != `0.5"` || p.landscape {
		t.Fatalf("opened %v with width %q header %q landscape %v", p.open, p.width.Text(), p.header.Text(), p.landscape)
	}
	p.left.SetText("1.5")
	p.turn(true)
	if p.width.Text() != `11"` || p.height.Text() != `8.5"` || p.top.Text() != "1.5" {
		t.Fatalf("turned: %q × %q, top %q", p.width.Text(), p.height.Text(), p.top.Text())
	}
	p.header.SetText("5")
	if d.applyPageSetup() || p.err == "" {
		t.Fatal("a 5\" header distance on an 8.5\" page was taken")
	}
	p.header.SetText("0.75")
	p.footer.SetText("1 cm")
	if !d.applyPageSetup() {
		t.Fatalf("apply: %s", p.err)
	}
	pg := d.doc.Page
	if !pg.Landscape || pg.Width != 792 || pg.MarginTop != 108 || pg.Header != 54 || math.Abs(pg.Footer-28.35) > 0.01 {
		t.Errorf("page %+v", pg)
	}
	if got := d.ed.UndoLabels(); len(got) == 0 || got[0] != "Page Setup" {
		t.Errorf("undo labels %q", got)
	}
}
