// Track Changes: revisions on runs, as Word's w:ins and w:del. With
// Document.TrackChanges on, the editor marks what it inserts as an
// insertion and, instead of deleting text, marks it as a deletion (text
// that was itself a tracked insertion simply goes). Accept and Reject
// resolve the revisions in the selection or the whole document.
// Paragraph marks and formatting changes are not tracked: Enter splits
// a paragraph and deleting across paragraphs leaves them apart.

package model

import (
	"slices"
	"time"
)

// RevKind is what a revision did.
type RevKind uint8

// Revision kinds.
const (
	RevInsert RevKind = iota + 1 // the text was inserted
	RevDelete                    // the text was deleted
)

// Revision is a tracked change on a run: what was done, by whom and when.
type Revision struct {
	Kind   RevKind
	Author string
	Date   time.Time // zero when unknown
}

// revNow is the time a revision is stamped with (a variable for tests).
var revNow = time.Now

// SameRev reports whether two runs' revisions are the same change, so
// the runs may join.
func SameRev(a, b *Revision) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Kind == b.Kind && a.Author == b.Author && a.Date.Equal(b.Date)
}

// newRev is a revision of kind k by the editor's author, now (to the
// minute, as Word records it, so text typed in one minute is one change).
func (e *Editor) newRev(k RevKind) *Revision {
	return &Revision{Kind: k, Author: e.Author, Date: revNow().UTC().Truncate(time.Minute)}
}

// insertRuns inserts runs at off in p, marked as the current edit's
// insertion when changes are tracked.
func (e *Editor) insertRuns(p *Paragraph, off int, runs ...Run) {
	if e.ins != nil {
		runs = slices.Clone(runs)
		for k := range runs {
			if !marker(&runs[k]) {
				runs[k].Rev = e.ins
			}
		}
	}
	insertRuns(p, off, runs...)
}

// marker reports whether r is an invisible marker (a bookmark, comment
// range end...), which no revision covers.
func marker(r *Run) bool {
	return r.Kind == RunOpaque && r.Text == ""
}

// markDeleted marks [s, t) as deleted (removing tracked insertions in it
// outright) and returns where t is now: where new content replacing the
// range goes, after the deleted text, as in Word.
func (e *Editor) markDeleted(s, t Pos) Pos {
	rev := e.newRev(RevDelete)
	end := t
	for i := s.Para; i <= t.Para; i++ {
		loc := e.locs[i]
		if loc.Hidden {
			continue
		}
		a, b := 0, loc.P.Len()
		if i == s.Para {
			a = s.Off
		}
		if i == t.Para {
			b = t.Off
		}
		if n := markRange(loc.P, a, b, rev); i == t.Para {
			end.Off -= n
		}
	}
	return end
}

// markRange marks [a, b) of p deleted as rev and returns how many
// positions went: tracked insertions are removed instead of marked.
func markRange(p *Paragraph, a, b int, rev *Revision) int {
	if a >= b {
		return 0
	}
	i := splitRuns(p, a)
	j := splitRuns(p, b)
	gone := 0
	out := slices.Clone(p.Runs[:i])
	for _, r := range p.Runs[i:j] {
		switch {
		case r.Rev != nil && r.Rev.Kind == RevInsert:
			gone += RunLen(&r)
			continue
		case r.Rev == nil && !marker(&r):
			r.Rev = rev
		}
		out = append(out, r)
	}
	if len(out) == 0 && len(p.Runs) > 0 {
		p.Mark = p.Runs[0].Props
	}
	p.Runs = append(out, p.Runs[j:]...)
	normalize(p)
	return gone
}

// deletedAt reports whether the character at off in p is marked deleted.
func deletedAt(p *Paragraph, off int) bool {
	i := p.RunAt(off)
	return i >= 0 && p.Runs[i].Rev != nil && p.Runs[i].Rev.Kind == RevDelete
}

