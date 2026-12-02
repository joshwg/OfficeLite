// Pictures in the grid: inserting one from a file (Insert > Picture…),
// selecting, moving and sizing it (the chart drag, chart.go, which keeps
// a picture's proportions on a corner), nudging it with the arrow keys,
// deleting, copying and pasting it, its right-click menu (reset size,
// bring to front, send to back) and its cursors. Pictures are drawn under
// the charts, so a press goes to a chart first.

package ui

import (
	"errors"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/x/explorer"

	"officelite/common/gui"
	"officelite/common/picture"
	"officelite/excel/model"
	"officelite/excel/render"
)

// pictureFit is the share of the visible grid a newly inserted picture
// may fill at most; a larger one is scaled down, keeping its proportions.
const pictureFit = 0.9

// selPicture is the selected picture and its index on the active sheet,
// or nil. A selection the workbook no longer has (after an undo) moves to
// the picture of the same name, or is dropped.
func (a *App) selPicture() (*model.Picture, int) {
	v := &a.state().view
	p := v.SelPicture
	if p == nil {
		return nil, -1
	}
	sh := a.wb.Sheets[a.active]
	if i := slices.Index(sh.Pictures, p); i >= 0 {
		return p, i
	}
	// Undo and redo put back copies: the picture of the same name stays
	// selected.
	if i := slices.IndexFunc(sh.Pictures, func(o *model.Picture) bool { return p.Name != "" && o.Name == p.Name }); i >= 0 {
		v.SelPicture = sh.Pictures[i]
		return sh.Pictures[i], i
	}
	v.SelPicture = nil
	return nil, -1
}

// selectPicture selects picture idx of the active sheet (none when idx is
// out of range), dropping a selected chart.
func (a *App) selectPicture(idx int) {
	v := &a.state().view
	v.SelPicture = nil
	if sh := a.wb.Sheets[a.active]; idx >= 0 && idx < len(sh.Pictures) {
		v.SelPicture = sh.Pictures[idx]
		v.SelChart, v.SelElem = nil, render.ChartElem{}
	}
}

// pictureHandleAt is the sizing handle of picture p under a point, or -1.
func (a *App) pictureHandleAt(v *render.View, p *model.Picture, pos f32.Point) int {
	rc, ok := v.PictureRect(p)
	if !ok {
		return -1
	}
	r := max(int(math.Round(6*v.Scale())), 5)
	pt := pos.Round()
	for i, h := range render.ChartHandles(rc) {
		if pt.X >= h.X-r && pt.X <= h.X+r && pt.Y >= h.Y-r && pt.Y <= h.Y+r {
			return i
		}
	}
	return -1
}

// pictureHandlePress starts sizing the selected picture when a press is
// on one of its handles; it reports whether it was.
func (a *App) pictureHandlePress(v *render.View, pos f32.Point) bool {
	p, idx := a.selPicture()
	if p == nil {
		return false
	}
	h := a.pictureHandleAt(v, p, pos)
	if h < 0 {
		return false
	}
	a.startPictureDrag(v, p, idx, h, pos)
	return true
}

// picturePress selects the picture under a press (no chart is over it)
// and starts moving it; a press elsewhere drops the picture selection. It
// reports whether the press was on a picture.
func (a *App) picturePress(v *render.View, pos f32.Point) bool {
	p, idx := v.PictureAt(pos.X, pos.Y)
	if p == nil {
		v.SelPicture = nil
		return false
	}
	a.selectPicture(idx)
	a.startPictureDrag(v, p, idx, -1, pos)
	return true
}

// startPictureDrag starts moving picture idx (handle -1) or sizing it by
// a handle, from the press at pos.
func (a *App) startPictureDrag(v *render.View, p *model.Picture, idx, handle int, pos f32.Point) {
	x0, y0, x1, y1 := render.PictureBox(p, v.Geo)
	box := [4]float64{x0, y0, x1, y1}
	a.ch.drag = &chartDrag{pic: p, idx: idx, handle: handle, start: pos, box: box, cur: box}
}

