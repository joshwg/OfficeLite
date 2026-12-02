// Touch gestures for the document views: a Touch turns a view's touch
// screen pointer events (Source pointer.Touch) into taps, double taps,
// long presses and the drag that follows one, pans that scroll (and keep
// going after the finger lifts — a fling) and two-finger pinches that
// zoom. Mouse and pen events don't belong here: the views handle those as
// before.

package gui

import (
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"officelite/common/limits"
)

// TouchKind is what a TouchEvent reports.
type TouchKind uint8

const (
	// TouchTap is a quick touch that didn't move: Pos, and Count 2 for
	// the second tap of a double tap.
	TouchTap TouchKind = iota + 1
	// TouchHold is a finger that rested at Pos for limits.TouchHold.
	TouchHold
	// TouchHoldDrag is the held finger moving, now at Pos.
	TouchHoldDrag
	// TouchHoldEnd is the held finger lifting at Pos; Moved tells whether
	// it moved after TouchHold.
	TouchHoldEnd
	// TouchHoldCancel is a hold ended by the system (or a second finger)
	// rather than by lifting the finger.
	TouchHoldCancel
	// TouchPan scrolls the view by Delta pixels (positive: show what is
	// further right and down, as a wheel does).
	TouchPan
	// TouchPinch zooms by Scale (relative to the last TouchPinch) about
	// Pos, the point between the fingers.
	TouchPinch
)

// TouchEvent is one gesture step.
type TouchEvent struct {
	Kind  TouchKind
	Pos   f32.Point
	Count int
	Delta f32.Point
	Scale float32
	Moved bool
}

// touchState is where a Touch is in a gesture.
type touchState uint8

const (
	touchIdle     touchState = iota
	touchPending             // one finger down, not yet a tap, pan or hold
	touchPanning             // one finger dragging the view
	touchHolding             // one finger held, then maybe dragging
	touchPinching            // two fingers down
	touchDone                // a pinch ended: wait for every finger to lift
)

// touchFinger is a finger on the screen.
type touchFinger struct {
	id  pointer.ID
	pos f32.Point
}

// touchSample is a finger position at a time, for the fling speed.
type touchSample struct {
	at  time.Duration
	pos f32.Point
}

// Touch recognizes the gestures of one view. Feed it the view's touch
// events with Event and call Frame once per frame after them.
type Touch struct {
	state      touchState
	fingers    []touchFinger
	start      f32.Point
	pressedAt  time.Time // frame time of the press, for the hold timer
	holdMoved  bool
	samples    []touchSample
	pinchDist  float32
	lastTap    time.Duration
	lastTapPos f32.Point
	taps       int
	fling      f32.Point // pixels per second
	flingAt    time.Time
}

// IsTouch reports whether e comes from a touch screen.
func IsTouch(e pointer.Event) bool { return e.Source == pointer.Touch }

// Active reports whether a gesture is in progress or a fling is moving.
func (t *Touch) Active() bool { return t.state != touchIdle || t.fling != (f32.Point{}) }

// Stop ends a fling.
func (t *Touch) Stop() { t.fling = f32.Point{} }

// Event takes one touch pointer event and returns the gesture steps it
// completes.
func (t *Touch) Event(gtx layout.Context, e pointer.Event) []TouchEvent {
	slop := float32(gtx.Dp(limits.TouchSlopDp))
	switch e.Kind {
	case pointer.Press:
		t.fling = f32.Point{}
		t.fingers = append(t.fingers, touchFinger{e.PointerID, e.Position})
		switch t.state {
		case touchIdle:
			t.state = touchPending
			t.start = e.Position
			t.pressedAt = gtx.Now
			t.holdMoved = false
			t.samples = append(t.samples[:0], touchSample{e.Time, e.Position})
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(limits.TouchHold)})
		case touchPending, touchPanning, touchHolding:
			var out []TouchEvent
			if t.state == touchHolding {
				out = append(out, TouchEvent{Kind: TouchHoldCancel, Pos: t.fingers[0].pos})
			}
			if len(t.fingers) == 2 {
				t.state = touchPinching
				t.pinchDist = t.spread()
			} else {
				t.state = touchDone
			}
			return out
		case touchPinching:
			t.state = touchDone // a third finger: stop zooming
		}
	case pointer.Drag, pointer.Move:
		i := t.finger(e.PointerID)
		if i < 0 {
			return nil
		}
		prev := t.fingers[i].pos
		t.fingers[i].pos = e.Position
		switch t.state {
		case touchPending:
			if touchDist(e.Position, t.start) < slop {
				return nil
			}
			t.state = touchPanning
			prev = t.start
			fallthrough
		case touchPanning:
			t.sample(e.Time, e.Position)
			return []TouchEvent{{Kind: TouchPan, Delta: prev.Sub(e.Position)}}
		case touchHolding:
			if !t.holdMoved && touchDist(e.Position, t.start) < slop {
				return nil
			}
			t.holdMoved = true
			return []TouchEvent{{Kind: TouchHoldDrag, Pos: e.Position}}
		case touchPinching:
			d := t.spread()
			if t.pinchDist <= 0 || d <= 0 {
				return nil
			}
			scale := d / t.pinchDist
			t.pinchDist = d
			c := t.center()
			// The fingers moving together also pan.
			pc := c.Sub(e.Position.Sub(prev).Mul(0.5))
			return []TouchEvent{
				{Kind: TouchPinch, Pos: c, Scale: scale},
				{Kind: TouchPan, Delta: pc.Sub(c)},
			}
		}
	case pointer.Release:
		i := t.finger(e.PointerID)
		if i < 0 {
			return nil
		}
		t.fingers = append(t.fingers[:i], t.fingers[i+1:]...)
		var out []TouchEvent
		switch t.state {
		case touchPending:
			count := 1
			if t.taps == 1 && e.Time-t.lastTap < limits.TouchDoubleTap && touchDist(e.Position, t.lastTapPos) < float32(gtx.Dp(limits.TouchDoubleTapDp)) {
				count = 2
			}
			t.taps = count % 2
			t.lastTap, t.lastTapPos = e.Time, e.Position
			out = append(out, TouchEvent{Kind: TouchTap, Pos: t.start, Count: count})
		case touchPanning:
			t.sample(e.Time, e.Position)
			t.startFling(gtx, e.Time)
		case touchHolding:
			out = append(out, TouchEvent{Kind: TouchHoldEnd, Pos: e.Position, Moved: t.holdMoved})
		}
		switch {
		case len(t.fingers) == 0:
			t.state = touchIdle
		case t.state == touchPinching || t.state == touchDone:
			t.state = touchDone // the other finger stays down: no tap or pan
		default:
			t.state = touchIdle
			t.fingers = t.fingers[:0]
		}
		return out
	case pointer.Cancel:
		var out []TouchEvent
		if t.state == touchHolding {
			out = append(out, TouchEvent{Kind: TouchHoldCancel, Pos: t.start})
		}
		t.state = touchIdle
		t.fingers = t.fingers[:0]
		t.fling = f32.Point{}
		return out
	}
	return nil
}

