// The title bar's document name, which a click turns into an editor for a
// document that has never been saved, so that Book1 can become
// MyFavoriteSheet before the first save.

package gui

import (
	"errors"
	"fmt"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"officelite/common/colors"
	"officelite/common/limits"
)

// TitleName is the document name in the title bar. While the caller says
// the document may be renamed (it has never been saved), a click on the
// name puts an editor in its place; Enter, or a click elsewhere, takes
// the new name and Esc puts the old one back.
type TitleName struct {
	click  widget.Clickable
	ed     widget.Editor
	active bool   // the editor is shown
	focus  bool   // the editor asks for the keyboard on its next frame
	err    string // why the name typed can't be taken; "" when it can
}

// Active reports whether the name is being edited. The apps keep the
// keyboard away from the document meanwhile.
func (t *TitleName) Active() bool { return t.active }

// Start shows the editor with name in it, all selected, so that typing
// replaces it.
func (t *TitleName) Start(name string) {
	t.ed.SingleLine, t.ed.Submit = true, true
	t.ed.MaxLen = limits.DocNameMaxLength
	t.ed.SetText(name)
	t.ed.SetCaret(t.ed.Len(), 0)
	t.active, t.focus, t.err = true, true, ""
}

// Cancel closes the editor, keeping the old name.
func (t *TitleName) Cancel() { t.active, t.err = false, "" }

// Finish takes the name typed: it closes the editor and returns the name
// and true, or keeps it open, with the reason shown, when the name breaks
// a rule (CheckDocName). Nothing typed, or the same name, just closes it.
func (t *TitleName) Finish(old string) (string, bool) {
	if !t.active {
		return "", false
	}
	name := strings.TrimSpace(t.ed.Text())
	if name == "" || name == old {
		t.Cancel()
		return "", false
	}
	if err := CheckDocName(name); err != nil {
		t.err = err.Error()
		return "", false
	}
	t.Cancel()
	return name, true
}

// Update handles the frame's clicks and keys for the document named old;
// renamable says whether it may be renamed now. It returns a new name,
// and true, when one has been taken.
func (t *TitleName) Update(gtx layout.Context, old string, renamable bool) (string, bool) {
	if !renamable {
		t.Cancel()
		for t.click.Clicked(gtx) {
		}
		return "", false
	}
	for t.click.Clicked(gtx) {
		if !t.active {
			t.Start(old)
		}
	}
	if !t.active {
		return "", false
	}
	if t.focus {
		gtx.Execute(key.FocusCmd{Tag: &t.ed})
		t.focus = false
		return "", false
	}
	for {
		ev, ok := t.ed.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			return t.Finish(old)
		case widget.ChangeEvent:
			t.err = ""
		}
	}
	if !gtx.Focused(&t.ed) {
		// A click elsewhere takes the name; one that breaks a rule is
		// dropped, as there is no longer anywhere to fix it.
		name, ok := t.Finish(old)
		t.Cancel()
		return name, ok
	}
	return "", false
}

// Layout draws label, the name with its modified dot and save status, in
// white on the title bar; with renamable, a click on it edits the name,
// and while it is edited the editor takes its place.
func (t *TitleName) Layout(gtx layout.Context, th *Theme, label string, renamable bool) layout.Dimensions {
	if t.active {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.editor(gtx, th) }),
			layout.Rigid(layout.Spacer{Width: 8}.Layout),
			layout.Flexed(1, th.Label(12, t.err, colors.White, font.Normal).Layout),
		)
	}
	l := th.Label(13, label, colors.White, font.Normal)
	if !renamable {
		return l.Layout(gtx)
	}
	return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return t.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			m := op.Record(gtx.Ops)
			d := layout.Inset{Left: 4, Right: 4, Top: 2, Bottom: 2}.Layout(gtx, l.Layout)
			call := m.Stop()
			if t.click.Hovered() {
				FillRect(gtx.Ops, image.Rectangle{Max: d.Size}, titleNameHover)
			}
			call.Add(gtx.Ops)
			area := clip.Rect{Max: d.Size}.Push(gtx.Ops)
			pointer.CursorText.Add(gtx.Ops)
			area.Pop()
			return d
		})
	})
}

// titleNameHover lightens the accent behind a name that a click renames.
var titleNameHover = colors.RGBA(0xFF, 0xFF, 0xFF, 0x33)

// editor draws the name's editor: a field of the window's surface color
// in a white frame.
func (t *TitleName) editor(gtx layout.Context, th *Theme) layout.Dimensions {
	w := gtx.Dp(220)
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	m := op.Record(gtx.Ops)
	d := layout.Inset{Left: 4, Right: 4, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return t.ed.Layout(gtx, th.Shaper, UIFont, unit.Sp(13), Material(gtx.Ops, ChromeText), Material(gtx.Ops, th.AccentTint))
	})
	call := m.Stop()
	FillRect(gtx.Ops, image.Rectangle{Max: d.Size}.Inset(-1), colors.White)
	FillRect(gtx.Ops, image.Rectangle{Max: d.Size}, Surface)
	call.Add(gtx.Ops)
	return d
}

// CheckDocName returns why name can't be a new document's name, or nil.
// The rules are the web server's for the files it keeps (web/names), so
// the first save to the server takes the name as it is: printable ASCII,
// no '/', '\', '*' or other character a file name can't have on Windows,
// not starting with '.' or "~$", at most limits.DocNameMaxLength long.
func CheckDocName(name string) error {
	if len(name) > limits.DocNameMaxLength {
		return fmt.Errorf("Names can be at most %d characters long.", limits.DocNameMaxLength)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < ' ' || c > '~' {
			return errors.New("Names can use only letters, digits, spaces and plain punctuation.")
		}
		if strings.IndexByte(`/\*:?"<>|`, c) >= 0 {
			return errors.New(`Names can't contain / \ * : ? " < > or |.`)
		}
	}
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~$") {
		return errors.New(`Names can't start with "." or "~$".`)
	}
	return nil
}