// trackedBackspace is Backspace with changes tracked: the visible
// character before the caret is marked deleted (deleted text is stepped
// over) and the caret goes before it; at the start of a paragraph the
// caret moves to the end of the previous one.
func (e *Editor) trackedBackspace() {
	p := e.Sel.Caret
	loc := e.locs[p.Para]
	k := p.Off - 1
	for k >= 0 && (invisible(loc.P, k) || deletedAt(loc.P, k)) {
		k--
	}
	if k < 0 {
		e.SetCaret(e.Prev(Pos{p.Para, 0}), false)
		return
	}
	e.edit("typing", loc.Top, loc.Top, false, func() {
		markRange(loc.P, k, k+1, e.newRev(RevDelete))
		q := Pos{p.Para, k}
		e.Sel = Selection{q, q}
	})
}

// trackedDelete is Delete with changes tracked: the visible character
// after the caret is marked deleted and the caret goes past it; at the end
// of a paragraph the caret moves to the start of the next one.
func (e *Editor) trackedDelete() {
	p := e.Sel.Caret
	loc := e.locs[p.Para]
	k := p.Off
	for k < loc.P.Len() && (invisible(loc.P, k) || deletedAt(loc.P, k)) {
		k++
	}
	if k >= loc.P.Len() {
		e.SetCaret(e.Next(Pos{p.Para, loc.P.Len()}), false)
		return
	}
	e.edit("delete", loc.Top, loc.Top, false, func() {
		q := Pos{p.Para, k + 1 - markRange(loc.P, k, k+1, e.newRev(RevDelete))}
		e.Sel = Selection{q, q}
	})
}

// HasRevisions reports whether the document (the edited story) has any
// tracked change.
func (e *Editor) HasRevisions() bool {
	for _, l := range e.locs {
		for _, r := range l.P.Runs {
			if r.Rev != nil || hasStoryRevisions(&r) {
				return true
			}
		}
	}
	return false
}

// hasStoryRevisions reports whether the note or text box at run r has a
// tracked change.
func hasStoryRevisions(r *Run) bool {
	found := false
	for _, blocks := range storiesOf(r) {
		walk(blocks, func(p *Paragraph) bool {
			for _, q := range p.Runs {
				if q.Rev != nil {
					found = true
				}
			}
			return !found
		})
	}
	return found
}

// storiesOf returns the blocks of the note or text box anchored at run r.
func storiesOf(r *Run) [][]Block {
	if r.Opaque == nil {
		return nil
	}
	var out [][]Block
	if r.Opaque.Note != nil {
		out = append(out, r.Opaque.Note.Blocks)
	}
	if r.Opaque.Float != nil && r.Opaque.Float.Blocks != nil {
		out = append(out, r.Opaque.Float.Blocks)
	}
	return out
}

// revisionAt returns the extent [a, b) in paragraph i of the tracked
// change at offset off (the character after it, else the one before).
func (e *Editor) revisionAt(i, off int) (a, b int, ok bool) {
	p := e.locs[i].P
	k := p.RunAt(off)
	if k < 0 || p.Runs[k].Rev == nil {
		k = p.RunAt(off - 1)
	}
	if k < 0 || p.Runs[k].Rev == nil {
		return 0, 0, false
	}
	return revExtent(p, k)
}

// revExtent returns the positions [a, b) of run k of p and the runs
// around it that belong to the same change.
func revExtent(p *Paragraph, k int) (a, b int, ok bool) {
	rev := p.Runs[k].Rev
	lo, hi := k, k+1
	for lo > 0 && (SameRev(p.Runs[lo-1].Rev, rev) || marker(&p.Runs[lo-1]) && lo > 1 && SameRev(p.Runs[lo-2].Rev, rev)) {
		lo--
	}
	for hi < len(p.Runs) && (SameRev(p.Runs[hi].Rev, rev) || marker(&p.Runs[hi]) && hi+1 < len(p.Runs) && SameRev(p.Runs[hi+1].Rev, rev)) {
		hi++
	}
	for i := range lo {
		a += RunLen(&p.Runs[i])
	}
	b = a
	for i := lo; i < hi; i++ {
		b += RunLen(&p.Runs[i])
	}
	return a, b, true
}

// AcceptChanges accepts the tracked changes in the selection (with
// nothing selected, the change at the caret), or with all every change
// in the document, its notes and text boxes: insertions stay as ordinary
// text and deleted text goes.
func (e *Editor) AcceptChanges(all bool) { e.resolveChanges(true, all) }

