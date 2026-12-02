// Tests for Track Changes: tracked typing, deletion, replacement and
// accepting, rejecting and finding changes.

package model

import (
	"testing"
	"time"
)

// shown returns p's text with deleted runs in [brackets] and inserted
// runs in {braces}.
func shown(p *Paragraph) string {
	s := ""
	for _, r := range p.Runs {
		t := r.Text
		switch {
		case r.Rev == nil:
		case r.Rev.Kind == RevInsert:
			t = "{" + t + "}"
		case r.Rev.Kind == RevDelete:
			t = "[" + t + "]"
		}
		s += t
	}
	return s
}

// trackedEditor is an editor over a paragraph of text with changes
// tracked, by "Ann" at a fixed time.
func trackedEditor(t *testing.T, text string) *Editor {
	t.Helper()
	at := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	old := revNow
	revNow = func() time.Time { return at }
	t.Cleanup(func() { revNow = old })
	doc := New("t")
	doc.Body = []Block{&Paragraph{Runs: []Run{{Text: text}}}}
	doc.TrackChanges = true
	e := NewEditor(doc)
	e.Author = "Ann"
	return e
}

// Typing is marked inserted; Backspace and Delete mark text deleted and
// step over it; deleting inserted text removes it.
func TestTrackedTyping(t *testing.T) {
	e := trackedEditor(t, "one two")
	p := e.Para(0)
	e.SetCaret(Pos{0, 3}, false)
	e.InsertText("x")
	e.InsertText("y")
	if got := shown(p); got != "one{xy} two" {
		t.Fatalf("typing: %q", got)
	}
	if r := p.Runs[1].Rev; r.Author != "Ann" || r.Date.Minute() != 30 {
		t.Errorf("revision %+v", r)
	}
	e.Backspace() // takes back the typed y
	if got := shown(p); got != "one{x} two" {
		t.Fatalf("backspace over an insertion: %q", got)
	}
	e.SetCaret(Pos{0, 3}, false)
	e.Backspace()
	e.Backspace()
	if got := shown(p); got != "o[ne]{x} two" || e.Sel.Caret != (Pos{0, 1}) {
		t.Fatalf("backspace: %q, caret %v", got, e.Sel.Caret)
	}
	e.SetCaret(Pos{0, 4}, false) // before " two"
	e.Delete()
	e.Delete()
	if got := shown(p); got != "o[ne]{x}[ t]wo" || e.Sel.Caret != (Pos{0, 6}) {
		t.Fatalf("delete: %q, caret %v", got, e.Sel.Caret)
	}
	e.Undo() // the paragraph is a copy now
	if got := shown(e.Para(0)); got != "o[ne]{x}[ ]two" {
		t.Errorf("undo: %q", got)
	}
}

// Typing over a selection keeps the selected text, deleted, before the
// new text; Replace does the same.
func TestTrackedReplace(t *testing.T) {
	e := trackedEditor(t, "the cat sat")
	p := e.Para(0)
	e.Select(Pos{0, 4}, Pos{0, 7})
	e.InsertText("dog")
	if got := shown(p); got != "the [cat]{dog} sat" {
		t.Fatalf("typed over: %q", got)
	}
	e.Replace(Match{Pos{0, 11}, Pos{0, 14}}, "ran")
	if got := shown(p); got != "the [cat]{dog} [sat]{ran}" {
		t.Fatalf("replace: %q", got)
	}
	if a, b := e.Sel.Ordered(); a != (Pos{0, 14}) || b != (Pos{0, 17}) {
		t.Errorf("replacement selected %v–%v", a, b)
	}
}

// Accepting and rejecting resolve the change at the caret, in the
// selection or everywhere; Next and Previous find changes in turn.
func TestAcceptRejectAndFind(t *testing.T) {
	e := trackedEditor(t, "the cat sat")
	p := e.Para(0)
	e.Select(Pos{0, 4}, Pos{0, 7})
	e.InsertText("dog")
	e.Select(Pos{0, 11}, Pos{0, 14})
	e.InsertText("ran") // "the [cat]{dog} [sat]{ran}"
	if !e.HasRevisions() {
		t.Fatal("no revisions")
	}
	e.SetCaret(Pos{0, 0}, false)
	var found []string
	for range 5 {
		if !e.NextRevision(1) {
			t.Fatal("no next change")
		}
		a, b := e.Sel.Ordered()
		found = append(found, string([]rune(p.Text())[a.Off:b.Off]))
	}
	if want := "cat dog sat ran cat"; join(found) != want {
		t.Errorf("next: %q, want %q", join(found), want)
	}
	e.NextRevision(-1)
	e.NextRevision(-1)
	if a, _ := e.Sel.Ordered(); a != (Pos{0, 11}) {
		t.Errorf("previous twice from cat: at %v, want sat", a)
	}
	e.SetCaret(Pos{0, 5}, false) // in "cat"
	e.AcceptChanges(false)
	if got := shown(p); got != "the {dog} [sat]{ran}" {
		t.Fatalf("accept at caret: %q", got)
	}
	e.SetCaret(Pos{0, 5}, false) // in "dog"
	e.RejectChanges(false)
	if got := shown(p); got != "the  [sat]{ran}" {
		t.Fatalf("reject at caret: %q", got)
	}
	e.RejectChanges(true)
	if got := shown(p); got != "the  sat" || e.HasRevisions() {
		t.Fatalf("reject all: %q", got)
	}
	e.Undo()
	e.AcceptChanges(true)
	if got := shown(e.Para(0)); got != "the  ran" {
		t.Fatalf("accept all: %q", got)
	}
}

// join joins strings with spaces.
func join(s []string) string {
	out := ""
	for i, x := range s {
		if i > 0 {
			out += " "
		}
		out += x
	}
	return out
}
