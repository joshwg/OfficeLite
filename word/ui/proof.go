// Spelling and grammar as you type: the red wavy underlines under
// misspelled words and the blue double ones under grammar mistakes, and
// their commands at the top of the right-click menu (suggestions, Ignore
// All and Add to Dictionary for a word; the correction and Don't Check
// This Rule for a mistake), as in Word. The checking itself is
// common/proof; its settings are on the settings page and shared by every
// window.
//
// Nothing runs in the background. Checking a paragraph takes about ten
// microseconds, so the paragraphs on screen are checked as they are
// drawn, and each one's result is kept until its text changes.

package ui

import (
	"image"
	"math"
	"slices"
	"strings"
	"unicode"

	"gioui.org/layout"

	"officelite/common/gui"
	"officelite/common/limits"
	"officelite/common/proof"
	"officelite/word"
	wl "officelite/word/layout"
	"officelite/word/model"
)

// spellColor is the underline's red.
var spellColor = gui.SpellColor

// spellRange is one misspelled word or grammar mistake of a paragraph:
// the caret offsets [a, b) and the text there. For a grammar mistake it
// also has the rule's name and title, the message, and the corrections
// (with line feeds between, so that ranges can be compared).
type spellRange struct {
	a, b                        int
	word                        string
	kind                        proof.Kind
	rule, title, message, fixes string
	// next is where the word after the range ends: while that word is
	// being typed, a grammar mistake that may hang on it (an ho, for an
	// hour) is not shown.
	next int
}

// spellPara is what was found in one paragraph, and for which text.
type spellPara struct {
	version int // the editor version the text was last compared at
	text    string
	issues  []spellRange
}

// spellTyping is where the last edit left the caret: a word ending there
// is still being written and is not underlined yet.
type spellTyping struct {
	ed      *model.Editor
	version int       // the editor version the edit was noticed at
	at      model.Pos // the caret then
	on      bool      // the caret has not been seen elsewhere since
}

// spellState is the window's checked paragraphs. They are kept by
// paragraph, so an edit rechecks only the paragraphs it touched; undo
// puts copies in the document, which are simply checked again.
type spellState struct {
	ed    *model.Editor // the story the paragraphs belong to
	gen   int           // proof.Shared's generation they were checked at
	paras map[*model.Paragraph]*spellPara
}

// spellIssues returns the misspelled words of paragraph p of the edited
// story; nil while spelling is off.
func (d *window) spellIssues(p *model.Paragraph) []spellRange {
	c, gen := proof.Shared()
	if c == nil {
		return nil
	}
	st := &d.spell
	if st.ed != d.ed || st.gen != gen || len(st.paras) > word.UISpellCacheParas {
		*st = spellState{ed: d.ed, gen: gen, paras: map[*model.Paragraph]*spellPara{}}
	}
	e := st.paras[p]
	if e != nil && e.version == d.ed.Version {
		return e.issues
	}
	runes, offs := model.ProofText(p)
	text := string(runes)
	if e != nil && e.text == text {
		e.version = d.ed.Version
		return e.issues
	}
	e = &spellPara{version: d.ed.Version, text: text}
	var all []rune // the paragraph's own text, read if a grammar range needs checking
	for _, is := range c.Check(text) {
		a, b := offs[is.Start], offs[is.End-1]+1
		// A word with a tracked deletion inside it is left until the
		// change is accepted or rejected: replacing it would settle
		// the change unasked.
		if b-a != is.End-is.Start && model.HasDeletion(p, a, b) {
			continue
		}
		r := spellRange{a: a, b: b, word: is.Word, kind: is.Kind, rule: is.Rule, title: is.Title, message: is.Message,
			fixes: strings.Join(is.Suggestions, "\n"), next: b}
		if is.Kind == proof.Grammar {
			// A correction replaces the whole range, so the range must
			// be plain text and nothing else: no picture or field, no
			// hidden or unproofed text (blanked to spaces for the
			// checker), no marker in between. Otherwise putting the
			// correction in would delete what the checker never saw.
			if b-a != is.End-is.Start {
				continue
			}
			if all == nil {
				all = []rune(p.Text())
			}
			plain := true
			for k := is.Start; k < is.End; k++ {
				plain = plain && runes[k] != '\ufffc' && all[offs[k]] == runes[k]
			}
			if !plain {
				continue
			}
			// Where the next word ends.
			k := is.End
			for k < len(runes) && runes[k] == ' ' {
				k++
			}
			for k < len(runes) && (unicode.IsLetter(runes[k]) || unicode.IsDigit(runes[k]) || runes[k] == '\'' || runes[k] == '’') {
				k++
			}
			if k > is.End {
				r.next = offs[k-1] + 1
			}
		}
		e.issues = append(e.issues, r)
	}
	st.paras[p] = e
	return e.issues
}

