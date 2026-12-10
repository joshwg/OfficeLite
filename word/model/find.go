// Find and Replace: matching over a paragraph's visible text, match
// navigation, and replacing one or every occurrence as an undo step.

package model

import (
	"strings"
	"unicode"
)

// FindOptions control Find and Replace.
type FindOptions struct {
	MatchCase  bool
	WholeWords bool
}

// Match is a found occurrence: [A, B) within one paragraph.
type Match struct{ A, B Pos }

// foldRune is the case-insensitive comparison key of r.
func foldRune(r rune) rune { return unicode.ToLower(unicode.ToUpper(r)) }

// findIn returns the rune offsets of the occurrences of q in text.
func findIn(text, q []rune, o FindOptions) []int {
	var out []int
	if len(q) == 0 || len(q) > len(text) {
		return nil
	}
	eq := func(a, b rune) bool {
		if o.MatchCase {
			return a == b
		}
		return a == b || foldRune(a) == foldRune(b)
	}
	for i := 0; i+len(q) <= len(text); i++ {
		ok := true
		for k := range q {
			if !eq(text[i+k], q[k]) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		if o.WholeWords {
			if i > 0 && charClass(text[i-1]) == 1 && charClass(q[0]) == 1 {
				continue
			}
			if j := i + len(q); j < len(text) && charClass(text[j]) == 1 && charClass(q[len(q)-1]) == 1 {
				continue
			}
		}
		out = append(out, i)
		i += len(q) - 1 // occurrences don't overlap
	}
	return out
}

// FindAll returns every occurrence of q in document order (table cells
// included). Matches don't cross paragraph marks; text in a match may
// span runs with different formatting.
func (e *Editor) FindAll(q string, o FindOptions) []Match {
	qr := []rune(q)
	var out []Match
	for i, l := range e.locs {
		if l.Hidden {
			continue
		}
		// Search the text without its invisible markers (bookmarks,
		// comment ranges, field codes), so they neither break a match nor
		// count as word boundaries; offs maps back to caret offsets.
		text, offs := visibleText(l.P)
		for _, at := range findIn(text, qr, o) {
			out = append(out, Match{Pos{i, offs[at]}, Pos{i, offs[at+len(qr)-1] + 1}})
		}
	}
	return out
}

// visibleText returns p's text without its invisible markers (see
// invisible) and the caret offset of each character left.
func visibleText(p *Paragraph) ([]rune, []int) {
	all := []rune(p.Text())
	text, offs := make([]rune, 0, len(all)), make([]int, 0, len(all))
	off := 0
	for i := range p.Runs {
		r := &p.Runs[i]
		n := RunLen(r)
		if r.Kind != RunOpaque || r.Text != "" {
			for k := off; k < off+n; k++ {
				text = append(text, all[k])
				offs = append(offs, k)
			}
		}
		off += n
	}
	return text, offs
}

// ProofText returns p's text as a spelling checker should read it, and
// the caret offset of each character: without the invisible markers
// (see visibleText) and without text deleted under Track Changes, which
// the reader is to take as gone. Hidden text and runs marked in the file
// as not to be proofed (w:noProof: code, addresses) are replaced by
// spaces, so that the words on either side stay apart. A picture or
// field is U+FFFC, a tab or break is white space. So is every character
// in subscript or superscript or in a symbol font (C with Hold below it,
// Symbol-font Greek): it is not a letter of a word, and the checker
// leaves alone a word with U+FFFC in it. But superscript or an object
// (a footnote reference, a field) at the end of a word is a mark after
// it, not part of it: it becomes spaces, so that "result" in result¹ is
// checked.
func ProofText(p *Paragraph) ([]rune, []int) {
	all := []rune(p.Text())
	text, offs := make([]rune, 0, len(all)), make([]int, 0, len(all))
	mark := make([]bool, 0, len(all)) // superscript or an object: a mark if it ends a word
	off := 0
	for i := range p.Runs {
		r := &p.Runs[i]
		n := RunLen(r)
		skip := r.Kind == RunOpaque && r.Text == "" || r.Rev != nil && r.Rev.Kind == RevDelete
		blank := r.Props.Hidden == On || strings.Contains(r.Props.DocxXML, "<w:noProof")
		object := r.Props.Vert == VertSuper || r.Props.Vert == VertSub || SymbolFont(r.Props.Font)
		markable := r.Kind == RunOpaque || r.Props.Vert == VertSuper && !SymbolFont(r.Props.Font)
		for k := off; k < off+n && !skip; k++ {
			c := all[k]
			switch {
			case blank:
				c = ' '
			case object && !unicode.IsSpace(c):
				c = '\uFFFC'
			}
			text = append(text, c)
			offs = append(offs, k)
			mark = append(mark, markable && c == '\uFFFC')
		}
		off += n
	}
	// A mark straight after a letter, with no letter or digit after it,
	// ends the word: blank it, so the word is checked (result\u00B9), while
	// x\u00B2y stays notation.
	for i := 0; i < len(text); {
		if !mark[i] || i == 0 || !unicode.IsLetter(text[i-1]) {
			i++
			continue
		}
		j := i
		for j < len(text) && mark[j] {
			j++
		}
		if j == len(text) || !unicode.IsLetter(text[j]) && !unicode.IsDigit(text[j]) {
			for k := i; k < j; k++ {
				text[k] = ' '
			}
		}
		i = j
	}
	return text, offs
}

// SymbolFont reports whether a font is one whose letters stand for
// symbols: Symbol (Greek and maths), MT Extra, Wingdings and Webdings.
func SymbolFont(name string) bool {
	switch n := strings.ToLower(name); {
	case n == "symbol", n == "mt extra", n == "webdings", strings.HasPrefix(n, "wingdings"):
		return true
	}
	return false
}

// HasDeletion reports whether the characters [a, b) of p include text
// deleted under Track Changes.
func HasDeletion(p *Paragraph, a, b int) bool {
	off := 0
	for i := range p.Runs {
		r := &p.Runs[i]
		n := RunLen(r)
		if r.Rev != nil && r.Rev.Kind == RevDelete && off < b && off+n > a {
			return true
		}
		off += n
	}
	return false
}

// MatchIndex returns the index of the first match at or after p (wrapping
// to 0), or -1 when there are none. With back set it returns the last
// match that starts before p instead.
func MatchIndex(ms []Match, p Pos, back bool) int {
	if len(ms) == 0 {
		return -1
	}
	if back {
		for i := len(ms) - 1; i >= 0; i-- {
			if ms[i].A.Less(p) {
				return i
			}
		}
		return len(ms) - 1
	}
	for i, m := range ms {
		if !m.A.Less(p) {
			return i
		}
	}
	return 0
}

// replaceAt replaces [a, b) of paragraph p with text in the formatting of
// the first replaced character. Invisible markers in the range stay (after
// the new text). It returns where the new text starts: with changes
// tracked, after the old text, which stays marked deleted.
func (e *Editor) replaceAt(p *Paragraph, a, b int, text string) int {
	var fmtRun Run
	if i := p.RunAt(a); i >= 0 {
		r := p.Runs[i]
		fmtRun = Run{Style: r.Style, Props: r.Props, Span: r.Span}
	} else {
		fmtRun = Run{Props: p.Mark}
	}
	if e.ins != nil { // changes tracked: the old text stays, marked deleted
		b -= markRange(p, a, b, e.newRev(RevDelete))
		if text != "" {
			fmtRun.Text = text
			e.insertRuns(p, b, fmtRun)
		}
		return b
	}
	for k := b - 1; k >= a; k-- {
		if !invisible(p, k) {
			j := k // delete each stretch of visible characters at once
			for j > a && !invisible(p, j-1) {
				j--
			}
			deleteRunes(p, j, k+1)
			k = j
		}
	}
	if text != "" {
		fmtRun.Text = text
		insertRuns(p, a, fmtRun)
	}
	return a
}

// Replace replaces one match with text (one undoable step) and selects
// the replacement.
func (e *Editor) Replace(m Match, text string) {
	defer e.Op("Replace")()
	m.A, m.B = e.clamp(m.A), e.clamp(m.B)
	if m.A.Para != m.B.Para || !m.A.Less(m.B) {
		return
	}
	top := e.locs[m.A.Para].Top
	e.edit("replace", top, top, false, func() {
		at := Pos{m.A.Para, e.replaceAt(e.locs[m.A.Para].P, m.A.Off, m.B.Off, text)}
		e.Sel = Selection{at, Pos{at.Para, at.Off + len([]rune(text))}}
	})
}

// ReplaceAll replaces every occurrence of q with text as one undoable
// step and returns how many were replaced.
func (e *Editor) ReplaceAll(q, text string, o FindOptions) int {
	defer e.Op("Replace All")()
	ms := e.FindAll(q, o)
	if len(ms) == 0 {
		return 0
	}
	from, to := e.locs[ms[0].A.Para].Top, e.locs[ms[len(ms)-1].A.Para].Top
	e.edit("replace", from, to, false, func() {
		for k := len(ms) - 1; k >= 0; k-- { // last first: offsets stay valid
			m := ms[k]
			e.replaceAt(e.locs[m.A.Para].P, m.A.Off, m.B.Off, text)
		}
		c := e.Sel.Caret
		e.Sel = Selection{c, c}
	})
	return len(ms)
}
