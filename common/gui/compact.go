// Small windows: a phone, or a tablet with its on-screen keyboard up. The
// ribbon folds away until a tab is tapped (RibbonFold), the title bar
// gives way when there is little height, and the keyboard's inset is taken
// off the window (FrameContext) so the document isn't laid out under it.

package gui

import (
	"image"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"

	"officelite/common/limits"
)

// FrameContext is app.NewContext for e, less the bottom inset — in the
// browser, the part of the page the on-screen keyboard covers.
func FrameContext(ops *op.Ops, e app.FrameEvent) layout.Context {
	gtx := app.NewContext(ops, e)
	if b := gtx.Dp(e.Insets.Bottom); b > 0 && b < gtx.Constraints.Max.Y {
		gtx.Constraints.Max.Y -= b
		gtx.Constraints.Min.Y = min(gtx.Constraints.Min.Y, gtx.Constraints.Max.Y)
	}
	return gtx
}

// RibbonFold is whether a window's ribbon shows. In a window narrower than
// limits.CompactWidthDp or shorter than limits.CompactHeightDp the ribbon
// folds away, leaving the tabs: tapping a tab shows its ribbon, tapping
// it again (or the document) folds it. Larger windows always show it.
type RibbonFold struct {
	compact bool
	open    bool
	height  int // the window's height, pixels
	titleAt int // the height under which the title bar is left out
}

// Update takes the window's size; call it at the start of each frame with
// the whole window's gtx.
func (f *RibbonFold) Update(gtx layout.Context) {
	size := gtx.Constraints.Max
	f.compact = size.X < gtx.Dp(limits.CompactWidthDp) || size.Y < gtx.Dp(limits.CompactHeightDp)
	if !f.compact {
		f.open = false
	}
	f.height, f.titleAt = size.Y, gtx.Dp(limits.NoTitleHeightDp)
}

// Compact reports whether the window is small.
func (f *RibbonFold) Compact() bool { return f.compact }

// Shown reports whether the ribbon shows.
func (f *RibbonFold) Shown() bool { return !f.compact || f.open }

// Tab handles a click on a ribbon tab's header; current tells whether the
// tab was already the chosen one. In a small window that shows the ribbon,
// or folds it when it was showing that tab.
func (f *RibbonFold) Tab(current bool) {
	if f.compact {
		f.open = !(current && f.open)
	}
}

// Close folds the ribbon (in a small window).
func (f *RibbonFold) Close() { f.open = false }

// Layout lays out ribbon when it shows. Folded, the ribbon still runs —
// its keyboard shortcuts keep working — but draws nothing and takes no
// room.
func (f *RibbonFold) Layout(gtx layout.Context, ribbon layout.Widget) layout.Dimensions {
	if f.Shown() {
		return ribbon(gtx)
	}
	return Hidden(gtx, ribbon)
}

// TitleShown reports whether the window is tall enough for the title bar.
func (f *RibbonFold) TitleShown() bool { return f.height >= f.titleAt }

// Title lays out the title bar when TitleShown; otherwise it runs it
// without drawing, like a folded ribbon.
func (f *RibbonFold) Title(gtx layout.Context, title layout.Widget) layout.Dimensions {
	if f.TitleShown() {
		return title(gtx)
	}
	return Hidden(gtx, title)
}

// Hidden runs w — its input handling and shortcuts — but throws away what
// it draws, and takes no room.
func Hidden(gtx layout.Context, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	w(gtx)
	m.Stop()
	return layout.Dimensions{Size: image.Point{X: gtx.Constraints.Min.X}}
}
