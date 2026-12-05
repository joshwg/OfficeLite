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

	// On a correct word there is no menu.
	rightClick(4, 9)
	if sp.menu.IsOpen() {
		t.Fatal("a menu on a correct word")
	}
	rightClick(0, 3)
	if !sp.menu.IsOpen() || sp.menu.items[0].Label != "The" {
		t.Fatalf("menu on Teh: open %v, items %v", sp.menu.IsOpen(), sp.menu.items)
	}
	sp.acts[0]()
	frame()
	if got := ed.Text(); got != "The quick brwon fox zorblax" {
		t.Errorf("after the suggestion: %q", got)
	}
	if got := words(); len(got) != 2 {
		t.Errorf("marked after the suggestion: %v", got)
	}

	// A suggestion chosen after the text changed does nothing.
	rightClick(10, 15)
	stale := sp.acts[0]
	ed.SetText("Hello brwon")
	stale()
	if got := ed.Text(); got != "Hello brwon" {
		t.Errorf("a stale suggestion changed the text: %q", got)
	}
	ed.SetText("The quick brwon fox zorblax")
	frame()

	// Ignore All, by its place after the suggestions and a separator.
	rightClick(20, 27)
	for i, it := range sp.menu.items {
		if it.Label == "Ignore All" {
			sp.acts[i]()
		}
	}
	frame()
	if got := words(); len(got) != 1 || got[0] != "brwon" {
		t.Errorf("after Ignore All: %v", got)
	}

	// Not checked (a formula, spelling off): nothing, and no menu.
	on = false
	frame()
	if got := words(); got != nil || sp.menu.IsOpen() {
		t.Errorf("an unchecked box has %v", got)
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
