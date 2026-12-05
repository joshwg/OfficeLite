// Text prediction: while the user types at the end of a paragraph, the
// words likely to come next show in grey after the caret. Tab, or Right
// Arrow, puts them in; anything else typed goes on as if they were not
// there. The predicting is common/proof's (proof.Predict); the setting is
// on the Review menu and on File ▸ Info, shared by every window.

package ui

import (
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
}

// predictTyped is called after the user typed text at the caret: it asks
// for a prediction to show there.
func (d *window) predictTyped() {
	ed := d.ed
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
	runes, _ := model.ProofText(p)
	d.ghost.text = proof.Predict(string(runes))
}

// ghostShown returns the prediction to show now, or "".
func (d *window) ghostShown() string {
	g := &d.ghost
	ed := d.ed
	if g.text == "" || d.modalOpen() {
		return ""
	}
	if !proof.CurrentSettings().Predict {
		g.text = "" // turned off, here or in another window
		return ""
	}
	if g.ed != ed || g.version != ed.Version || g.at != ed.Sel.Caret || !ed.Sel.Empty() {
		g.text = "" // gone for good: coming back to the place does not bring it back
		return ""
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
// and reports whether there was one.
func (d *window) takeGhost() bool {
	text := d.ghostShown()
	if text == "" || !d.ghost.drawn {
		return false
	}
	d.ed.InsertText(text)
	d.predictTyped() // what comes after it may be likely too
	return true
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
		if d.predictTyped(); d.ghost.text != "" && ed.Para(ed.Sel.Caret.Para).Len() > 30 {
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