// RejectChanges rejects the tracked changes in the selection (or the
// change at the caret), or with all every change: inserted text goes and
// deleted text comes back.
func (e *Editor) RejectChanges(all bool) { e.resolveChanges(false, all) }

// resolveChanges accepts or rejects changes (see AcceptChanges) as one
// undoable step.
func (e *Editor) resolveChanges(accept, all bool) {
	label := "Reject Change"
	if accept {
		label = "Accept Change"
	}
	if all {
		label += "s"
	}
	defer e.Op(label)()
	s, t := e.Sel.Ordered()
	if all {
		s, t = Pos{0, 0}, Pos{len(e.locs) - 1, e.locs[len(e.locs)-1].P.Len()}
	} else if s == t {
		a, b, ok := e.revisionAt(s.Para, s.Off)
		if !ok {
			return
		}
		s, t = Pos{s.Para, a}, Pos{s.Para, b}
	}
	from, to := e.locs[s.Para].Top, e.locs[t.Para].Top
	e.edit("format", from, to, false, func() {
		caret := s
		for i := s.Para; i <= t.Para; i++ {
			p := e.locs[i].P
			a, b := 0, p.Len()
			if i == s.Para {
				a = s.Off
			}
			if i == t.Para {
				b = t.Off
			}
			if all {
				for _, r := range p.Runs {
					for _, blocks := range storiesOf(&r) {
						walk(blocks, func(q *Paragraph) bool {
							resolveRange(q, 0, q.Len(), accept)
							return true
						})
					}
				}
			}
			resolveRange(p, a, b, accept)
		}
		caret = e.clamp(caret)
		e.Sel = Selection{caret, caret}
	})
}

// resolveRange accepts or rejects the changes in [a, b) of p.
func resolveRange(p *Paragraph, a, b int, accept bool) {
	if a >= b {
		return
	}
	i := splitRuns(p, a)
	j := splitRuns(p, b)
	out := slices.Clone(p.Runs[:i])
	for _, r := range p.Runs[i:j] {
		if r.Rev != nil {
			if (r.Rev.Kind == RevInsert) != accept {
				continue // an accepted deletion or rejected insertion
			}
			r.Rev = nil
		}
		out = append(out, r)
	}
	if len(out) == 0 && len(p.Runs) > 0 {
		p.Mark = p.Runs[0].Props
	}
	p.Runs = append(out, p.Runs[j:]...)
	normalize(p)
}

// NextRevision selects the next tracked change after the selection (dir
// 1) or the previous one before it (dir -1), going round the document;
// it reports false when there is none.
func (e *Editor) NextRevision(dir int) bool {
	type hit struct{ a, b Pos }
	var hits []hit
	for i, l := range e.locs {
		if l.Hidden {
			continue
		}
		for k := 0; k < len(l.P.Runs); k++ {
			if l.P.Runs[k].Rev == nil {
				continue
			}
			a, b, _ := revExtent(l.P, k)
			if n := len(hits); n > 0 && hits[n-1].a == (Pos{i, a}) {
				continue // a run of the change already found
			}
			hits = append(hits, hit{Pos{i, a}, Pos{i, b}})
		}
	}
	if len(hits) == 0 {
		return false
	}
	s, t := e.Sel.Ordered()
	h := hits[0]
	if dir < 0 {
		h = hits[len(hits)-1]
		for k := len(hits) - 1; k >= 0; k-- {
			if !s.Less(hits[k].b) && hits[k] != (hit{s, t}) {
				h = hits[k]
				break
			}
		}
	} else {
		for _, x := range hits {
			if !x.a.Less(t) && !(x.a == s && x.b == t) {
				h = x
				break
			}
		}
	}
	e.Select(h.a, h.b)
	return true
}

// RevisionAt returns the tracked change at p (the character after it,
// else the one before), if any.
func (e *Editor) RevisionAt(p Pos) (*Revision, bool) {
	p = e.clamp(p)
	para := e.locs[p.Para].P
	for _, off := range []int{p.Off, p.Off - 1} {
		if k := para.RunAt(off); k >= 0 && para.Runs[k].Rev != nil {
			return para.Runs[k].Rev, true
		}
	}
	return nil, false
}
