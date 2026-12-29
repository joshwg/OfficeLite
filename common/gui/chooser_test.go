// Tests for the start window: choosing an app by mouse and by keyboard,
// and the tooltips that name the keys.

package gui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"officelite/common/doctype"
	"officelite/common/limits"
)

// TestChooser checks that a click, a letter, and Enter on the focused card
// each choose the right app exactly once, and that Esc cancels.
func TestChooser(t *testing.T) {
	press := func(n key.Name) []event.Event {
		return []event.Event{key.Event{Name: n, State: key.Press}, key.Event{Name: n, State: key.Release}}
	}
	click := func(x float32) []event.Event {
		p := f32.Pt(x, float32(ChooserHeight)/2)
		return []event.Event{
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p},
		}
	}
	const canceled = doctype.Unknown
	for _, c := range []struct {
		name   string
		events [][]event.Event
		want   doctype.Kind
	}{
		{"click left", [][]event.Event{click(120)}, doctype.Document},
		{"click right", [][]event.Event{click(360)}, doctype.Spreadsheet},
		{"W", [][]event.Event{press("W")}, doctype.Document},
		{"E", [][]event.Event{press("E")}, doctype.Spreadsheet},
		{"Enter", [][]event.Event{press(key.NameReturn)}, doctype.Document},
		{"Right, Enter", [][]event.Event{press(key.NameRightArrow), press(key.NameReturn)}, doctype.Spreadsheet},
		{"Right, Left, Enter", [][]event.Event{press(key.NameRightArrow), press(key.NameLeftArrow), press(key.NameReturn)}, doctype.Document},
		{"Esc", [][]event.Event{press(key.NameEscape)}, canceled},
		{"W twice", [][]event.Event{press("W"), press("W")}, doctype.Document},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []doctype.Kind
			ch := NewChooser(NewFontLibrary(), func(k doctype.Kind) { got = append(got, k) }, func() { got = append(got, canceled) })
			var router input.Router
			var ops op.Ops
			frame := func() {
				ops.Reset()
				gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
					Constraints: layout.Exact(image.Pt(int(ChooserWidth), int(ChooserHeight))), Source: router.Source()}
				ch.Layout(gtx)
				router.Frame(gtx.Ops)
			}
			frame()
			frame()
			for _, evs := range c.events {
				router.Queue(evs...)
				frame()
				frame()
			}
			if len(got) != 1 || got[0] != c.want {
				t.Errorf("chose %v, want [%v]", got, c.want)
			}
		})
	}
}

// TestChooserTips checks that resting the pointer on an icon shows a
// tooltip with that app's key, and that a click still chooses the app.
func TestChooserTips(t *testing.T) {
	for _, c := range []struct {
		x    float32
		key  string
		kind doctype.Kind
	}{{120, "W", doctype.Document}, {360, "E", doctype.Spreadsheet}} {
		got := doctype.Unknown
		ch := NewChooser(NewFontLibrary(), func(k doctype.Kind) { got = k }, func() {})
		var router input.Router
		var ops op.Ops
		now := time.Now()
		frame := func(after time.Duration) {
			now = now.Add(after)
			ops.Reset()
			ch.Layout(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
				Constraints: layout.Exact(image.Pt(int(ChooserWidth), int(ChooserHeight))), Source: router.Source()})
			router.Frame(&ops)
		}
		p := f32.Pt(c.x, float32(ChooserHeight)/2)
		frame(0)
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
		frame(0)
		frame(0)
		if !ch.tips.lastShow.IsZero() {
			t.Errorf("%s: tip shown at once", c.key)
		}
		frame(limits.TipDelay)
		if ch.tips.lastShow != now || ch.tips.tip.Keys != c.key {
			t.Errorf("tip %+v shown %v, want key %s", ch.tips.tip, ch.tips.lastShow == now, c.key)
		}
		router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		frame(0)
		frame(0)
		if got != c.kind {
			t.Errorf("click chose %v, want %v", got, c.kind)
		}
	}
}
