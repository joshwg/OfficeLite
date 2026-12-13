package gui

import (
	"image"
	"path/filepath"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"officelite/common/autorecover"
	"officelite/common/colors"
	"officelite/common/proof"
)

// TestSpellField checks a text box's spelling: the misspelled words are
// found, a right-click on one opens its menu and a suggestion replaces
// it, Ignore All unmarks it, and a box that is not to be checked has
// nothing.
func TestSpellField(t *testing.T) {
	settings := filepath.Join(t.TempDir(), "settings.json")
	old := autorecover.SettingsPath
	autorecover.SettingsPath = func() string { return settings }
	proof.Reload()
	t.Cleanup(func() { proof.Wait(); autorecover.SettingsPath = old; proof.Reload() })

	th := NewTheme(NewFontLibrary(DefaultFontDirs()...), colors.RGB(0x2B579A), colors.RGB(0x1E3F6F))
	var (
		ed  widget.Editor
		sp  SpellField
		r   input.Router
		ops op.Ops
		on  = true
	)
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(500, 200)), Source: r.Source()}
		if on {
			SpellTextField(gtx, th, &ed, &sp, 400, 3, "")
		} else {
			ed.Layout(gtx, th.Shaper, UIFont, 13, op.CallOp{}, op.CallOp{})
			sp.Layout(gtx, th, &ed, gtx.Constraints.Max, false)
		}
		th.Spell.Layout(gtx, th) // as a window does, last
		r.Frame(gtx.Ops)
	}
	words := func() []string {
		var out []string
		for _, is := range sp.Issues() {
			out = append(out, is.Word)
		}
		return out
	}
	// rightClick presses the right button in the middle of characters
	// [a, b) of the box (whose text starts 6, 4 inside its border).
	rightClick := func(a, b int) {
		regs := ed.Regions(a, b, nil)
		if len(regs) == 0 {
			t.Fatalf("no region for [%d,%d)", a, b)
		}
		c := regs[0].Bounds.Min.Add(regs[0].Bounds.Max).Div(2).Add(image.Pt(6, 4))
		r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary,
			Position: f32.Pt(float32(c.X), float32(c.Y))})
		frame()
	}

	ed.SetText("Teh quick brwon fox zorblax")
	frame()
	frame()
	if got := words(); len(got) != 3 || got[0] != "Teh" || got[1] != "brwon" {
		t.Fatalf("marked %v", got)
	}

	if sp.Marked() != 3 {
		t.Errorf("%d words underlined, want 3", sp.Marked())
	}
	menu := &th.Spell
	// choose clicks item i of the open menu, as the pointer would.
	choose := func(i int) {
		menu.menu.btns[i].Click()
		frame()
		frame()
	}

	// On a correct word there is no menu.
	rightClick(4, 9)
	if sp.MenuOpen() {
		t.Fatal("a menu on a correct word")
	}
	rightClick(0, 3)
	if !sp.MenuOpen() || menu.menu.items[0].Label != "The" {
		t.Fatalf("menu on Teh: open %v, items %v", sp.MenuOpen(), menu.menu.items)
	}
	// It opens where the pointer was pressed, in the window's space.
	if at := menu.menu.pos; at.X < 6 || at.X > 60 || at.Y < 4 || at.Y > 40 {
		t.Errorf("menu opened at %v", at)
	}
	// A right-click on another misspelled word moves the menu to it.
	rightClick(10, 15)
	if !sp.MenuOpen() || menu.menu.items[0].Label != "brown" {
		t.Fatalf("second right-click: open %v, items %v", sp.MenuOpen(), menu.menu.items)
	}
	// Esc, as the window passes it on, closes the menu and no more.
	if !menu.Close() || menu.Close() || sp.MenuOpen() {
		t.Error("Close did not close the menu once")
	}
	rightClick(0, 3)
	choose(0)
	if sp.MenuOpen() {
		t.Error("the menu stayed open after a choice")
	}
	if got := ed.Text(); got != "The quick brwon fox zorblax" {
		t.Errorf("after the suggestion: %q", got)
	}
	if got := words(); len(got) != 2 {
		t.Errorf("marked after the suggestion: %v", got)
	}

	// A suggestion chosen after the text changed does nothing.
	rightClick(10, 15)
	stale := menu.acts[0]
	ed.SetText("Hello brwon")
	stale()
	if got := ed.Text(); got != "Hello brwon" {
		t.Errorf("a stale suggestion changed the text: %q", got)
	}
	menu.Close()

	// Characters, not bytes: accents before the word.
	ed.SetText("café naïve teh end")
	frame()
	rightClick(11, 14)
	choose(0)
	if got := ed.Text(); got != "café naïve the end" {
		t.Errorf("after accents: %q", got)
	}

	// The word the caret is at the end of is not underlined while the
	// box has the keyboard; the Caret hook says so for a mirror.
	ed.SetText("The quick brwon")
	sp.Caret = func() (int, bool) { return 15, true }
	frame()
	if len(sp.Issues()) != 1 || sp.Marked() != 0 {
		t.Errorf("word at the caret: %d found, %d underlined", len(sp.Issues()), sp.Marked())
	}
	sp.Caret = func() (int, bool) { return 3, true }
	frame()
	if sp.Marked() != 1 {
		t.Errorf("caret elsewhere: %d underlined", sp.Marked())
	}
	sp.Caret = nil
	ed.SetText("The quick brwon fox zorblax")
	frame()

	// Ignore All, by its place after the suggestions and a separator.
	rightClick(20, 27)
	for i, it := range menu.menu.items {
		if it.Label == "Ignore All" {
			choose(i)
			break
		}
	}
	if got := words(); len(got) != 1 || got[0] != "brwon" {
		t.Errorf("after Ignore All: %v", got)
	}

	// A grammar mistake: its menu has the rule's title, the correction
	// and the rule's switch; the correction replaces the range.
	ed.SetText("I ate a apple.")
	frame()
	if got := sp.Issues(); len(got) != 1 || got[0].Kind != proof.Grammar || got[0].Rule != "a-an" {
		t.Fatalf("grammar in a box: %+v", got)
	}
	rightClick(6, 7)
	if items := menu.menu.items; !sp.MenuOpen() || items[0].Label != "A or an" || !items[0].Disabled || items[1].Label != "an" ||
		items[len(items)-1].Label != "Don't Check This Rule" {
		t.Fatalf("grammar menu: %+v", menu.menu.items)
	}
	choose(1)
	if got := ed.Text(); got != "I ate an apple." {
		t.Errorf("after the correction: %q", got)
	}
	ed.SetText("I ate a apple.")
	frame()
	rightClick(6, 7)
	choose(len(menu.menu.items) - 1)
	proof.Wait()
	frame()
	if got := sp.Issues(); len(got) != 0 || !proof.RuleOff("a-an") {
		t.Errorf("after Don't Check This Rule: %+v", got)
	}
	ed.SetText("The quick brwon fox zorblax")
	frame()

	// A grammar mistake just before the word being typed is not
	// underlined yet: "an ho", on the way to "an hour".
	proof.SetRuleOff("a-an", false)
	ed.SetText("It took an ho")
	sp.Caret = func() (int, bool) { return 13, true }
	frame()
	if len(sp.Issues()) != 1 || sp.Marked() != 0 {
		t.Errorf("an ho, caret after it: %d found, %d underlined", len(sp.Issues()), sp.Marked())
	}
	sp.Caret = func() (int, bool) { return 2, true }
	frame()
	if sp.Marked() != 1 {
		t.Errorf("an ho, caret elsewhere: %d underlined", sp.Marked())
	}
	sp.Caret = nil
	proof.SetRuleOff("a-an", true)
	ed.SetText("The quick brwon fox zorblax")
	frame()

	// A box that is no longer laid out loses its menu.
	rightClick(10, 15)
	if !sp.MenuOpen() {
		t.Fatal("no menu on brwon")
	}
	ops.Reset()
	gone := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(500, 200)), Source: r.Source()}
	th.Spell.Layout(gone, th)
	r.Frame(gone.Ops)
	if th.Spell.IsOpen() {
		t.Error("the menu outlived its box")
	}

	// Not checked (a formula, spelling off): nothing, and no menu.
	frame()
	rightClick(10, 15)
	on = false
	frame()
	if got := words(); got != nil || sp.MenuOpen() || th.Spell.IsOpen() {
		t.Errorf("an unchecked box has %v, menu open %v", got, th.Spell.IsOpen())
	}
	on = true
	s := proof.CurrentSettings()
	s.Spelling = false
	proof.ApplySettings(s)
	frame()
	if got := words(); got != nil {
		t.Errorf("with spelling off: %v", got)
	}
}
