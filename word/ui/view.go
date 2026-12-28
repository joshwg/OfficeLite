// The page view: drawing the pages and caret, scrolling, the mouse and
// keyboard in the view, the clipboard, and applying styles.

package ui

import (
	"image"
	"io"
	"math"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"officelite/common/colors"
	"officelite/common/gui"
	"officelite/word"
	wl "officelite/word/layout"
	"officelite/word/model"
)

// pageShadow is under each page; the selection and caret colors are the
// palette's (gui.DocSel, gui.DocInk), as dark mode turns the page dark.
var pageShadow = colors.RGBA(0, 0, 0, 0x30)

// docView is the page view's state; its address is the input tag.
type docView struct {
	zoom         float64
	scrollY      float64 // points from the top of the page view
	scrollX      int     // pixels, when the page is wider than the view
	focusPending bool
	focused      bool
	ensureCaret  bool
	goalX        float64 // remembered caret x for Up/Down, page points
	hasGoal      bool
	dragging     bool
	clicks       int
	wordA, wordB model.Pos // the word or paragraph a double or triple click selected
	lastClick    time.Time
	lastPos      f32.Point
	blinkStart   time.Time
	wheelZoom    float32
	size         image.Point
	scale        float64   // pixels per point
	skipSpace    bool      // Ctrl+Space also types a space; drop it
	ime          imeReport // what the platform's text input was last told (ime.go)

	// eol is the caret's end-of-line affinity, set by End (and Up/Down)
	// on a line wrapped after a hyphen or inside a word: the caret at the
	// line's end shows there, not at the next line's start. It holds
	// while the caret stays at eolAt in eolEd's document version eolVer.
	eol    bool
	eolAt  model.Pos
	eolVer int
	eolEd  *model.Editor

	m       mouseState // mouse.go
	vbar    gui.Scrollbar
	hbar    gui.Scrollbar // when the page is wider than the view
	zoomCtl gui.ZoomControl

	touch       gui.Touch // touch screen gestures (touch.go)
	forceClicks int       // the click count of the next press, made from a gesture
	fit         fitMode   // zooming to fit the view's width (touch.go)
}

// resetBlink restarts the caret blink so the caret shows at once.
func (v *docView) resetBlink() { v.blinkStart = time.Now() }

// pageX is the left edge of the widest page in view pixels (narrower
// pages are centered under it; see wl.Page.X).
func (d *window) pageX() int {
	v := &d.v
	pw := int(math.Round(d.eng.Width * v.scale))
	if pw+fitGap <= v.size.X {
		return (v.size.X - pw) / 2
	}
	return 8 - v.scrollX
}

