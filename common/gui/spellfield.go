// Spelling in the small text boxes: red wavy underlines under the
// misspelled words of a Gio editor, and their corrections on right-click.
// WordLite's page has its own (word/ui/proof.go); this serves the boxes
// made of a widget.Editor: comments, notes, alternative text, a cell
// being edited.
//
// Each box has a SpellField beside its editor, which finds and underlines
// the words. The menu belongs to the window (Theme.Spell, a SpellMenu):
// only the window knows where the pointer is on it and how much room
// there is, and its Esc handling has to close the menu before anything
// else. A window calls Theme.Spell.Layout last in its layout, and
// Theme.Spell.Close first when Esc is pressed.

package gui

import (
	"image"
	"log"
	"strings"
	"unicode"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"officelite/common/colors"
	"officelite/common/limits"
	"officelite/common/proof"
)

// SpellColor is the red of a spelling underline and GrammarColor the
// blue of a grammar one, Word's.
var (
	SpellColor   = colors.RGB(0xE81123)
	GrammarColor = colors.RGB(0x2B6CD4)
)

// SpellField checks the spelling of one editor's text. Keep one beside
// each editor and call Layout right after the editor's own, every frame.
type SpellField struct {
	// Before, when set, runs before a correction replaces a word: a
	// window with two editors showing one text (ExcelLite's cell and
	// formula bar) makes this one the editor being typed in.
	Before func()
	// Caret, when set, gives the position of the caret in the text and
	// whether there is one, in place of the editor's own: for an editor
	// that mirrors the one being typed in.
	Caret func() (int, bool)

	text    string        // the text the issues were found in
	gen     int           // proof.Shared's generation then
	checked bool          // issues are for text and gen
	issues  []proof.Issue // in characters of the text
	regions []widget.Region
	marked  int        // words underlined at the last Layout
	host    *SpellMenu // the window's menu, once this field has used it
}

// Layout draws the underlines of ed's misspelled words and, after a
// right-click on one, asks the window's menu (th.Spell) for its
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
	s.host = &th.Spell
	s.host.seen(s)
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
						s.open(c, ed, is)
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

	caret, typing := -1, false
	if s.Caret != nil {
		caret, typing = s.Caret()
	} else if start, end := ed.Selection(); start == end && gtx.Focused(ed) {
		caret, typing = end, true
	}
	amp := max(gtx.Dp(1), 1)
	s.marked = 0
	var runes []rune
	for _, is := range s.issues {
		if typing && caret == is.End {
			continue
		}
		// Nor a grammar mistake just before the word being typed, which
		// it may hang on: "an ho", on the way to "an hour".
		if typing && is.Kind == proof.Grammar && caret > is.End {
			if runes == nil {
				runes = []rune(s.text)
			}
			k := is.End
			for k < len(runes) && runes[k] == ' ' {
				k++
			}
			for k < len(runes) && (unicode.IsLetter(runes[k]) || unicode.IsDigit(runes[k]) || runes[k] == '\'' || runes[k] == '’') {
				k++
			}
			if caret <= k {
				continue
			}
		}
		s.marked++
		s.regions = ed.Regions(is.Start, is.End, s.regions[:0])
		for _, r := range s.regions {
			y := r.Bounds.Max.Y - r.Baseline + 2*amp
			if is.Kind == proof.Grammar {
				// Both lines inside the line's box, which clips them.
				top := min(y-amp, r.Bounds.Max.Y-3*amp)
				DoubleLine(gtx.Ops, r.Bounds.Min.X, r.Bounds.Max.X, top, amp, GrammarColor)
				continue
			}
			WavyLine(gtx.Ops, r.Bounds.Min.X, r.Bounds.Max.X, y, amp, amp, SpellColor)
		}
	}
}

// Reset forgets what was found and closes the field's menu: for an
// editor that is not shown or not checked just now.
func (s *SpellField) Reset() {
	if s.host != nil && s.host.owner == s {
		s.host.Close()
	}
	s.issues, s.checked, s.marked = nil, false, 0
}

