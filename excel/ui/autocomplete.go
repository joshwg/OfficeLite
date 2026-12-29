// AutoComplete, much as in Excel: while an entry is typed, if what is typed
// starts exactly one of the other text entries in the column's block of
// filled cells, the rest of that entry appears, selected. Typing on
// replaces it, Backspace or Delete removes it, and Enter (or Tab, or an
// arrow in Enter mode) takes it, with the capitals of the entry it came
// from.
//
// It follows "Show text predictions" on the settings page, with WordLite's grey
// predictions. Those are not offered here: a cell's entry is taken whole
// by Enter, and a guess at the next word should not go in unasked.

package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/widget"

	"officelite/common/proof"
	"officelite/excel"
	"officelite/excel/model"
)

// autoComplete is the state of AutoComplete for the entry being edited.
type autoComplete struct {
	typed string // the entry as the user typed it, when last looked at
	full  string // the entry offered for it, or ""
}

// autoCompleteEntry returns the one text entry of the column's block
// around row that starts with typed (letters' case aside), or "" if
// there is none or more than one. It may be typed itself in other
// capitals: the entry is then stored as that one is written.
func autoCompleteEntry(sh *model.Sheet, row, col int, typed string) string {
	// Not for what is, or may yet become, a formula or a number.
	if typed == "" || strings.ContainsAny(typed, "\n") || strings.ContainsAny(typed[:1], "=+-@") || isFormulaEntry(typed) || looksNumeric(typed) {
		return ""
	}
	found := ""
	scan := func(from, step int) bool {
		for r, n := from, 0; r >= 0 && r < excel.MaxRows && n < excel.UIAutoCompleteRows; r, n = r+step, n+1 {
			cell := sh.Get(r, col)
			if cell.IsBlank() {
				return true // the block ends at an empty cell
			}
			if cell.Kind != model.KindText || cell.Formula != "" || len(cell.Text) < len(typed) ||
				!strings.EqualFold(cell.Text[:len(typed)], typed) {
				continue
			}
			// The rest must start at a letter of its own: not inside a
			// character, nor at an accent or vowel sign that belongs to
			// the last letter typed (the editor selects and deletes
			// those with their letter).
			if rest := cell.Text[len(typed):]; rest != "" {
				if r, _ := utf8.DecodeRuneInString(rest); r == utf8.RuneError || unicode.Is(unicode.M, r) {
					continue
				}
			}
			if found != "" && !strings.EqualFold(found, cell.Text) {
				return false // two entries start so: Excel offers neither
			}
			if found == "" {
				found = cell.Text
			}
		}
		return true
	}
	if !scan(row-1, -1) || !scan(row+1, 1) {
		return ""
	}
	return found
}

// autoCompleteTyped looks at the entry after the editor e took this
// frame's typing, and puts in the rest of a matching entry, selected. was
// is the entry before the typing.
func (a *App) autoCompleteTyped(gtx layout.Context, e *widget.Editor, was string) {
	ed := &a.ed
	text := e.Text()
	start, end := e.Selection()
	n := utf8.RuneCountInString(text)
	// The entry before this typing was what the user had typed: an offer
	// still standing then was no part of it.
	if ed.auto.full != "" && strings.EqualFold(was, ed.auto.full) {
		was = ed.auto.typed
	}
	// Only for text that grew at its end by typing: not after a deletion,
	// a paste in the middle or a move of the caret.
	grew := len(text) > len(was) && strings.HasPrefix(text, was) && start == n && end == n
	ed.auto = autoComplete{typed: text}
	if !grew || !proof.CurrentSettings().Predict || ed.sheet != a.active {
		return
	}
	full := autoCompleteEntry(a.state().view.Sheet, ed.row, ed.col, text)
	if full == "" {
		return
	}
	ed.auto.full = full
	if len(full) == len(text) {
		return // nothing to add: only its capitals, when it is stored
	}
	e.SetText(text + full[len(text):])
	e.SetCaret(utf8.RuneCountInString(full), n) // the rest selected, the caret at its end
	syncIME(gtx, e)
}

// autoCompleteBegun does the same for an entry begun by typing over a
// cell: its first character did not go through an editor.
func (a *App) autoCompleteBegun(text string) {
	ed := &a.ed
	ed.auto = autoComplete{typed: text}
	if !proof.CurrentSettings().Predict {
		return
	}
	full := autoCompleteEntry(a.state().view.Sheet, ed.row, ed.col, text)
	if full == "" {
		return
	}
	ed.auto.full = full
	if len(full) == len(text) {
		return
	}
	whole := text + full[len(text):]
	for _, e := range []*widget.Editor{&ed.cell, &ed.bar} {
		e.SetText(whole)
		e.SetCaret(utf8.RuneCountInString(whole), utf8.RuneCountInString(text))
	}
}

// autoCompleteDrop takes a standing offer out of the cell editor,
// leaving what was typed: for text that arrives some other way than
// through the editor.
func (a *App) autoCompleteDrop() {
	ed := &a.ed
	if ed.auto.full != "" && len(ed.auto.full) > len(ed.auto.typed) && strings.EqualFold(ed.cell.Text(), ed.auto.full) {
		ed.cell.SetText(ed.auto.typed)
	}
	ed.auto = autoComplete{typed: ed.cell.Text()}
}

// autoCompleted returns the entry to store for text: the entry it was
// completed to, in that entry's capitals, if the offer is still there.
func (a *App) autoCompleted(text string) string {
	if full := a.ed.auto.full; full != "" && strings.EqualFold(text, full) {
		return full
	}
	return text
}