// layoutDoc draws the page view: it handles its input, brings the layout
// up to date, draws the visible pages with their extras, the caret and
// drag overlays, and the context menu.
func (d *window) layoutDoc(gtx layout.Context) layout.Dimensions {
	v := &d.v
	// The view getting shorter (an on-screen keyboard opening) keeps the
	// caret in view, if it was.
	if prev := v.size; gtx.Constraints.Max.Y < prev.Y && d.caretShown(prev.Y) {
		v.ensureCaret = true
	}
	v.size = gtx.Constraints.Max
	d.applyFit(gtx) // touch.go
	v.scale = v.zoom * float64(gtx.Metric.PxPerDp) * 96 / 72
	v.scrollX = min(max(v.scrollX, 0), d.pageOverflow())
	tag := &d.v
	if v.focusPending && !d.modalOpen() && !d.nameEd.Active() { // the title bar's name keeps the keyboard while typed
		v.focusPending = false
		gtx.Execute(key.FocusCmd{Tag: tag})
	}
	if d.opening() {
		d.docScroll(gtx) // a placeholder document only scrolls (ui.go)
	} else {
		d.docPointer(gtx)
		d.docKeys(gtx)
		d.insertKeys(gtx)
	}
	d.reportIME(gtx)
	d.relayout()
	d.ghost.drawn = false // until this frame draws it (predict.go)
	if v.ensureCaret {
		v.ensureCaret = false
		d.scrollToCaret()
	}
	viewH := float64(v.size.Y) / v.scale
	v.scrollY = min(max(v.scrollY, 0), max(d.eng.Height-viewH, 0))

	size := v.size
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	defer area.Pop()
	gui.FillRect(gtx.Ops, image.Rectangle{Max: size}, gui.CanvasBG)
	event.Op(gtx.Ops, tag)
	d.docCursor(gtx)
	key.InputHintOp{Tag: tag, Hint: key.HintText}.Add(gtx.Ops)

	px := d.pageX()
	for _, pg := range d.eng.Pages {
		top := (pg.Top - v.scrollY) * v.scale
		h := pg.Height * v.scale
		if top+h < 0 || top > float64(size.Y) {
			continue
		}
		x0 := px + int(math.Round(pg.X*v.scale))
		r := image.Rect(x0, int(math.Round(top)), x0+int(math.Round(pg.Width*v.scale)), int(math.Round(top+h)))
		gui.FillRect(gtx.Ops, r.Add(image.Pt(2, 2)), pageShadow)
		if gui.IsDark() { // a shadow doesn't show on the dark canvas: outline the page
			gui.FillRect(gtx.Ops, r.Inset(-1), gui.ChromeLine)
		}
		off := op.Offset(r.Min).Push(gtx.Ops)
		sel := d.ed.Sel
		if d.hf.on {
			sel = model.Selection{} // drawn by drawPageExtras
		}
		d.eng.DrawPage(gtx.Ops, pg, wl.DrawOptions{
			Scale:     v.scale,
			Sel:       sel,
			SelColor:  gui.DocSel,
			Y0:        max(-top/v.scale, 0),
			Y1:        (float64(size.Y) - top) / v.scale,
			HFDim:     !d.editingHF(),
			BodyDim:   d.editingHF(),
			ShowMarks: d.showMarks,
			Ink:       gui.DocColor,
		})
		d.drawPageExtras(gtx, pg)
		off.Pop()
	}
	d.drawCaret(gtx, px)
	d.drawInsertOverlay(gtx, px)
	d.drawDropCaret(gtx, px)
	d.drawBorderGuide(gtx, px)
	d.contextMenuLayout(gtx)
	return layout.Dimensions{Size: size}
}

// drawCaret draws the blinking caret when the view has focus and the
// selection is empty, scheduling the next blink.
//
// In the browser, the window counts as focused only while Gio's hidden
// <textarea> has the page's focus, and a phone's browser won't give an
// input the focus before the user touches the page: a document just
// opened showed no caret at all. There the caret shows whenever the view
// holds the app's keyboard focus.
func (d *window) drawCaret(gtx layout.Context, px int) {
	v := &d.v
	focused := v.focused || runtime.GOOS == "js" && gtx.Focused(v)
	if !focused || !d.ed.Sel.Empty() || d.back.Visible {
		return
	}
	since := time.Since(v.blinkStart)
	phase := since / word.UIBlinkInterval
	gtx.Execute(op.InvalidateCmd{At: v.blinkStart.Add((phase + 1) * word.UIBlinkInterval)})
	if phase%2 == 1 {
		return
	}
	c, ok := d.caret()
	if !ok {
		return
	}
	pg := d.ceng().Pages[c.Page]
	x := px + int(math.Round((pg.X+c.X)*v.scale))
	y := (pg.Top + c.Y - v.scrollY) * v.scale
	w := max(1, gtx.Dp(1))
	gui.FillRect(gtx.Ops, image.Rect(x, int(math.Round(y)), x+w, int(math.Round(y+c.H*v.scale))), gui.DocInk)
}

// scrollToCaret scrolls the least amount that shows the caret.
func (d *window) scrollToCaret() {
	v := &d.v
	c, ok := d.caret()
	if !ok || v.scale == 0 {
		return
	}
	top := d.ceng().Pages[c.Page].Top + c.Y
	viewH := float64(v.size.Y) / v.scale
	margin := min(24.0, viewH/4)
	if top-margin < v.scrollY {
		v.scrollY = top - margin
	} else if top+c.H+margin > v.scrollY+viewH {
		v.scrollY = top + c.H + margin - viewH
	}
	if pw := int(d.eng.Width * v.scale); pw+16 > v.size.X {
		x := int((d.ceng().Pages[c.Page].X+c.X)*v.scale) + 8
		if x-v.scrollX < 16 {
			v.scrollX = max(x-16, 0)
		} else if x-v.scrollX > v.size.X-16 {
			v.scrollX = x - v.size.X + 16
		}
	} else {
		v.scrollX = 0
	}
}

