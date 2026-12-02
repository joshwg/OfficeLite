// How tracked changes show, as in Word's All Markup view: inserted text
// underlined and deleted text struck through, in a color for each author,
// and a bar in the left margin beside each line with a change.

package layout

import (
	"hash/fnv"

	"officelite/word/model"
)

// revColors are the authors' markup colors (RRGGBB).
var revColors = []string{"C00000", "2E75B6", "548235", "7030A0", "C55A11", "00808A", "BF8F00", "D6336C"}

// RevisionColor is the color an author's changes are marked in.
func RevisionColor(author string) string {
	h := fnv.New32a()
	h.Write([]byte(author))
	return revColors[h.Sum32()%uint32(len(revColors))]
}

// markRevision changes resolved run formatting rp to show revision rev.
func markRevision(rp *model.RunProps, rev *model.Revision) {
	rp.Color = RevisionColor(rev.Author)
	if rev.Kind == model.RevDelete {
		rp.Strike = model.On
	} else {
		rp.Underline = model.UnderlineSingle
	}
}

// changedLine reports whether line l of paragraph p holds a tracked
// change.
func changedLine(p *model.Paragraph, l *Line) bool {
	if p == nil {
		return false
	}
	off := 0
	for i := range p.Runs {
		n := model.RunLen(&p.Runs[i])
		if p.Runs[i].Rev != nil && off < l.End && off+n > l.Start {
			return true
		}
		off += n
	}
	return false
}
