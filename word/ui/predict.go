// Text prediction: while the user types at the end of a paragraph, the
// words likely to come next show in grey after the caret. Tab, or Right
// Arrow, puts them in; anything else typed goes on as if they were not
// there. The predicting is common/proof's (proof.Predict); the setting is
// on the Review menu and on the settings page, shared by every window.

package ui

import (
	"strings"
	"unicode/utf8"

	"gioui.org/layout"

	"officelite/common/colors"
	"officelite/common/proof"
	wl "officelite/word/layout"
	"officelite/word/model"
)

// ghostColor is the grey of a prediction.
var ghostColor = colors.RGB(0x9A9A9A)

// ghostText is the prediction for one place in one state of the text. It
// is asked for when the user types there, and shows until the text or
// the caret changes in any way.
type ghostText struct {
	ed      *model.Editor
	version int
	at      model.Pos
	text    string
	drawn   bool // it was on screen in the last frame: only then do keys take it
	// With the grammar model predicting, the guess comes a moment later:
	// pending until then, asked for again (by before, the paragraph's
	// text up to the caret) each time the window draws.
	before  string
	context string
	pending bool
}

// autoSpace is the space Tab put after a prediction it took: punctuation
// typed straight after it takes its place ("word ," becomes "word,").
type autoSpace struct {
	ed      *model.Editor
	version int       // the text right after Tab
	at      model.Pos // the caret right after the space
}

// predictTyped is called after the user typed text at the caret (typed;
// "" when a prediction was taken): it asks for a prediction to show
// there.
func (d *window) predictTyped(typed string) {
	ed := d.ed
	old := d.ghost
	d.ghost = ghostText{ed: ed, version: ed.Version, at: ed.Sel.Caret}
	if !ed.Sel.Empty() || ed.Sel.Caret.Para >= ed.NumParas() {
		return
	}
	// Only at the end of a paragraph: there is nothing after the caret
	// for the grey text to push aside or be taken for.
	p := ed.Para(ed.Sel.Caret.Para)
	if ed.Sel.Caret.Off != p.Len() {
		return
	}
	// Typing what the prediction showed: the rest of it stays, without
	// asking again (it would flicker while the model thinks).
	if typed != "" && old.text != "" && old.ed == ed && old.at.Para == ed.Sel.Caret.Para &&
		old.at.Off+utf8.RuneCountInString(typed) == ed.Sel.Caret.Off {
		if rest, ok := strings.CutPrefix(old.text, typed); ok && rest != "" {
			d.ghost.text = rest
			return
		}
	}
	runes, _ := model.ProofText(p)
	d.ghost.before = string(runes)
	d.ghost.context = d.predictContext(ed.Sel.Caret.Para)
	d.ghost.text, d.ghost.pending = proof.PredictAsync(d.ghost.before, d.ghost.context)
}

// tabTypes reports whether Tab, with no prediction showing to take,
// types a tab character. With predictions off, always, as in Word. With
// them on, only before any text on the line (an indent, or tabs to line
// something up): after text, someone used to Tab taking predictions
// presses it without looking, or a moment before the guess arrives, and
// a stray tab mid-sentence is worse than a key that did nothing (Jeff,
// 2026-12-28). Ctrl+Tab types one anywhere.
func (d *window) tabTypes() bool {
	if !proof.CurrentSettings().Predict {
		return true
	}
	ed := d.ed
	start, _ := ed.Sel.Ordered()
	if start.Para >= ed.NumParas() {
		return true
	}
	before := []rune(ed.Para(start.Para).Text())
	before = before[:min(start.Off, len(before))]
	for i := len(before) - 1; i >= 0 && before[i] != '\n'; i-- {
		if before[i] != '\t' && before[i] != ' ' {
			return false
		}
	}
	return true
}

// predictContextMax is how much of the paragraph before the model reads
// (the tail of it), in bytes.
const predictContextMax = 600

// predictContext returns the end of the paragraph before para, for the
// model to read with the paragraph being typed (measured that way).
func (d *window) predictContext(para int) string {
	if para == 0 {
		return ""
	}
	runes, _ := model.ProofText(d.ed.Para(para - 1))
	s := string(runes)
	if len(s) > predictContextMax {
		s = s[len(s)-predictContextMax:]
		for len(s) > 0 && !utf8.RuneStart(s[0]) {
			s = s[1:]
		}
	}
	return s
}