// viewPos converts a pointer position in the page view to a document
// position.
func (d *window) viewPos(p f32.Point) model.Pos {
	v := &d.v
	x := (float64(p.X) - float64(d.pageX())) / v.scale
	y := v.scrollY + float64(p.Y)/v.scale
	return d.ceng().HitView(x, y)
}

// docScroll takes only the page view's wheel events, while a file loads
// into the window (opening): clicks, keys and typing are dropped.
func (d *window) docScroll(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &d.v,
			Kinds:   pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -word.UIMaxScroll, Max: word.UIMaxScroll},
			ScrollY: pointer.ScrollRange{Min: -word.UIMaxScroll, Max: word.UIMaxScroll},
		})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
			d.wheel(gtx, e)
		}
	}
}

// docPointer handles the page view's mouse: clicks and drags that place
// the caret, select or move text, the context menu and the wheel.
func (d *window) docPointer(gtx layout.Context) {
	v := &d.v
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  v,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll | pointer.Move | pointer.Enter | pointer.Leave,
			ScrollX: pointer.ScrollRange{Min: -word.UIMaxScroll, Max: word.UIMaxScroll},
			ScrollY: pointer.ScrollRange{Min: -word.UIMaxScroll, Max: word.UIMaxScroll},
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		if gui.IsTouch(e) {
			d.touchGestures(gtx, v.touch.Event(gtx, e)) // touch.go
			continue
		}
		v.m.track(e)
		d.pointerEvent(gtx, e)
	}
	d.touchGestures(gtx, v.touch.Frame(gtx))
}

// pointerEvent handles one mouse event of the page view (or one made from
// a touch gesture, touch.go).
func (d *window) pointerEvent(gtx layout.Context, e pointer.Event) {
	v := &d.v
	switch e.Kind {
	case pointer.Press:
		d.autoSpace = autoSpace{} // a click ends what Tab's space allowed (predict.go)
		if e.Buttons.Contain(pointer.ButtonSecondary) && !v.dragging {
			gtx.Execute(key.FocusCmd{Tag: v})
			d.contextPress(e)
			return
		}
		if !e.Buttons.Contain(pointer.ButtonPrimary) {
			return
		}
		gtx.Execute(key.FocusCmd{Tag: v})
		now := time.Now()
		switch {
		case v.forceClicks > 0: // a touch gesture's (touch.go)
			v.clicks, v.forceClicks = v.forceClicks, 0
		case now.Sub(v.lastClick) < word.UIDoubleClickTime && e.Position.Sub(v.lastPos).X*e.Position.Sub(v.lastPos).X+e.Position.Sub(v.lastPos).Y*e.Position.Sub(v.lastPos).Y < 25:
			v.clicks = v.clicks%3 + 1
		default:
			v.clicks = 1
		}
		v.lastClick, v.lastPos = now, e.Position
		v.eol = false // a click puts the caret where it shows
		if d.hfPress(e.Position, v.clicks) {
			v.dragging, v.hasGoal = false, false
			v.resetBlink()
			return
		}
		if d.pressBorder(e) || d.pressMargin(e, v.clicks) {
			v.dragging, v.hasGoal = true, false
			v.resetBlink()
			return
		}
		pos := d.viewPos(e.Position)
		if d.pressObject(e, v.clicks) {
			v.dragging = d.ins.resizing || d.ins.moving
			v.hasGoal = false
			v.resetBlink()
			return
		}
		if v.clicks == 1 && !e.Modifiers.Contain(key.ModShift) && d.pressInSelection(e, pos) {
			v.dragging, v.hasGoal = true, false
			return
		}
		switch v.clicks {
		case 2:
			d.ed.SelectWord(pos)
		case 3:
			d.ed.SelectParagraph(pos.Para)
		default:
			d.ed.SetCaret(pos, e.Modifiers.Contain(key.ModShift))
		}
		v.wordA, v.wordB = d.ed.Sel.Ordered()
		v.dragging = true
		v.hasGoal = false
		v.resetBlink()
	case pointer.Drag:
		if !v.dragging || d.dragObject(e) || d.dragBorder(e) {
			return
		}
		// Dragging past the edges scrolls.
		if e.Position.Y < 0 {
			v.scrollY += float64(e.Position.Y) / v.scale / 2
		} else if e.Position.Y > float32(v.size.Y) {
			v.scrollY += float64(e.Position.Y-float32(v.size.Y)) / v.scale / 2
		}
		if d.dragMargin(e) || d.dragMove(e) {
			v.resetBlink()
			return
		}
		pos := d.viewPos(e.Position)
		if v.clicks == 1 {
			d.dragTo(pos)
		} else {
			// Extend by words or paragraphs from the original selection.
			a, b := v.wordA, v.wordB
			lo, hi := d.ed.WordAt(pos)
			if v.clicks == 3 {
				lo, hi = model.Pos{Para: pos.Para}, model.Pos{Para: pos.Para, Off: d.ed.Para(pos.Para).Len()}
			}
			if pos.Less(a) {
				d.ed.Select(b, lo)
			} else {
				d.ed.Select(a, hi)
			}
		}
		v.resetBlink()
	case pointer.Release, pointer.Cancel:
		if e.Kind == pointer.Cancel {
			d.cancelMouse()
		}
		moved := d.releaseMove(e) || d.releaseBorder() || d.ins.resizing || d.ins.moving
		d.releaseMargin()
		if e.Kind == pointer.Cancel {
			d.ins.resizing, d.ins.moving = false, false // a canceled picture resize or move changes nothing
		}
		if v.dragging && e.Kind == pointer.Release && !moved {
			d.painterRelease()
		}
		d.releaseObject()
		v.dragging = false
	case pointer.Scroll:
		d.wheel(gtx, e)
	}
}

