// The grid on touch screens: touch gestures (gui.Touch) turned into the
// grid's mouse actions, scrolling and zooming, and keeping the active cell
// in view when an on-screen keyboard makes the grid shorter.
//
//	tap               click: select the cell (a double tap edits it)
//	long press        start a range at the cell (or grab what a mouse
//	                  press there would: fill handle, divider, chart),
//	                  then drag to extend it
//	long press, lift  the context menu
//	drag              scroll, and keep going after a quick flick
//	pinch             zoom

package ui

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"officelite/common/gui"
	"officelite/excel"
	"officelite/excel/render"
)

// touchGestures carries out the grid's touch gestures.
func (a *App) touchGestures(gtx layout.Context, st *sheetState, evs []gui.TouchEvent) {
	g := &a.grid
	for _, t := range evs {
		switch t.Kind {
		case gui.TouchTap:
			a.fold.Close() // the sheet is back in front
			// The grid tells a double click by the press times (and
			// the same cell): make them say what the gesture found.
			at := g.lastPress + 2*excel.UIDoubleClick
			if t.Count == 2 {
				at = g.lastPress + 1
			}
			a.gridPointerEvent(gtx, st, touchMouse(pointer.Press, t.Pos, pointer.ButtonPrimary, at))
			a.gridPointerEvent(gtx, st, touchMouse(pointer.Release, t.Pos, 0, at))
		case gui.TouchHold:
			a.fold.Close()
			at := g.lastPress + 2*excel.UIDoubleClick
			a.gridPointerEvent(gtx, st, touchMouse(pointer.Press, t.Pos, pointer.ButtonPrimary, at))
		case gui.TouchHoldDrag:
			a.gridPointerEvent(gtx, st, touchMouse(pointer.Drag, t.Pos, pointer.ButtonPrimary, 0))
		case gui.TouchHoldEnd:
			a.gridPointerEvent(gtx, st, touchMouse(pointer.Release, t.Pos, 0, 0))
			if !t.Moved {
				a.gridPointerEvent(gtx, st, touchMouse(pointer.Press, t.Pos, pointer.ButtonSecondary, 0))
				a.gridPointerEvent(gtx, st, touchMouse(pointer.Release, t.Pos, 0, 0))
			}
		case gui.TouchHoldCancel:
			a.gridPointerEvent(gtx, st, touchMouse(pointer.Cancel, t.Pos, 0, 0))
		case gui.TouchPan:
			a.wheel(gtx, st, pointer.Event{Kind: pointer.Scroll, Scroll: t.Delta})
		case gui.TouchPinch:
			a.setZoom(a.zoom * t.Scale)
		}
	}
}

// touchMouse is a mouse event of kind at p with buttons held, at time at,
// standing in for a touch gesture.
func touchMouse(kind pointer.Kind, p f32.Point, buttons pointer.Buttons, at time.Duration) pointer.Event {
	return pointer.Event{Kind: kind, Source: pointer.Mouse, Position: p, Buttons: buttons, Time: at}
}

// keepActiveShown scrolls the active cell back into view after the grid
// got shorter (an on-screen keyboard opening), if it was in view before.
// It runs after the grid is drawn at its new size and asks for another
// frame when it scrolls.
func (a *App) keepActiveShown(gtx layout.Context, v *render.View, prev image.Point, wasShown bool) {
	if !wasShown || prev.Y == 0 || gtx.Constraints.Max.Y >= prev.Y {
		return
	}
	top, left := v.TopRow, v.LeftCol
	v.EnsureVisible(v.Sel.Active.Row, v.Sel.Active.Col)
	if v.TopRow != top || v.LeftCol != left {
		gtx.Execute(op.InvalidateCmd{})
	}
}

// activeRowShown reports whether the active cell's row is on screen.
func activeRowShown(v *render.View) bool {
	r := v.Sel.Active.Row
	return r < v.Sheet.FreezeRows || r >= v.TopRow && r < v.TopRow+v.VisibleRows()
}