// placePicture moves or sizes picture idx of the active sheet to a box
// (unzoomed sheet pixels), as one undo step.
func (a *App) placePicture(idx int, box [4]float64) {
	if !a.readyToChange() {
		return
	}
	v := &a.state().view
	if idx < 0 || idx >= len(v.Sheet.Pictures) {
		return
	}
	p := v.Sheet.Pictures[idx]
	an := render.ChartAnchor(p.Anchor, v.Geo, box[0], box[1], box[2], box[3])
	a.changed(a.book.MovePicture(a.active, idx, an))
	a.selectPicture(idx)
}

// nudgePicture moves the selected picture dx, dy pixels (arrow keys).
func (a *App) nudgePicture(dx, dy float64) {
	p, idx := a.selPicture()
	if p == nil {
		return
	}
	x0, y0, x1, y1 := render.PictureBox(p, a.state().view.Geo)
	dx, dy = max(dx, -x0), max(dy, -y0)
	a.placePicture(idx, [4]float64{x0 + dx, y0 + dy, x1 + dx, y1 + dy})
}

// deleteSelectedPicture deletes the selected picture (Delete); it reports
// whether one was selected.
func (a *App) deleteSelectedPicture() bool {
	_, idx := a.selPicture()
	if idx < 0 {
		return false
	}
	if !a.readyToChange() {
		return true
	}
	a.state().view.SelPicture = nil
	a.changed(a.book.DeletePicture(a.active, idx))
	return true
}

// pictureKey handles a key pressed while a picture is selected: arrows
// nudge it (finer with Ctrl), Delete deletes it, Escape drops the
// selection. It reports whether the key was the picture's.
func (a *App) pictureKey(e key.Event) bool {
	if p, _ := a.selPicture(); p == nil {
		return false
	}
	step := 1.0
	if e.Modifiers.Contain(key.ModShortcut) {
		step = 0.25 // finer, as Excel's Ctrl+arrow
	}
	switch e.Name {
	case key.NameLeftArrow:
		a.nudgePicture(-step, 0)
	case key.NameRightArrow:
		a.nudgePicture(step, 0)
	case key.NameUpArrow:
		a.nudgePicture(0, -step)
	case key.NameDownArrow:
		a.nudgePicture(0, step)
	case key.NameDeleteForward, key.NameDeleteBackward:
		a.deleteSelectedPicture()
	case key.NameEscape:
		a.state().view.SelPicture = nil
	default:
		return false
	}
	return true
}

// --- the clipboard ---

// copyPicture copies (or cuts) the selected picture; it reports whether
// one was selected. Other programs get its name as text: the picture
// itself pastes only here.
func (a *App) copyPicture(gtx layout.Context, cut bool) bool {
	p, _ := a.selPicture()
	if p == nil {
		return false
	}
	x0, y0, x1, y1 := render.PictureBox(p, a.state().view.Geo)
	clip := p.Clone()
	a.ch.picClip, a.ch.picClipW, a.ch.picClipH = clip, x1-x0, y1-y0
	a.ch.picClipText = gui.OrNone(p.Name, "Picture")
	a.clip, a.ch.clip = nil, nil
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(a.ch.picClipText))})
	if cut {
		a.deleteSelectedPicture()
		a.ch.picClip = clip // the deletion was a change, which ends copy mode
	}
	return true
}

// pastePicture pastes a copied picture when text is what was put on the
// clipboard with it: offset from the selected picture, or at the active
// cell. It reports whether there was a picture to paste.
func (a *App) pastePicture(text string) bool {
	if a.ch.picClip == nil || strings.TrimSpace(text) != a.ch.picClipText {
		return false
	}
	if a.onChartSheet() || !a.readyToChange() {
		return true
	}
	v := &a.state().view
	var x0, y0 float64
	if p, _ := a.selPicture(); p != nil {
		px, py, _, _ := render.PictureBox(p, v.Geo)
		x0, y0 = px+20, py+20
	} else {
		at := activeCell(v)
		x0, y0 = v.Geo.Cols.Start(at.Col), v.Geo.Rows.Start(at.Row)
	}
	p := a.ch.picClip.Clone()
	p.Name = ""
	p.Anchor = render.ChartAnchor(p.Anchor, v.Geo, x0, y0, x0+a.ch.picClipW, y0+a.ch.picClipH)
	i, res := a.book.AddPicture(a.active, p)
	clip := a.ch.picClip
	a.changed(res)
	a.ch.picClip = clip // paste keeps the copy
	a.selectPicture(i)
	return true
}