// wheel scrolls the view; with Ctrl it zooms in steps, with Shift it
// scrolls sideways.
func (d *window) wheel(gtx layout.Context, e pointer.Event) {
	v := &d.v
	if e.Modifiers.Contain(key.ModShortcut) {
		v.wheelZoom += e.Scroll.Y
		step := float32(gtx.Dp(40))
		for v.wheelZoom >= step {
			v.wheelZoom -= step
			d.setZoom(v.zoom - 0.1)
		}
		for v.wheelZoom <= -step {
			v.wheelZoom += step
			d.setZoom(v.zoom + 0.1)
		}
		return
	}
	dx, dy := e.Scroll.X, e.Scroll.Y
	if e.Modifiers.Contain(key.ModShift) {
		dx, dy = dy, dx
	}
	v.scrollY += float64(dy) / v.scale
	v.scrollX = max(v.scrollX+int(dx), 0)
}

// vScrollbar draws the vertical scrollbar beside the pages and applies
// its scrolling.
func (d *window) vScrollbar(gtx layout.Context) layout.Dimensions {
	v := &d.v
	w := gtx.Dp(14)
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
	if v.scale > 0 {
		viewH := float64(gtx.Constraints.Max.Y) / v.scale
		d.scrollHints()
		v.scrollY = v.vbar.Layout(gtx, v.scrollY, viewH, d.eng.Height)
	}
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

// navKeys are the caret movement and editing keys, taken with or without
// Shift and Ctrl.
var navKeys = []key.Name{
	key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow,
	key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd,
	key.NameDeleteBackward, key.NameDeleteForward, key.NameReturn, key.NameEnter, key.NameTab,
}

// ctrlKeys are the editing shortcuts (with Ctrl).
var ctrlKeys = []key.Name{"A", "B", "I", "U", "C", "X", "V", "Z", "Y", "L", "E", "R", "J", key.NameSpace}

// docKeys handles the page view's keyboard: focus changes, typed text,
// pasted clipboard data and the key commands (key).
func (d *window) docKeys(gtx layout.Context) {
	tag := &d.v
	filters := []event.Filter{
		key.FocusFilter{Target: tag},
		transfer.TargetFilter{Target: tag, Type: "application/text"},
		key.Filter{Focus: tag, Name: "N", Required: key.ModShortcut | key.ModShift},
		key.Filter{Focus: tag, Name: "Z", Required: key.ModShortcut | key.ModShift},
	}
	for _, n := range navKeys {
		filters = append(filters, key.Filter{Focus: tag, Name: n, Optional: key.ModShift | key.ModShortcut})
	}
	// Ctrl+Tab with the Mac's own Ctrl key (elsewhere it is ModShortcut).
	filters = append(filters, key.Filter{Focus: tag, Name: key.NameTab, Required: key.ModCtrl, Optional: key.ModShift})
	for _, n := range ctrlKeys {
		filters = append(filters, key.Filter{Focus: tag, Name: n, Required: key.ModShortcut})
	}
	for _, n := range []key.Name{"1", "2", "3"} {
		filters = append(filters, key.Filter{Focus: tag, Name: n, Required: key.ModShortcut | key.ModAlt})
	}
	// A tab character from a key Gio does not deliver (Ctrl+Tab or
	// Option+Tab on a Mac): taken only with the focus, so it goes where
	// the user is typing.
	if d.v.focused && !d.modalOpen() {
		if n := gui.TakeLiteralTabs(); n > 0 {
			for range n {
				d.ed.InsertSpecial(model.RunTab)
			}
			d.v.hasGoal = false
			d.edited()
		}
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			d.v.focused = e.Focus
			d.v.ime.valid = false // a focus change clears the platform's text
			d.v.resetBlink()
		case key.EditEvent:
			if d.modalOpen() {
				continue
			}
			if d.v.skipSpace && e.Text == " " {
				d.v.skipSpace = false
				continue
			}
			d.v.skipSpace = false
			d.closeAutoSpace(e.Text) // predict.go
			d.imeEdit(e.Range, e.Text)
			d.v.hasGoal = false
			d.edited()
			if e.Text != "" {
				d.predictTyped(e.Text) // predict.go
			}
		case transfer.DataEvent:
			r := e.Open()
			b, err := io.ReadAll(r)
			if closeErr := r.Close(); err == nil {
				err = closeErr
			}
			if err == nil && len(b) == 0 {
				d.pastePlain = false // nothing to paste (the browser's Paste box cancelled)
			} else if err == nil {
				d.pasteData(string(b))
			} else {
				d.errMsg = "Paste failed: " + err.Error()
			}
		case key.Event:
			if e.State != key.Press || d.modalOpen() {
				continue
			}
			d.v.skipSpace = false
			d.key(gtx, e)
		}
	}
}