// spellIssueAt returns the misspelled word the caret is in or next to,
// when nothing else is selected: the word a right-click is about.
func (d *window) spellIssueAt() (para int, is spellRange, ok bool) {
	ed := d.ed
	a, b := ed.Sel.Ordered()
	if a.Para != b.Para || a.Para >= ed.NumParas() {
		return 0, spellRange{}, false
	}
	for _, is := range d.spellIssues(ed.Para(a.Para)) {
		// The caret anywhere in the word, or the word itself selected.
		// A grammar range that starts with the space before a mark is
		// not meant by a caret at the end of the word before it.
		if is.a <= a.Off && b.Off <= is.b && (a == b || a.Off == is.a && b.Off == is.b) &&
			!(is.kind == proof.Grammar && a == b && a.Off == is.a && strings.HasPrefix(is.word, " ")) {
			return a.Para, is, true
		}
	}
	return 0, spellRange{}, false
}

// spellShown returns the misspelled words of paragraph para that are
// underlined: all of them but the word being typed, which is not marked
// until the caret leaves it, as in Word.
func (d *window) spellShown(para int) []spellRange {
	ed := d.ed
	// A word is being typed where an edit (typing, Backspace) left the
	// caret, until the caret is seen anywhere else.
	t := &d.spellTyped
	switch c := ed.Sel.Caret; {
	case t.ed != ed || t.version != ed.Version:
		*t = spellTyping{ed: ed, version: ed.Version, at: c, on: t.ed == ed && ed.Sel.Empty()}
	case t.at != c || !ed.Sel.Empty():
		t.on = false
	}
	issues := d.spellIssues(ed.Para(para))
	c := ed.Sel.Caret
	if !t.on || c.Para != para {
		return issues
	}
	// Not the range that ends at the caret, nor a grammar mistake just
	// before the word that is being typed there.
	typing := func(is spellRange) bool {
		return is.b == c.Off || is.kind == proof.Grammar && c.Off > is.b && c.Off <= is.next
	}
	if !slices.ContainsFunc(issues, typing) {
		return issues
	}
	var shown []spellRange
	for _, is := range issues {
		if !typing(is) {
			shown = append(shown, is)
		}
	}
	return shown
}

// drawSpelling underlines the misspelled words on page cpg of eng, which
// lays out the edited story. s is the view's scale.
func (d *window) drawSpelling(gtx layout.Context, eng *wl.Engine, cpg *wl.Page, s float64) {
	if c, _ := proof.Shared(); c == nil || len(cpg.Lines) == 0 {
		return
	}
	ed := d.ed
	if ed.Sel.Caret.Para < ed.NumParas() {
		d.spellShown(ed.Sel.Caret.Para) // notices the caret leaving a typed word, on any page
	}
	px := func(v float64) int { return int(math.Round(v * s)) }
	last := -1
	for i := range cpg.Lines {
		para := cpg.Lines[i].Para
		if para == last || para >= ed.NumParas() {
			continue // the lines of a paragraph follow one another
		}
		last = para
		for _, is := range d.spellShown(para) {
			for _, sp := range eng.TextSpans(cpg, model.Pos{Para: para, Off: is.a}, model.Pos{Para: para, Off: is.b}) {
				size := sp.Size
				if size <= 0 {
					size = word.UISpellDefaultSize
				}
				amp := min(max(px(size*word.UISpellWaveHeight), 1), gtx.Dp(3))
				y := px(sp.Base+size*word.UISpellWaveDrop) + amp
				if is.kind == proof.Grammar {
					gui.DoubleLine(gtx.Ops, px(sp.X0), px(sp.X1), y-amp, max(amp/2, 1), gui.GrammarColor)
					continue
				}
				gui.WavyLine(gtx.Ops, px(sp.X0), px(sp.X1), y, amp, max(gtx.Dp(1), 1), spellColor)
			}
		}
	}
}