// ghostShown returns the prediction to show now, or "".
func (d *window) ghostShown() string {
	g := &d.ghost
	ed := d.ed
	if (g.text == "" && !g.pending) || d.modalOpen() {
		return ""
	}
	if !proof.CurrentSettings().Predict {
		g.text = "" // turned off, here or in another window
		return ""
	}
	if g.ed != ed || g.version != ed.Version || g.at != ed.Sel.Caret || !ed.Sel.Empty() {
		g.text, g.pending = "", false // gone for good: coming back to the place does not bring it back
		return ""
	}
	if g.pending {
		g.text, g.pending = proof.PredictAsync(g.before, g.context)
	}
	return g.text
}

// drawGhost draws the prediction after the caret, if the caret is on
// page cpg of eng. s is the view's scale.
func (d *window) drawGhost(gtx layout.Context, eng *wl.Engine, cpg *wl.Page, s float64) {
	text := d.ghostShown()
	if text == "" {
		return
	}
	// Only where the caret's line is in view: a prediction that cannot
	// be seen cannot be taken.
	if c, ok := d.caret(); !ok || c.Page != cpg.Index || !d.caretShown(d.v.size.Y) {
		return
	}
	d.ghost.drawn = eng.DrawAfter(gtx.Ops, d.ed.Sel.Caret, d.caretEOL(), text, ghostColor, s)
}

// takeGhost puts the prediction showing into the document, as if typed,
// and reports whether there was one. With space (Tab), a space follows
// it, so that the next word's prediction can show at once; punctuation
// typed next takes the space's place (closeAutoSpace).
func (d *window) takeGhost(space bool) bool {
	text := d.ghostShown()
	if text == "" || !d.ghost.drawn {
		return false
	}
	if space {
		text += " "
	}
	d.ed.InsertText(text) // one step for Undo, space and all
	d.autoSpace = autoSpace{}
	if space {
		d.autoSpace = autoSpace{ed: d.ed, version: d.ed.Version, at: d.ed.Sel.Caret}
	}
	d.predictTyped("") // what comes after it may be likely too
	return true
}

// closingPunct is what takes the place of the space Tab added: marks
// that end a word or a sentence, never one that opens something.
const closingPunct = ".,;:!?)]}…”’%"

// closeAutoSpace is called before typed text goes in: when it starts
// with closing punctuation right after the space Tab added, nothing else
// having changed, the space goes.
func (d *window) closeAutoSpace(typed string) {
	a := d.autoSpace
	d.autoSpace = autoSpace{}
	ed := d.ed
	if a.ed != ed || a.version != ed.Version || a.at != ed.Sel.Caret || !ed.Sel.Empty() {
		return
	}
	r, _ := utf8.DecodeRuneInString(typed)
	if !strings.ContainsRune(closingPunct, r) {
		return
	}
	ed.Backspace()
}

// previewPrediction sets up the wordshot preview of a prediction: a
// sentence typed at the end of the document as far as a place where the
// model has something to offer.
func (d *window) previewPrediction() {
	ed := d.ed
	last := ed.NumParas() - 1
	ed.SetCaret(model.Pos{Para: last, Off: ed.Para(last).Len()}, false)
	if ed.Para(last).Len() > 0 {
		ed.Enter()
	}
	for _, r := range "Thank you for your letter. I look forward to hearing from you as soon as possible" {
		ed.InsertText(string(r))
		if d.predictTyped(string(r)); d.ghost.text != "" && ed.Para(ed.Sel.Caret.Para).Len() > 30 {
			break
		}
	}
	d.relayout()
	d.v.ensureCaret = true
	d.scrollToCaret()
}

// togglePredict turns text predictions on or off, for every window.
func (d *window) togglePredict() {
	s := proof.CurrentSettings()
	s.Predict = !s.Predict
	if s.Predict {
		d.notice = "Text predictions show as you type: Tab takes one"
	} else {
		d.notice = "Text predictions are off"
	}
	d.ghost = ghostText{}
	d.applyProofing(s)
}