// key runs a key command in the page view.
func (d *window) key(gtx layout.Context, e key.Event) {
	ed := d.ed
	shift := e.Modifiers.Contain(key.ModShift)
	ctrl := e.Modifiers.Contain(key.ModShortcut)
	keepGoal := false
	endEOL := false           // the caret's new end-of-line affinity
	d.autoSpace = autoSpace{} // any key command ends what Tab's space allowed; Tab may set it again
	// Tab and Right Arrow take the prediction showing after the caret.
	// Ctrl+Tab is the physical Ctrl on a Mac too: Cmd+Tab is the
	// system's application switcher and never arrives.
	ctrlTab := e.Name == key.NameTab && (ctrl || e.Modifiers.Contain(key.ModCtrl))
	if (e.Name == key.NameTab || e.Name == key.NameRightArrow) && !ctrl && !ctrlTab && !shift && d.takeGhost(e.Name == key.NameTab) {
		d.v.hasGoal = false
		d.edited()
		return
	}
	switch e.Name {
	case key.NameLeftArrow:
		ed.Move(-1, ctrl, shift)
	case key.NameRightArrow:
		ed.Move(1, ctrl, shift)
	case key.NameUpArrow, key.NameDownArrow:
		dir := 1
		if e.Name == key.NameUpArrow {
			dir = -1
		}
		if ctrl {
			d.paragraphMove(dir, shift)
			break
		}
		endEOL = d.verticalMove(dir, shift)
		keepGoal = true
	case key.NameHome, key.NameEnd:
		var to model.Pos
		switch {
		case ctrl && e.Name == key.NameHome:
			to = model.Pos{}
		case ctrl:
			last := ed.NumParas() - 1
			to = model.Pos{Para: last, Off: ed.Para(last).Len()}
		default:
			a, b, eol := d.ceng().LineBounds(ed.Sel.Caret, d.caretEOL())
			to = a
			if e.Name == key.NameEnd {
				to, endEOL = b, eol
			}
		}
		ed.SetCaret(to, shift)
	case key.NamePageUp, key.NamePageDown:
		d.pageMove(e.Name == key.NamePageDown, shift)
		keepGoal = true
	case key.NameDeleteBackward:
		if ctrl && ed.Sel.Empty() {
			ed.Move(-1, true, true)
		}
		ed.Backspace()
		// Backing up while typing: a prediction for the shorter text
		// (often the one shown before, kept). predict.go
		defer d.predictTyped("")
	case key.NameDeleteForward:
		if ctrl && ed.Sel.Empty() {
			ed.Move(1, true, true)
		}
		ed.Delete()
	case key.NameReturn, key.NameEnter:
		switch {
		case ctrl:
			ed.InsertSpecial(model.RunPageBreak)
		case shift:
			ed.InsertSpecial(model.RunBreak)
		default:
			ed.Enter()
		}
	case key.NameTab:
		if ctrlTab {
			ed.InsertSpecial(model.RunTab) // a tab character, wherever the caret is
			break
		}
		if d.tableTab(shift) {
			break // in a table: the next or previous cell
		}
		// In a list, Tab at the start of an item changes its level.
		if p := ed.Para(ed.Sel.Caret.Para); ed.ListKind(p) != "" && ed.Sel.Empty() && ed.Sel.Caret.Off == 0 {
			if shift {
				ed.Indent(-1)
			} else {
				ed.Indent(1)
			}
		} else if !shift && d.tabTypes() {
			ed.InsertSpecial(model.RunTab)
		}
	case "A":
		ed.SelectAll()
	case "B":
		ed.ToggleBold()
	case "I":
		ed.ToggleItalic()
	case "U":
		ed.ToggleUnderline()
	case "C":
		d.copy(gtx, false)
	case "X":
		d.copy(gtx, true)
	case "V":
		d.paste(gtx)
	case "Z":
		if shift {
			ed.Redo()
		} else {
			ed.Undo()
		}
	case "Y":
		ed.Redo()
	case "L":
		ed.SetAlign(model.AlignLeft)
	case "E":
		ed.SetAlign(model.AlignCenter)
	case "R":
		ed.SetAlign(model.AlignRight)
	case "J":
		ed.SetAlign(model.AlignJustify)
	case key.NameSpace:
		ed.ClearCharFormatting()
		d.v.skipSpace = true
	case "N":
		d.applyStyle(d.normalID())
	case "1", "2", "3":
		d.applyHeading(int(e.Name[0] - '0'))
	}
	if !keepGoal {
		d.v.hasGoal = false
	}
	d.edited()
	d.setEOL(endEOL)
}

