// Tests for touch.go: taps, double taps, long presses, pans, flings and
// pinches from sequences of touch pointer events.

package gui

import (
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"officelite/common/limits"
)

// touchRig drives a Touch with events at a controlled time.
type touchRig struct {
	t     *testing.T
	touch Touch
	now   time.Time
	at    time.Duration
}

// newTouchRig returns a rig at 1 pixel per dp.
func newTouchRig(t *testing.T) *touchRig {
	return &touchRig{t: t, now: time.Unix(1000, 0)}
}

// gtx is a context at the rig's time.
func (r *touchRig) gtx() layout.Context {
	return layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: r.now}
}

// wait moves the clock on by d.
func (r *touchRig) wait(d time.Duration) {
	r.now = r.now.Add(d)
	r.at += d
}

// ev sends one event of kind for finger id at (x, y).
func (r *touchRig) ev(kind pointer.Kind, id int, x, y float32) []TouchEvent {
	return r.touch.Event(r.gtx(), pointer.Event{
		Kind: kind, Source: pointer.Touch, PointerID: pointer.ID(id),
		Position: f32.Pt(x, y), Time: r.at,
	})
}

// frame runs Frame at the rig's time.
func (r *touchRig) frame() []TouchEvent { return r.touch.Frame(r.gtx()) }

// kinds lists the kinds of evs.
func kinds(evs []TouchEvent) []TouchKind {
	var k []TouchKind
	for _, e := range evs {
		k = append(k, e.Kind)
	}
	return k
}

// TestTouchTap: a quick touch is a tap; a second one soon after at the
// same place is a double tap, and a third starts over.
func TestTouchTap(t *testing.T) {
	r := newTouchRig(t)
	for i, want := range []int{1, 2, 1} {
		r.ev(pointer.Press, i, 50, 60)
		r.wait(50 * time.Millisecond)
		got := r.ev(pointer.Release, i, 51, 60)
		if len(got) != 1 || got[0].Kind != TouchTap || got[0].Count != want || got[0].Pos != f32.Pt(50, 60) {
			t.Fatalf("tap %d: got %+v, want a tap with count %d at the press", i, got, want)
		}
		r.wait(100 * time.Millisecond)
	}
	// Too late for a double tap.
	r.wait(limits.TouchDoubleTap)
	r.ev(pointer.Press, 9, 50, 60)
	if got := r.ev(pointer.Release, 9, 50, 60); got[0].Count != 1 {
		t.Errorf("late second tap: count %d, want 1", got[0].Count)
	}
}

// TestTouchPan: a drag past the slop pans by the finger's movement,
// opposite to it (the content follows the finger); a fast release flings.
func TestTouchPan(t *testing.T) {
	r := newTouchRig(t)
	r.ev(pointer.Press, 0, 100, 300)
	if got := r.ev(pointer.Drag, 0, 100, 297); got != nil {
		t.Fatalf("inside the slop: got %+v, want nothing", got)
	}
	var total f32.Point
	for y := float32(280); y >= 100; y -= 20 {
		r.wait(10 * time.Millisecond)
		for _, e := range r.ev(pointer.Drag, 0, 100, y) {
			if e.Kind != TouchPan {
				t.Fatalf("got %v, want pans", e.Kind)
			}
			total = total.Add(e.Delta)
		}
	}
	if total != f32.Pt(0, 200) {
		t.Errorf("panned %v, want (0,200): the finger moved up 200", total)
	}
	r.wait(10 * time.Millisecond)
	if got := r.ev(pointer.Release, 0, 100, 100); got != nil {
		t.Errorf("release after a pan: got %+v, want nothing", got)
	}
	r.wait(16 * time.Millisecond)
	got := r.frame()
	if len(got) != 1 || got[0].Kind != TouchPan || got[0].Delta.Y <= 0 {
		t.Fatalf("fling frame: got %+v, want a pan downward", got)
	}
	// The fling dies away.
	for i := 0; i < 1000 && r.touch.Active(); i++ {
		r.wait(16 * time.Millisecond)
		r.frame()
	}
	if r.touch.Active() {
		t.Error("the fling never stopped")
	}
}