// spellMenu adds a misspelled word's commands to the context menu being
// built, before the others: up to limits.SpellMenuSuggestions corrections,
// Ignore All and Add to Dictionary.
func (d *window) spellMenu(add func(gui.MenuItem, func())) {
	para, is, ok := d.spellIssueAt()
	c, _ := proof.Shared()
	if !ok || c == nil {
		return
	}
	if is.kind == proof.Grammar {
		p := d.ed.Para(para)
		// What is wrong, then what to put there.
		add(gui.MenuItem{Label: is.title, Disabled: true, Tip: is.message}, nil)
		for _, fix := range strings.Split(is.fixes, "\n") {
			label := fix
			if strings.TrimSpace(fix) != fix || fix == "" {
				label = "\"" + fix + "\"" // a correction that is, or ends in, a space
			}
			add(gui.MenuItem{Label: label, Tip: is.message}, func() { d.replaceSpelling(p, para, is, fix) })
		}
		add(gui.MenuItem{Separator: true}, nil)
		add(gui.MenuItem{Label: "Don't Check This Rule", Tip: "Stop marking this kind of mistake (" + is.title + "). " + gui.SettingsPlace() + " turns it back on."},
			func() {
				proof.SetRuleOff(is.rule, true)
				proof.Async(func() {
					if err := proof.SaveSettings(); err != nil {
						d.calls.Post(func() { d.errMsg = "Can't save the setting: " + err.Error() })
					}
				})
			})
		add(gui.MenuItem{Separator: true}, nil)
		return
	}
	suggestions := c.Suggest(is.word)
	if len(suggestions) > limits.SpellMenuSuggestions {
		suggestions = suggestions[:limits.SpellMenuSuggestions]
	}
	p := d.ed.Para(para)
	for _, sug := range suggestions {
		add(gui.MenuItem{Label: sug, Tip: "Change " + is.word + " to this spelling."},
			func() { d.replaceSpelling(p, para, is, sug) })
	}
	if len(suggestions) == 0 {
		add(gui.MenuItem{Label: "(No Spelling Suggestions)", Disabled: true}, nil)
	}
	add(gui.MenuItem{Separator: true}, nil)
	add(gui.MenuItem{Label: "Ignore All", Tip: "Stop marking " + is.word + " until OfficeLite is closed."},
		func() { proof.IgnoreAllShared(is.word) })
	add(gui.MenuItem{Label: "Add to Dictionary", Tip: "Accept " + is.word + " as correct from now on, in every document."},
		func() {
			proof.Async(func() {
				err := proof.AddToDictionary(is.word)
				// Back on the window's goroutine, which also draws
				// it again without the underline.
				d.calls.Post(func() {
					if err != nil {
						d.errMsg = "Can't save the dictionary: " + err.Error()
					}
				})
			})
		})
	add(gui.MenuItem{Separator: true}, nil)
}

// replaceSpelling replaces a misspelled word of paragraph p (number para
// when the menu opened) by a suggestion, as one undoable step named
// Spelling, and leaves the caret after it. The menu does not take the
// keyboard, so the document may have changed under it: if the word is no
// longer there, nothing happens.
func (d *window) replaceSpelling(p *model.Paragraph, para int, is spellRange, to string) {
	ed := d.ed
	if para >= ed.NumParas() || ed.Para(para) != p {
		return
	}
	still := false
	for _, now := range d.spellIssues(p) {
		still = still || now == is
	}
	if !still {
		return
	}
	label := "Spelling"
	if is.kind == proof.Grammar {
		label = "Grammar"
	}
	done := ed.Op(label)
	ed.Replace(model.Match{A: model.Pos{Para: para, Off: is.a}, B: model.Pos{Para: para, Off: is.b}}, to)
	done()
	_, end := ed.Sel.Ordered()
	ed.SetCaret(end, false)
}

// toggleSpelling turns checking spelling as you type on or off, for
// every window.
func (d *window) toggleSpelling() {
	s := proof.CurrentSettings()
	s.Spelling = !s.Spelling
	if s.Spelling {
		d.notice = "Spelling is checked as you type"
	} else {
		d.notice = "Spelling is not checked"
	}
	d.applyProofing(s)
}

// toggleGrammar turns checking grammar as you type on or off, for every
// window.
func (d *window) toggleGrammar() {
	s := proof.CurrentSettings()
	s.Grammar = !s.Grammar
	if s.Grammar {
		d.notice = "Grammar is checked as you type"
	} else {
		d.notice = "Grammar is not checked"
	}
	d.applyProofing(s)
}

// applyProofing puts proofing settings in effect and saves them.
func (d *window) applyProofing(s proof.Settings) {
	proof.ApplySettings(s)
	proof.Async(func() {
		if err := proof.SaveSettings(); err != nil {
			d.calls.Post(func() { d.errMsg = "Can't save the setting: " + err.Error() })
		}
	})
}

// previewSpelling sets up the wordshot preview of the spelling menu: the
// caret in the document's first misspelled word and its context menu
// open. caretPt gives a position's place in the view.
func (d *window) previewSpelling(caretPt func(model.Pos) image.Point) {
	ed := d.ed
	for i := 0; i < ed.NumParas(); i++ {
		issues := slices.DeleteFunc(slices.Clone(d.spellIssues(ed.Para(i))), func(is spellRange) bool { return is.kind != proof.Spelling })
		if len(issues) > 0 {
			ed.SetCaret(model.Pos{Para: i, Off: issues[0].a + 1}, false)
			d.v.ensureCaret = true
			d.scrollToCaret()
			d.openContextMenu(caretPt(ed.Sel.Caret).Add(image.Pt(20, 0)))
			return
		}
	}
}