// open asks the window's menu to show the commands for one misspelled
// word where the pointer is.
func (s *SpellField) open(c *proof.Checker, ed *widget.Editor, is proof.Issue) {
	var items []MenuItem
	var acts []func()
	add := func(it MenuItem, f func()) {
		items = append(items, it)
		acts = append(acts, f)
	}
	text := s.text
	replace := func(to string) func() {
		return func() {
			// The menu does not take the keyboard: only if the text
			// is still what was checked.
			if ed.Text() != text {
				return
			}
			if s.Before != nil {
				s.Before()
			}
			ed.SetCaret(is.Start, is.End)
			ed.Insert(to)
		}
	}
	if is.Kind == proof.Grammar {
		// What is wrong, then what to put there.
		add(MenuItem{Label: is.Title, Disabled: true, Tip: is.Message}, nil)
		for _, fix := range is.Suggestions {
			label := fix
			if strings.TrimSpace(fix) != fix || fix == "" {
				label = "\"" + fix + "\""
			}
			add(MenuItem{Label: label, Tip: is.Message}, replace(fix))
		}
		add(MenuItem{Separator: true}, nil)
		add(MenuItem{Label: "Don't Check This Rule", Tip: "Stop marking this kind of mistake (" + is.Title + "). " + SettingsPlace() + " turns it back on."},
			func() {
				proof.SetRuleOff(is.Rule, true)
				proof.Async(func() {
					if err := proof.SaveSettings(); err != nil {
						log.Printf("save Proofing settings: %v", err)
					}
				})
			})
		s.host.want = &spellRequest{s, items, acts}
		return
	}
	suggestions := c.Suggest(is.Word)
	if len(suggestions) > limits.SpellMenuSuggestions {
		suggestions = suggestions[:limits.SpellMenuSuggestions]
	}
	for _, sug := range suggestions {
		add(MenuItem{Label: sug, Tip: "Change " + is.Word + " to this spelling."}, replace(sug))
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
	s.host.want = &spellRequest{s, items, acts}
}

// Issues returns the misspelled words found at the last Layout, Marked
// how many of them were underlined, and MenuOpen whether this field's
// menu is showing: for tests.
func (s *SpellField) Issues() []proof.Issue { return s.issues }
func (s *SpellField) Marked() int           { return s.marked }
func (s *SpellField) MenuOpen() bool {
	return s.host != nil && s.host.owner == s && s.host.menu.IsOpen()
}

// SpellMenu is a window's menu of spelling corrections, shared by its
// SpellFields (it is Theme.Spell). The window calls Layout last in its
// own layout, with the whole window as the area, and Close first when
// Esc is pressed.
type SpellMenu struct {
	menu  ContextMenu
	acts  []func()
	owner *SpellField   // the field the menu is for
	alive bool          // owner was laid out this frame
	want  *spellRequest // a field's right-click of this frame
	press image.Point   // the last right-click in the window
	tag   int
}

// spellRequest is the menu a field wants opened.
type spellRequest struct {
	owner *SpellField
	items []MenuItem
	acts  []func()
}

// seen notes that field s was laid out this frame.
func (m *SpellMenu) seen(s *SpellField) {
	if m.owner == s {
		m.alive = true
	}
}

// IsOpen reports whether the menu is showing.
func (m *SpellMenu) IsOpen() bool { return m.menu.IsOpen() }

// Close hides the menu and reports whether it was showing: a window's
// Esc handling calls it first, and does nothing else when it says true.
func (m *SpellMenu) Close() bool {
	open := m.menu.IsOpen()
	m.menu.Close()
	m.owner, m.acts = nil, nil
	return open
}

// Layout draws the open menu, inside the area gtx gives it, and runs the
// command chosen. It also opens the menu a field asked for during this
// frame, where the pointer was pressed, and closes one whose box is no
// longer shown.
func (m *SpellMenu) Layout(gtx layout.Context, th *Theme) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &m.tag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonSecondary) {
			m.press = image.Pt(int(e.Position.X), int(e.Position.Y))
		}
	}
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &m.tag)
	pass.Pop()
	area.Pop()

	opened := m.want
	if opened != nil {
		m.owner, m.acts, m.alive, m.want = opened.owner, opened.acts, true, nil
		m.menu.Open(m.press, opened.items)
	}
	if m.menu.IsOpen() && !m.alive {
		m.Close() // its box went away
	}
	m.alive = false
	i := m.menu.Layout(gtx, th)
	if opened != nil && !m.menu.IsOpen() && i < 0 {
		// The press that asked for this menu also closed the one that
		// was open: show the new one.
		m.menu.Open(m.press, opened.items)
		i = m.menu.Layout(gtx, th)
	}
	if i >= 0 && i < len(m.acts) && m.acts[i] != nil {
		act := m.acts[i]
		m.Close()
		act()
	}
}

// ClickItem clicks item i of the open menu, as the pointer would: for
// tests.
func (m *SpellMenu) ClickItem(i int) { m.menu.btns[i].Click() }