// caretEOL reports whether the caret has end-of-line affinity (see
// docView.eol).
func (d *window) caretEOL() bool {
	v := &d.v
	return v.eol && v.eolEd == d.ed && v.eolVer == d.ed.Version && v.eolAt == d.ed.Sel.Caret
}

// setEOL sets the caret's end-of-line affinity.
func (d *window) setEOL(on bool) {
	d.v.eol, d.v.eolAt, d.v.eolVer, d.v.eolEd = on, d.ed.Sel.Caret, d.ed.Version, d.ed
}

// caret returns where the caret shows.
func (d *window) caret() (wl.Caret, bool) {
	return d.ceng().CaretAtEOL(d.ed.Sel.Caret, d.caretEOL())
}

// verticalMove is Up/Down; it returns the caret's new end-of-line
// affinity.
func (d *window) verticalMove(dir int, extend bool) bool {
	d.relayout()
	ed := d.ed
	c, ok := d.caret()
	if !ok {
		return false
	}
	if !d.v.hasGoal {
		d.v.goalX, d.v.hasGoal = c.X, true
	}
	to, eol, ok := d.ceng().Vertical(ed.Sel.Caret, dir, d.v.goalX, d.caretEOL())
	if !ok {
		if dir < 0 {
			to = model.Pos{}
		} else {
			last := ed.NumParas() - 1
			to = model.Pos{Para: last, Off: ed.Para(last).Len()}
		}
	}
	ed.SetCaret(to, extend)
	return eol
}

