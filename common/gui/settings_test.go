// Tests for where the settings are opened from.

package gui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// useSettingsHome puts the settings at h for one test.
func useSettingsHome(t *testing.T, h settingsHome) {
	old := settingsAt
	settingsAt = h
	t.Cleanup(func() { settingsAt = old })
}

// clicker lays w out in an 800 by 700 window and clicks in it.
type clicker struct {
	r   input.Router
	ops op.Ops
	w   layout.Widget
}

// frame lays out one frame.
func (c *clicker) frame() {
	c.ops.Reset()
	c.w(layout.Context{Ops: &c.ops, Source: c.r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(800, 700))})
	c.r.Frame(&c.ops)
}

// click presses and releases the mouse at p.
func (c *clicker) click(p image.Point) {
	pos := f32.Pt(float32(p.X), float32(p.Y))
	c.frame()
	c.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos})
	c.frame()
	c.frame()
}

// TestAppMenu checks that on Linux the menu bar starts with the
// application menu, that its Settings item is reported as MenuApp, and
// that the app's own menus keep their indexes with and without it.
func TestAppMenu(t *testing.T) {
	th := NewTheme(NewFontLibrary(), ChromeText, ChromeText)
	menus := []Menu{{Label: "File", Primary: true}, {Label: "View", Items: []MenuItem{{Label: "Zoom"}}}}
	for _, home := range []settingsHome{settingsInFile, settingsInWindowMenu, settingsInSystemMenu} {
		useSettingsHome(t, home)
		var m MenuBar
		var got []MenuEvent
		c := &clicker{w: func(gtx layout.Context) layout.Dimensions {
			return m.Layout(gtx, th, menus, func(ev MenuEvent) { got = append(got, ev) })
		}}
		c.frame()
		mid := func(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }
		app := m.HeaderRect(len(menus))
		if has := !app.Empty(); has != (home == settingsInWindowMenu) {
			t.Errorf("home %d: application menu %v", home, app)
		}
		if home == settingsInWindowMenu {
			if app.Max.X > m.HeaderRect(0).Min.X {
				t.Errorf("application menu %v is not left of File %v", app, m.HeaderRect(0))
			}
			c.click(mid(app))
			c.click(image.Pt(app.Min.X+40, app.Max.Y+18))
			if len(got) != 1 || got[0] != (MenuEvent{MenuApp, 0}) {
				t.Errorf("Settings reported %v", got)
			}
			got = nil
		}
		c.click(mid(m.HeaderRect(0)))
		if len(got) != 1 || got[0] != (MenuEvent{0, -1}) {
			t.Errorf("home %d: File reported %v", home, got)
		}
	}
}

// TestOptionsInFile checks that the File page has Options at the foot of
// its column on Windows, and nothing there elsewhere.
func TestOptionsInFile(t *testing.T) {
	th := NewTheme(NewFontLibrary(), ChromeText, ChromeText)
	for _, home := range []settingsHome{settingsInFile, settingsInWindowMenu, settingsInSystemMenu} {
		useSettingsHome(t, home)
		var b Backstage
		b.Show(PageInfo)
		c := &clicker{w: func(gtx layout.Context) layout.Dimensions {
			return b.Layout(gtx, th, BackstageConfig{}, func(BackstageEvent) {})
		}}
		for y := 690; y > 560 && b.Page == PageInfo; y -= 10 {
			c.click(image.Pt(60, y))
		}
		want, name := PageInfo, "Settings"
		if home == settingsInFile {
			want, name = PageSettings, "Options"
		}
		if b.Page != want {
			t.Errorf("home %d: clicks at the foot showed %v, want %v", home, b.Page, want)
		}
		if PageSettings.String() != name || !strings.HasPrefix(SettingsPlace(), name) {
			t.Errorf("home %d: page %q, place %q", home, PageSettings, SettingsPlace())
		}
	}
}

// TestRequestSettings checks that the settings open in the window last
// focused, once, and in none when every window has closed.
func TestRequestSettings(t *testing.T) {
	var a, b SettingsTarget
	woken := 0
	wake := func() { woken++ }
	closeA, closeB := a.Open(wake), b.Open(wake)
	a.focused()
	RequestSettings()
	if !a.Asked() || a.Asked() || b.Asked() || woken != 1 {
		t.Error("the request didn't go once to the window last focused")
	}
	closeA()
	RequestSettings()
	if !b.Asked() || a.Asked() {
		t.Error("the request didn't go to the window left")
	}
	closeB()
	if CanShowSettings() {
		t.Error("settings offered without a window")
	}
	RequestSettings() // nothing to do
}
