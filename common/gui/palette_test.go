// Tests of the light and dark palettes: the switch at the start of a
// frame, the theme's derived colors, and waking the windows on a change.

package gui

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"officelite/common/appearance"
	"officelite/common/autorecover"
	"officelite/common/colors"
)

// useSettings points the settings file at a new temporary one for the
// test, and the appearance setting back at the real one afterward.
func useSettings(t *testing.T) {
	t.Helper()
	old := autorecover.SettingsPath
	path := filepath.Join(t.TempDir(), "settings.json")
	autorecover.SettingsPath = func() string { return path }
	appearance.Reload()
	t.Cleanup(func() {
		autorecover.SettingsPath = old
		appearance.Reload()
		UsePalette(false)
	})
}

// TestFrameSwitchesPalette checks that a frame switches the palette to
// the mode set, and that a theme's colors follow it.
func TestFrameSwitchesPalette(t *testing.T) {
	useSettings(t)
	UsePalette(false)
	th := NewTheme(NewFontLibrary(), WordAccent, WordAccent)
	if th.AccentText != WordAccent || th.Theme.Fg != LightPalette.ChromeText {
		t.Fatalf("light theme: AccentText %v, Fg %v", th.AccentText, th.Theme.Fg)
	}
	if err := appearance.Set(appearance.Dark); err != nil {
		t.Fatal(err)
	}
	release := th.Frame()
	dark, bg, surface := IsDark(), ChromeBG, Surface
	fg, accentText := th.Theme.Fg, th.AccentText
	release()
	if !dark || bg != DarkPalette.ChromeBG || surface != DarkPalette.Surface {
		t.Errorf("dark frame: IsDark %v, ChromeBG %v, Surface %v", dark, bg, surface)
	}
	if fg != DarkPalette.ChromeText {
		t.Errorf("dark frame: Fg %v, want %v", fg, DarkPalette.ChromeText)
	}
	// The accent as text is lighter on the dark surface.
	if _, _, l := colors.ToHSL(accentText); l < 0.6 {
		t.Errorf("dark AccentText %v has lightness %.2f", accentText, l)
	}
	if err := appearance.Set(appearance.Light); err != nil {
		t.Fatal(err)
	}
	release = th.Frame()
	dark, bg = IsDark(), ChromeBG
	release()
	if dark || bg != LightPalette.ChromeBG {
		t.Errorf("light frame: IsDark %v, ChromeBG %v", dark, bg)
	}
}

// TestSetAppearanceWakes checks that SetAppearance wakes the watching
// windows, and that a window that stopped watching isn't woken.
func TestSetAppearanceWakes(t *testing.T) {
	useSettings(t)
	woke := make(chan int, 4)
	stop1 := WatchAppearance(func() { woke <- 1 })
	stop2 := WatchAppearance(func() { woke <- 2 })
	stop2()
	defer stop1()
	SetAppearance(appearance.Dark)
	select {
	case w := <-woke:
		if w != 1 {
			t.Errorf("woke window %d, which stopped watching", w)
		}
	case <-time.After(time.Second):
		t.Fatal("SetAppearance didn't wake the window")
	}
	select {
	case w := <-woke:
		t.Errorf("woke window %d again", w)
	default:
	}
}

// TestAppearancePromptOnce checks that only one window asks, only when
// the process offers it, and only before the user has chosen.
func TestAppearancePromptOnce(t *testing.T) {
	useSettings(t)
	t.Cleanup(func() { askAppearance.Store(false); asked.Store(false) })
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(800, 600)}}
	th := NewTheme(NewFontLibrary(), WordAccent, WordAccent)
	var quiet AppearancePrompt
	quiet.Layout(gtx, th)
	if quiet.dlg.Visible {
		t.Fatal("asked without OfferAppearance")
	}
	OfferAppearance()
	var first, second AppearancePrompt
	first.Layout(gtx, th)
	second.Layout(gtx, th)
	if !first.dlg.Visible || second.dlg.Visible {
		t.Errorf("first window asks %v, second %v; want only the first", first.dlg.Visible, second.dlg.Visible)
	}
	asked.Store(false)
	if err := appearance.Set(appearance.Light); err != nil {
		t.Fatal(err)
	}
	var later AppearancePrompt
	later.Layout(gtx, th)
	if later.dlg.Visible {
		t.Error("asked after the user chose")
	}
}

// TestDocColor checks documents' colors on screen: unchanged in light
// mode; in dark mode white is the page and black the text, with the
// defaults and then with colors the user picked, which the next frame
// takes up.
func TestDocColor(t *testing.T) {
	useSettings(t)
	UsePalette(false)
	if c := colors.RGB(0x1F3864); DocColor(c) != c || DocPage != colors.White {
		t.Fatalf("light: DocColor %v, DocPage %v", DocColor(c), DocPage)
	}
	th := NewTheme(NewFontLibrary(), WordAccent, WordAccent)
	if err := appearance.Set(appearance.Dark); err != nil {
		t.Fatal(err)
	}
	release := th.Frame()
	page, ink := DocColor(colors.White), DocColor(colors.Black)
	release()
	if page != DarkPalette.DocPage || ink != DarkPalette.DocInk {
		t.Errorf("dark defaults: white → %v, black → %v", page, ink)
	}
	if err := appearance.SetDarkColors("#000000", "#FFFF00"); err != nil {
		t.Fatal(err)
	}
	release = th.Frame()
	page, ink, dp := DocColor(colors.White), DocColor(colors.Black), DocPage
	release()
	if page != colors.Black || ink != colors.RGB(0xFFFF00) || dp != colors.Black {
		t.Errorf("picked colors: white → %v, black → %v, DocPage %v", page, ink, dp)
	}
}