// paragraphMove is Ctrl+Up/Down: to the start of this or the previous
// paragraph, or of the next one.
func (d *window) paragraphMove(dir int, extend bool) {
	ed := d.ed
	p := ed.Sel.Caret
	switch {
	case dir < 0 && p.Off > 0:
		p.Off = 0
	case dir < 0:
		p = model.Pos{Para: max(p.Para-1, 0)}
	case p.Para+1 < ed.NumParas():
		p = model.Pos{Para: p.Para + 1}
	default:
		p.Off = ed.Para(p.Para).Len()
	}
	ed.SetCaret(p, extend)
}

// pageMove is PageUp/PageDown: scroll a screen and move the caret by the
// same distance.
func (d *window) pageMove(down bool, extend bool) {
	d.relayout()
	v := &d.v
	c, ok := d.caret()
	if !ok || v.scale == 0 {
		return
	}
	viewH := float64(v.size.Y) / v.scale
	dy := viewH * 0.9
	if !down {
		dy = -dy
	}
	if !v.hasGoal {
		v.goalX, v.hasGoal = c.X, true
	}
	y := d.ceng().Pages[c.Page].Top + c.Y + c.H/2 + dy
	v.scrollY += dy
	to := d.ceng().HitView(v.goalX+d.ceng().Pages[c.Page].X, min(max(y, 0), d.eng.Height)) // goalX is page-local; HitView takes view x
	d.ed.SetCaret(to, extend)
}

// Clipboard.

// copy puts the selection's text on the clipboard, keeping the formatted
// fragment to paste back (pasteData); cut deletes the selection too.
func (d *window) copy(gtx layout.Context, cut bool) {
	if d.ed.Sel.Empty() {
		return
	}
	f := d.ed.Copy()
	d.clip, d.clipText = f, f.Text()
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(d.clipText))})
	if cut {
		d.ed.DeleteSelection()
	}
}

// paste asks for the clipboard; the text arrives in docKeys and is pasted
// by pasteData.
func (d *window) paste(gtx layout.Context) {
	gtx.Execute(clipboard.ReadCmd{Tag: &d.v})
}

// pasteData pastes clipboard text: what WordLite copied keeps its
// formatting, anything else is plain text.
func (d *window) pasteData(s string) {
	norm := func(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }
	if d.pastePlain {
		d.pastePlain = false
		d.ed.PasteText(s)
	} else if d.clip != nil && norm(s) == norm(d.clipText) {
		d.ed.Paste(d.clip)
	} else {
		d.ed.PasteText(s)
	}
	d.edited()
}

// Styles.

// normalID is the ID of the default paragraph style ("Normal" when the
// document has none).
func (d *window) normalID() string {
	if st := d.doc.Styles.Default(model.ParagraphStyle); st != nil {
		return st.ID
	}
	return "Normal"
}

// applyHeading applies Heading n, adding the style if the document lacks
// it.
func (d *window) applyHeading(n int) {
	id := headingID(d.doc, n)
	if d.doc.Styles.Find(id) == nil {
		// Documents without the style get Word's built-in definition.
		for _, st := range model.DefaultStyles().Styles {
			if st.ID == "Heading"+strconv.Itoa(n) {
				c := *st
				c.BasedOn = d.normalID()
				c.Next = d.normalID()
				d.ed.ModifyStyleSheet(func(ss *model.StyleSheet) { ss.Styles = append(ss.Styles, &c) })
				id = c.ID
			}
		}
	}
	d.applyStyle(id)
}

// headingID finds the style for "heading n" by name, as documents may use
// other IDs (localized or renamed).
func headingID(doc *model.Document, n int) string {
	want := "heading " + strconv.Itoa(n)
	for _, st := range doc.Styles.Styles {
		if st.Type == model.ParagraphStyle && strings.EqualFold(st.Name, want) {
			return st.ID
		}
	}
	return "Heading" + strconv.Itoa(n)
}

// applyStyle applies paragraph (or character) style id to the selection.
func (d *window) applyStyle(id string) {
	d.ed.ApplyStyle(id)
	d.edited()
}
