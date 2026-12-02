// Tests for the Review menu: Ctrl+Shift+E turns Track Changes on, typed
// and deleted text is marked and drawn with markup, and Accept, Reject
// and Next Change resolve and find the changes.

package ui

import (
	"testing"

	"gioui.org/io/key"

	"officelite/common/gui"
	"officelite/word/model"
)

// TestReviewMenu checks Track Changes from the keyboard and the Review
// menu's accept, reject and navigation commands.
func TestReviewMenu(t *testing.T) {
	h := newHarness(t)
	d := h.d
	d.ed.Author = "Ann"
	h.typeText("one two")
	if d.menus()[menuReview].Items[revAcceptAll].Disabled != true {
		t.Error("Accept All enabled with no changes")
	}
	h.press("E", key.ModShortcut|key.ModShift)
	if !d.doc.TrackChanges || !d.menus()[menuReview].Items[revTrack].Checked || !d.modified() {
		t.Fatal("Ctrl+Shift+E didn't turn Track Changes on")
	}
	h.typeText(" three")
	d.ed.SetCaret(model.Pos{Para: 0, Off: 3}, false) // after "one"
	h.press(key.NameDeleteBackward, 0)               // "e" of "one", marked deleted
	p := h.para(0)
	if p.Text() != "one two three" {
		t.Fatalf("text %q: deleted text went", p.Text())
	}
	var kinds []model.RevKind
	for _, r := range p.Runs {
		if r.Rev != nil {
			kinds = append(kinds, r.Rev.Kind)
			if r.Rev.Author != "Ann" {
				t.Errorf("author %q", r.Rev.Author)
			}
		}
	}
	if len(kinds) != 2 || kinds[0] != model.RevDelete || kinds[1] != model.RevInsert {
		t.Fatalf("revisions %v in %+v", kinds, p.Runs)
	}
	if d.menus()[menuReview].Items[revAcceptAll].Disabled {
		t.Error("Accept All disabled with changes")
	}
	choose := func(item int) {
		d.menuChosen(gui.MenuEvent{Menu: menuReview, Item: item})
		h.frame()
	}
	d.ed.SetCaret(model.Pos{}, false)
	choose(revNext)
	if a, b := d.ed.Sel.Ordered(); a != (model.Pos{Para: 0, Off: 2}) || b != (model.Pos{Para: 0, Off: 3}) {
		t.Fatalf("next change selected %v–%v, want the deleted e", a, b)
	}
	choose(revReject) // the e comes back; on to " three"
	if got := h.para(0).Text(); got != "one two three" || h.para(0).Runs[0].Rev != nil {
		t.Fatalf("reject: %q %+v", got, h.para(0).Runs)
	}
	if a, _ := d.ed.Sel.Ordered(); a != (model.Pos{Para: 0, Off: 7}) {
		t.Errorf("after reject the selection is at %v, want the insertion", a)
	}
	choose(revAccept)
	if got := h.para(0).Text(); got != "one two three" || d.hasRevisions() {
		t.Fatalf("accept: %q, changes left %v", got, d.hasRevisions())
	}
	choose(revTrack)
	if d.doc.TrackChanges {
		t.Error("Track Changes still on")
	}
	h.press(key.NameDeleteBackward, 0)
	if d.hasRevisions() {
		t.Error("a deletion was tracked with Track Changes off")
	}
}
