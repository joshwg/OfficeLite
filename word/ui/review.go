// The Review menu, as Word's Review tab: Track Changes (Ctrl+Shift+E),
// accepting and rejecting tracked changes, moving between them, the
// comment commands that are also on the Insert menu, and whether spelling
// is checked as you type.

package ui

import (
	"officelite/common/gui"
	"officelite/common/proof"
	"officelite/word/model"
)

// Review menu items (indexes into its Items).
const (
	revTrack = iota
	_
	revAccept
	revAcceptAll
	revReject
	revRejectAll
	_
	revPrev
	revNext
	revShowMarkup
	_
	revComment
	revShowComments
	_
	revSpelling
	revGrammar
	revPredict
)

// revCache remembers whether the edited story has tracked changes, for
// the editor version it was found at (the menus are built every frame).
type revCache struct {
	ed      *model.Editor
	version int
	has     bool
}

// hasRevisions reports whether the edited story has tracked changes.
func (d *window) hasRevisions() bool {
	c := &d.revs
	if c.ed != d.ed || c.version != d.ed.Version {
		*c = revCache{d.ed, d.ed.Version, d.ed.HasRevisions()}
	}
	return c.has
}

// reviewMenu is the Review menu.
func (d *window) reviewMenu() gui.Menu {
	none := !d.hasRevisions()
	return gui.Menu{Label: "Review", Items: []gui.MenuItem{
		revTrack:     {Label: "Track Changes", Shortcut: "Ctrl+Shift+E", Checked: d.doc.TrackChanges, Tip: "Keep track of the changes made to this document."},
		1:            {Separator: true},
		revAccept:    {Label: "Accept", Disabled: none, Tip: "Keep the selected change (or the one at the cursor) and move to the next one."},
		revAcceptAll: {Label: "Accept All Changes", Disabled: none, Tip: "Keep every change in the document."},
		revReject:    {Label: "Reject", Disabled: none, Tip: "Undo the selected change (or the one at the cursor) and move to the next one."},
		revRejectAll: {Label: "Reject All Changes", Disabled: none, Tip: "Undo every change in the document."},
		6:            {Separator: true},
		revPrev:      {Label: "Previous Change", Disabled: none, Tip: "Go to the previous tracked change."},
		revNext:      {Label: "Next Change", Disabled: none, Tip: "Go to the next tracked change."},
		revShowMarkup: {Label: "Show Markup", Checked: !d.hideMarkup, Disabled: none && !d.hideMarkup,
			Tip: "Mark tracked changes in color (inserted text underlined, deleted text struck through), or show the text as it will read once they are all accepted. The changes stay in the document either way."},
		10:              {Separator: true},
		revComment:      {Label: "New Comment", Shortcut: "Ctrl+Alt+M", Disabled: d.hf.on, Tip: "Add a note about the selection in the Comments pane."},
		revShowComments: {Label: "Show Comments", Checked: d.cm.open, Tip: "Show or hide the Comments pane."},
		13:              {Separator: true},
		revSpelling: {Label: "Check Spelling as You Type", Checked: proof.CurrentSettings().Spelling,
			Tip: "Underline misspelled words in red; right-click one for suggestions. The language and other settings are in " + gui.SettingsPlace() + "."},
		revGrammar: {Label: "Check Grammar as You Type", Checked: proof.CurrentSettings().Grammar,
			Tip: "Underline grammar mistakes in blue; right-click one for the correction."},
		revPredict: {Label: "Show Text Predictions", Checked: proof.CurrentSettings().Predict,
			Tip: "Show the words likely to come next in grey as you type at the end of a paragraph. Tab or Right Arrow takes them. After text, Tab types no tab while this is on; Ctrl+Tab does."},
	}}
}

// reviewChosen runs a Review menu item.
func (d *window) reviewChosen(item int) {
	switch item {
	case revTrack:
		d.toggleTrackChanges()
	case revAccept, revReject:
		if item == revAccept {
			d.ed.AcceptChanges(false)
		} else {
			d.ed.RejectChanges(false)
		}
		d.ed.NextRevision(1) // Word's "and Move to Next"
	case revAcceptAll:
		d.ed.AcceptChanges(true)
	case revRejectAll:
		d.ed.RejectChanges(true)
	case revPrev:
		d.ed.NextRevision(-1)
	case revNext:
		d.ed.NextRevision(1)
	case revShowMarkup:
		d.toggleMarkup()
	case revComment:
		d.newComment() // comments.go
	case revShowComments:
		d.toggleComments()
	case revSpelling:
		d.toggleSpelling() // proof.go
	case revGrammar:
		d.toggleGrammar()
	case revPredict:
		d.togglePredict() // predict.go
	}
}

// toggleMarkup shows tracked changes marked (Word's All Markup) or the
// text as it will read with all of them accepted (No Markup). It is a
// way of looking at this window, not saved, and changes nothing in the
// document.
func (d *window) toggleMarkup() {
	d.hideMarkup = !d.hideMarkup
	d.eng.SetShowMarkup(!d.hideMarkup)
	d.laidOut = -1
	if d.hideMarkup {
		d.notice = "Tracked changes are not marked; they are still in the document"
	} else {
		d.notice = "Tracked changes are marked"
	}
}

// toggleTrackChanges turns Track Changes on or off for the document (and
// the header, note or text box being edited). The setting is saved with
// the document, so turning it changes the document.
func (d *window) toggleTrackChanges() {
	on := !d.doc.TrackChanges
	d.doc.TrackChanges = on
	d.ed.Doc.TrackChanges = on
	d.bodyEd().Version++
	if on {
		d.notice = "Track Changes is on"
	} else {
		d.notice = "Track Changes is off"
	}
}