// Frame returns the steps that come with time rather than with an event:
// the long press once the finger has rested long enough, and the fling's
// scrolling. It asks for the frames it needs.
func (t *Touch) Frame(gtx layout.Context) []TouchEvent {
	if t.state == touchPending {
		at := t.pressedAt.Add(limits.TouchHold)
		if !gtx.Now.Before(at) {
			t.state = touchHolding
			return []TouchEvent{{Kind: TouchHold, Pos: t.start}}
		}
		gtx.Execute(op.InvalidateCmd{At: at})
	}
	if t.fling == (f32.Point{}) {
		return nil
	}
	dt := gtx.Now.Sub(t.flingAt).Seconds()
	t.flingAt = gtx.Now
	if dt <= 0 {
		gtx.Execute(op.InvalidateCmd{})
		return nil
	}
	dt = min(dt, 0.1) // a stalled frame doesn't jump
	delta := t.fling.Mul(float32(dt))
	t.fling = t.fling.Mul(float32(math.Exp(-dt / limits.TouchFlingDecay.Seconds())))
	if touchLen(t.fling) < float32(gtx.Dp(limits.TouchFlingMinDp)) {
		t.fling = f32.Point{}
	} else {
		gtx.Execute(op.InvalidateCmd{})
	}
	return []TouchEvent{{Kind: TouchPan, Delta: delta}}
}

// startFling sets the fling going at the speed of the pan's last
// TouchVelocityWindow, ending at now.
func (t *Touch) startFling(gtx layout.Context, now time.Duration) {
	t.fling = f32.Point{}
	if len(t.samples) < 2 {
		return
	}
	last := t.samples[len(t.samples)-1]
	first := last
	for i := len(t.samples) - 2; i >= 0; i-- {
		if now-t.samples[i].at > limits.TouchVelocityWindow {
			break
		}
		first = t.samples[i]
	}
	dt := (last.at - first.at).Seconds()
	if dt <= 0 || now-last.at > limits.TouchVelocityWindow {
		return
	}
	v := first.pos.Sub(last.pos).Mul(float32(1 / dt))
	if top := float32(gtx.Dp(limits.TouchFlingMaxDp)); touchLen(v) > top {
		v = v.Mul(top / touchLen(v))
	}
	if touchLen(v) < float32(gtx.Dp(limits.TouchFlingMinDp)) {
		return
	}
	t.fling, t.flingAt = v, gtx.Now
	gtx.Execute(op.InvalidateCmd{})
}

// sample records a pan position, keeping only the recent ones.
func (t *Touch) sample(at time.Duration, p f32.Point) {
	t.samples = append(t.samples, touchSample{at, p})
	if n := len(t.samples); n > 32 {
		t.samples = append(t.samples[:0], t.samples[n-16:]...)
	}
}

// finger returns the index of the finger with id, or -1.
func (t *Touch) finger(id pointer.ID) int {
	for i, f := range t.fingers {
		if f.id == id {
			return i
		}
	}
	return -1
}

// spread is the distance between the first two fingers.
func (t *Touch) spread() float32 {
	if len(t.fingers) < 2 {
		return 0
	}
	return touchDist(t.fingers[0].pos, t.fingers[1].pos)
}

// center is the point between the first two fingers.
func (t *Touch) center() f32.Point {
	return t.fingers[0].pos.Add(t.fingers[1].pos).Mul(0.5)
}

// touchDist is the distance between a and b.
func touchDist(a, b f32.Point) float32 { return touchLen(a.Sub(b)) }

// touchLen is p's distance from the origin.
func touchLen(p f32.Point) float32 {
	return float32(math.Hypot(float64(p.X), float64(p.Y)))
}