// TestTouchPanRestNoFling: a finger that rests before lifting doesn't fling.
func TestTouchPanRestNoFling(t *testing.T) {
	r := newTouchRig(t)
	r.ev(pointer.Press, 0, 100, 300)
	r.wait(10 * time.Millisecond)
	r.ev(pointer.Drag, 0, 100, 200)
	r.wait(limits.TouchVelocityWindow * 2)
	r.ev(pointer.Release, 0, 100, 200)
	r.wait(16 * time.Millisecond)
	if got := r.frame(); got != nil {
		t.Errorf("got %+v, want no fling", got)
	}
}

// TestTouchHold: a resting finger becomes a hold; moving drags it and
// lifting ends it, saying whether it moved.
func TestTouchHold(t *testing.T) {
	r := newTouchRig(t)
	r.ev(pointer.Press, 0, 40, 40)
	if got := r.frame(); got != nil {
		t.Fatalf("at once: got %+v", got)
	}
	r.wait(limits.TouchHold)
	if got := r.frame(); len(got) != 1 || got[0].Kind != TouchHold || got[0].Pos != f32.Pt(40, 40) {
		t.Fatalf("after the hold time: got %+v, want a hold at the press", got)
	}
	if got := r.ev(pointer.Drag, 0, 80, 40); len(got) != 1 || got[0].Kind != TouchHoldDrag || got[0].Pos != f32.Pt(80, 40) {
		t.Fatalf("drag: got %+v, want a hold drag", got)
	}
	if got := r.ev(pointer.Release, 0, 80, 40); len(got) != 1 || got[0].Kind != TouchHoldEnd || !got[0].Moved {
		t.Fatalf("release: got %+v, want a moved hold end", got)
	}

	// Held and lifted without moving: Moved is false (the context menu).
	r.ev(pointer.Press, 1, 40, 40)
	r.wait(limits.TouchHold)
	r.frame()
	if got := r.ev(pointer.Release, 1, 41, 40); len(got) != 1 || got[0].Kind != TouchHoldEnd || got[0].Moved {
		t.Fatalf("still release: got %+v, want an unmoved hold end", got)
	}
}

// TestTouchPinch: two fingers spreading zoom in about their middle; no tap
// follows when they lift.
func TestTouchPinch(t *testing.T) {
	r := newTouchRig(t)
	r.ev(pointer.Press, 0, 100, 100)
	r.ev(pointer.Press, 1, 200, 100)
	got := r.ev(pointer.Drag, 1, 300, 100)
	if k := kinds(got); len(k) != 2 || k[0] != TouchPinch || k[1] != TouchPan {
		t.Fatalf("got %v, want a pinch and a pan", k)
	}
	if got[0].Scale != 2 {
		t.Errorf("scale %v, want 2", got[0].Scale)
	}
	if got[0].Pos != f32.Pt(200, 100) {
		t.Errorf("center %v, want (200,100)", got[0].Pos)
	}
	if got := r.ev(pointer.Release, 1, 300, 100); got != nil {
		t.Errorf("first finger up: got %+v", got)
	}
	if got := r.ev(pointer.Drag, 0, 50, 100); got != nil {
		t.Errorf("the finger left down after a pinch: got %+v, want nothing", got)
	}
	if got := r.ev(pointer.Release, 0, 50, 100); got != nil {
		t.Errorf("last finger up: got %+v, want no tap", got)
	}
	if r.touch.Active() {
		t.Error("still active after every finger lifted")
	}
}

// TestTouchCancel: a cancel ends a hold and stops a fling.
func TestTouchCancel(t *testing.T) {
	r := newTouchRig(t)
	r.ev(pointer.Press, 0, 10, 10)
	r.wait(limits.TouchHold)
	r.frame()
	got := r.touch.Event(r.gtx(), pointer.Event{Kind: pointer.Cancel, Source: pointer.Touch})
	if len(got) != 1 || got[0].Kind != TouchHoldCancel {
		t.Fatalf("got %+v, want a hold cancel", got)
	}
	if r.touch.Active() {
		t.Error("still active after the cancel")
	}
}