// --- the right-click menu ---

// pictureContextMenu selects picture idx and opens its right-click menu
// at pos.
func (a *App) pictureContextMenu(v *render.View, idx int, pos f32.Point) {
	a.finishTitleEdit(true)
	a.grid.focusPending = true
	a.selectPicture(idx)
	openCtx(&a.cm.grid, &a.cm.gridActs, pos.Round(), a.pictureMenu())
}

// pictureMenu is the right-click menu of the selected picture.
func (a *App) pictureMenu() []ctxItem {
	p, idx := a.selPicture()
	if p == nil {
		return nil
	}
	last := len(a.wb.Sheets[a.active].Pictures) - 1
	_, _, natural := p.Image.NaturalSize()
	return []ctxItem{
		{"Cut", "Ctrl+X", "Move the picture to the Clipboard.", false, func() { a.copyPicture(a.gtx, true) }},
		{"Copy", "Ctrl+C", "Copy the picture to the Clipboard.", false, func() { a.copyPicture(a.gtx, false) }},
		{"Paste", "Ctrl+V", "Paste the copied picture.", a.ch.picClip == nil, func() { a.pastePicture(a.ch.picClipText) }},
		ctxSep,
		{"Reset Picture Size", "", "Show the picture at its original size.", !natural, a.resetPictureSize},
		{"Bring to Front", "", "Put the picture in front of the other pictures.", idx == last, func() { a.reorderPicture(last) }},
		{"Send to Back", "", "Put the picture behind the other pictures.", idx == 0, func() { a.reorderPicture(0) }},
		ctxSep,
		{"Delete", "Delete", "Delete the picture.", false, func() { a.deleteSelectedPicture() }},
	}
}

// resetPictureSize gives the selected picture its natural size (96 dpi),
// keeping its top-left corner, and takes off its crop.
func (a *App) resetPictureSize() {
	p, idx := a.selPicture()
	if p == nil || !a.readyToChange() {
		return
	}
	w, h, ok := p.Image.NaturalSize()
	if !ok {
		return
	}
	v := &a.state().view
	x0, y0, _, _ := render.PictureBox(p, v.Geo)
	n := p.Clone()
	n.Look.Crop = [4]float64{}
	n.Anchor = render.ChartAnchor(p.Anchor, v.Geo, x0, y0, x0+w/picture.PtPerPx, y0+h/picture.PtPerPx)
	a.changed(a.book.SetPicture(a.active, idx, n))
	a.selectPicture(idx)
}

// reorderPicture moves the selected picture to position to among the
// sheet's pictures (0 is the back), as one undo step.
func (a *App) reorderPicture(to int) {
	p, idx := a.selPicture()
	if p == nil || idx == to || !a.readyToChange() {
		return
	}
	a.changed(a.book.ReorderPicture(a.active, idx, to))
	a.selectPicture(to)
}

// --- cursors ---

// pictureCursors shows the arrow over pictures, which aren't cells, the
// move cursor over the selected one and the sizing cursors over its
// handles. The charts' cursors, added after, win where a chart is over a
// picture.
func (a *App) pictureCursors(gtx layout.Context, v *render.View) {
	for _, p := range v.Sheet.Pictures {
		if rc, ok := v.PictureRect(p); ok {
			st := clip.Rect(rc).Push(gtx.Ops)
			if p == v.SelPicture {
				pointer.CursorAllScroll.Add(gtx.Ops)
			} else {
				pointer.CursorDefault.Add(gtx.Ops)
			}
			st.Pop()
		}
	}
	p, _ := a.selPicture()
	if p == nil {
		return
	}
	rc, ok := v.PictureRect(p)
	if !ok {
		return
	}
	r := max(int(math.Round(6*v.Scale())), 5)
	for i, h := range render.ChartHandles(rc) {
		st := clip.Rect(image.Rect(h.X-r, h.Y-r, h.X+r+1, h.Y+r+1)).Push(gtx.Ops)
		handleCursors[i].Add(gtx.Ops)
		st.Pop()
	}
}

