// Spelling in the small text boxes: red wavy underlines under the
// misspelled words of a Gio editor, and their corrections on right-click.
// WordLite's page has its own (word/ui/proof.go); this serves the boxes
// made of a widget.Editor: comments, notes, alternative text, a cell
// being edited.

package gui

import (
	"image"
	"log"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"officelite/common/colors"
	"officelite/common/limits"
	"officelite/common/proof"
)

// SpellColor is the red of a spelling underline, Word's.
var SpellColor = colors.RGB(0xE81123)

// SpellField checks the spelling of one editor's text. Keep one beside
// each editor and call Layout right after the editor's own, every frame.
type SpellField struct {
	text    string        // the text the issues were found in
	gen     int           // proof.Shared's generation then
	checked bool          // issues are for text and gen
	issues  []proof.Issue // in characters of the text
	regions []widget.Region
	menu    ContextMenu
	acts    []func()
}

// Layout draws the underlines of ed's misspelled words and, after a
// right-click on one, its menu: up to limits.SpellMenuSuggestions
// corrections, Ignore All and Add to Dictionary. Call it after ed's own
// Layout, at the same origin, with the size ed was given. With on false
// (a formula, a box that should not be checked just now) it does nothing.
// The word the caret is at the end of is not underlined: it may still be
// being typed.
func (s *SpellField) Layout(gtx layout.Context, th *Theme, ed *widget.Editor, size image.Point, on bool) {
	c, gen := proof.Shared()
	if c == nil || !on {
		s.Reset()
		return
	}
	if text := ed.Text(); !s.checked || text != s.text || gen != s.gen {
		s.text, s.gen, s.checked = text, gen, true
		s.issues = c.Check(text)
	}

	// A right-click on a misspelled word opens its menu. The press also
	// reaches the editor underneath.
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonSecondary) {
			at := image.Pt(int(e.Position.X), int(e.Position.Y))
			for _, is := range s.issues {
				for _, r := range ed.Regions(is.Start, is.End, s.regions[:0]) {
					if at.In(r.Bounds) {
						s.open(c, ed, is, at)
					}
				}
			}
		}
	}
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, s)
	pass.Pop()
	area.Pop()

	start, end := ed.Selection()
	amp := max(gtx.Dp(1), 1)
	for _, is := range s.issues {
		if start == end && end == is.End && gtx.Focused(ed) {
			continue
		}
		s.regions = ed.Regions(is.Start, is.End, s.regions[:0])
		for _, r := range s.regions {
			y := r.Bounds.Max.Y - r.Baseline + 2*amp
			WavyLine(gtx.Ops, r.Bounds.Min.X, r.Bounds.Max.X, y, amp, amp, SpellColor)
		}
	}

	// The menu draws above everything; with no area given it opens down
	// and right of the pointer.
	g := gtx
	g.Constraints = layout.Constraints{}
	if i := s.menu.Layout(g, th); i >= 0 && i < len(s.acts) && s.acts[i] != nil {
		s.acts[i]()
	}
}

// Reset forgets what was found and closes the menu: for an editor that
// is not shown or not checked just now.
func (s *SpellField) Reset() {
	s.menu.Close()
	s.issues, s.checked = nil, false
}

// open shows the menu for one misspelled word at pos.
func (s *SpellField) open(c *proof.Checker, ed *widget.Editor, is proof.Issue, pos image.Point) {
	var items []MenuItem
	s.acts = s.acts[:0]
	add := func(it MenuItem, f func()) {
		items = append(items, it)
		s.acts = append(s.acts, f)
	}
	suggestions := c.Suggest(is.Word)
	if len(suggestions) > limits.SpellMenuSuggestions {
		suggestions = suggestions[:limits.SpellMenuSuggestions]
	}
	text := s.text
	for _, sug := range suggestions {
		add(MenuItem{Label: sug, Tip: "Change " + is.Word + " to this spelling."}, func() {
			// The menu does not take the keyboard: only if the text
			// is still what was checked.
			if ed.Text() != text {
				return
			}
			ed.SetCaret(is.Start, is.End)
			ed.Insert(sug)
		})
	}
	if len(suggestions) == 0 {
		add(MenuItem{Label: "(No Spelling Suggestions)", Disabled: true}, nil)
	}
	add(MenuItem{Separator: true}, nil)
	add(MenuItem{Label: "Ignore All", Tip: "Stop marking " + is.Word + " until OfficeLite is closed."},
		func() { proof.IgnoreAllShared(is.Word) })
	add(MenuItem{Label: "Add to Dictionary", Tip: "Accept " + is.Word + " as correct from now on, in every document."},
		func() {
			proof.Async(func() {
				if err := proof.AddToDictionary(is.Word); err != nil {
					log.Printf("save the dictionary: %v", err)
				}
			})
		})
	s.menu.Open(pos, items)
}

// Issues returns the misspelled words found at the last Layout, and
// MenuOpen whether a word's menu is showing: for tests.
func (s *SpellField) Issues() []proof.Issue { return s.issues }
func (s *SpellField) MenuOpen() bool        { return s.menu.IsOpen() }