// --- inserting ---

// Insert menu's picture item (after the chart items, chartribbon.go).
const insPicture = insChartSheet + 2

// pictureInsertItems are the Insert menu's picture entries.
func (a *App) pictureInsertItems() []gui.MenuItem {
	return []gui.MenuItem{
		{Separator: true},
		{Label: "Picture…", Disabled: a.ed.active || a.onChartSheet(), Tip: "Insert a picture from a file at the active cell."},
	}
}

// choosePicture asks for an image file and inserts it at the active cell
// (the file dialog runs off the UI goroutine, as WordLite's does).
func (a *App) choosePicture() {
	if a.onChartSheet() || a.ed.active || a.expl == nil {
		return
	}
	go func() {
		var data []byte
		path, err := a.files.Open(gui.ImageFilter, gui.AllFilter)
		switch {
		case err == nil:
			data, err = os.ReadFile(path)
		case errors.Is(err, gui.ErrCancelled):
			return
		default:
			// No native dialog (the browser): the explorer's picker.
			rc, err2 := a.expl.ChooseFile(gui.ImageFilter.Exts...)
			if errors.Is(err2, explorer.ErrUserDecline) {
				return
			}
			err = err2
			if err == nil {
				if f, ok := rc.(*os.File); ok {
					path = f.Name()
				}
				data, err = io.ReadAll(rc)
				if closeErr := rc.Close(); err == nil {
					err = closeErr
				}
			}
		}
		a.calls.Post(func() { a.insertPictureData(path, data, err) })
	}()
}

// insertPictureData inserts a picture file's contents at the active cell
// (on the UI goroutine): at its natural size, scaled down to fit the
// visible grid, moving with its top-left cell but not sizing with the
// cells, as Excel inserts a picture.
func (a *App) insertPictureData(path string, data []byte, err error) {
	if err == nil {
		err = a.insertPicture(path, data)
	}
	if err != nil {
		a.showError(errors.New("Can't insert " + gui.OrNone(filepath.Base(path), "the picture") + ": " + err.Error()))
	}
}

// insertPicture adds the picture in data (from the file named path) at
// the active cell and selects it.
func (a *App) insertPicture(path string, data []byte) error {
	if a.onChartSheet() || !a.readyToChange() {
		return nil
	}
	img, wPt, hPt, err := picture.New(data, path)
	if err != nil {
		return errors.New("not a picture ExcelLite can show (PNG, JPEG, GIF, BMP, TIFF or WebP)")
	}
	v := &a.state().view
	g := v.Geo
	w, h := max(wPt/picture.PtPerPx, 1), max(hPt/picture.PtPerPx, 1)
	left, top := g.Cols.Start(v.LeftCol), g.Rows.Start(v.TopRow)
	maxW := (g.Cols.Start(v.LeftCol+v.VisibleCols()) - left) * pictureFit
	maxH := (g.Rows.Start(v.TopRow+v.VisibleRows()) - top) * pictureFit
	if k := min(maxW/w, maxH/h); k < 1 && k > 0 {
		w, h = w*k, h*k
	}
	at := activeCell(v)
	x0, y0 := g.Cols.Start(at.Col), g.Rows.Start(at.Row)
	p := &model.Picture{Image: img}
	p.Anchor = render.ChartAnchor(model.Anchor{Kind: model.AnchorTwoCell, EditAs: "oneCell"}, g, x0, y0, x0+w, y0+h)
	i, res := a.book.AddPicture(a.active, p)
	a.changed(res)
	a.selectPicture(i)
	a.grid.focusPending = true
	return nil
}
