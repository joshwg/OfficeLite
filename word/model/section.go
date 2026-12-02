// Sections. A document is split into sections, each with its own page
// setup, columns, headers and footers and page numbering. As in a .docx,
// a section's properties are stored at its end: a body paragraph whose
// Sect is set ends a section (its mark is the section break), and the
// Document's own Section holds the last section's properties. Deleting a
// section break's paragraph mark merges the two sections, and the
// following section's properties win, as in Word.

package model

// SectionBreak is how a section starts.
type SectionBreak int8

const (
	BreakNextPage   SectionBreak = iota // on a new page (Word's default)
	BreakContinuous                     // on the same page
	BreakEvenPage                       // on the next even page
	BreakOddPage                        // on the next odd page
	BreakNextColumn                     // in the next column
)

// BreakNames are the .docx w:type values of the break kinds.
var BreakNames = [...]string{"nextPage", "continuous", "evenPage", "oddPage", "nextColumn"}

// BreakLabels are the names Word shows for section breaks with
// formatting marks on ("Section Break (Next Page)").
var BreakLabels = [...]string{"Next Page", "Continuous", "Even Page", "Odd Page", "Next Column"}

// Columns are a section's text columns.
type Columns struct {
	Count int     // 0 or 1: one column
	Space float64 // space between equal columns, points (0 = 36)
	// Widths and Spaces are the widths of unequal columns and the space
	// after each (nil: equal columns).
	Widths, Spaces []float64
	Separator      bool // a line between columns
}

// N is the number of columns (at least 1).
func (c *Columns) N() int {
	if len(c.Widths) > 1 {
		return len(c.Widths)
	}
	return max(c.Count, 1)
}

// Layout returns the left offset and width of each column within a text
// area width wide.
func (c *Columns) Layout(width float64) (x, w []float64) {
	n := c.N()
	if n == 1 {
		return []float64{0}, []float64{width}
	}
	if len(c.Widths) == n {
		total := 0.0
		for i, cw := range c.Widths {
			total += cw
			if i < n-1 && i < len(c.Spaces) {
				total += c.Spaces[i]
			}
		}
		k := 1.0
		if total > 0 {
			k = width / total // the columns fill the text area
		}
		pos := 0.0
		for i, cw := range c.Widths {
			x, w = append(x, pos), append(w, cw*k)
			pos += cw * k
			if i < len(c.Spaces) {
				pos += c.Spaces[i] * k
			}
		}
		return x, w
	}
	sp := c.Space
	if sp <= 0 {
		sp = 36
	}
	cw := max((width-sp*float64(n-1))/float64(n), 18)
	for i := range n {
		x, w = append(x, float64(i)*(cw+sp)), append(w, cw)
	}
	return x, w
}

// Section is one section's properties.
type Section struct {
	Page PageSetup
	// HF holds the section's headers and footers. In every section but the
	// first a nil header or footer is linked to the previous section's
	// (Word's "Link to Previous"); see Document.HeaderFor. HF.EvenOdd is
	// a document setting, kept in the last section (Document.HF).
	HF      HeadersFooters
	Break   SectionBreak
	Columns Columns
	// PageNumStart restarts page numbering at the section's first page
	// when PageNumRestart is set; PageNumFormat is the number format of
	// PAGE fields in the section ("" = decimal; see FormatNumber).
	PageNumRestart bool
	PageNumStart   int
	PageNumFormat  string
	// TitlePage etc. live in HF. DocxXML is the original <w:sectPr>
	// content of a section read from .docx, so the writer keeps the
	// properties the model doesn't cover (line numbering, page borders...).
	DocxXML string
}

// Clone deep-copies the section (headers and footers included).
func (s *Section) Clone() *Section {
	c := *s
	c.HF = s.HF.Clone()
	c.Columns.Widths = append([]float64(nil), s.Columns.Widths...)
	c.Columns.Spaces = append([]float64(nil), s.Columns.Spaces...)
	return &c
}

// Sections lists the document's sections in order: those ended by body
// paragraphs (Paragraph.Sect), then the last one (&d.Section).
func (d *Document) Sections() []*Section {
	var out []*Section
	for _, b := range d.Body {
		if p, ok := b.(*Paragraph); ok && p.Sect != nil {
			out = append(out, p.Sect)
		}
	}
	return append(out, &d.Section)
}

// HeaderFor returns the header (or footer) of a kind shown in section i
// of secs (see Sections): the section's own or, when it has none, the
// nearest previous section's, as Word links headers to the previous
// section's.
func HeaderFor(secs []*Section, i int, kind HFKind, footer bool) *HeaderFooter {
	for ; i >= 0; i-- {
		if h := *secs[i].HF.Slot(kind, footer); h != nil {
			return h
		}
	}
	return nil
}

// AnyHF reports whether any section has a header or footer.
func AnyHF(secs []*Section) bool {
	for _, s := range secs {
		if s.HF.Any() {
			return true
		}
	}
	return false
}

// AllHF calls f for the headers and footers of every section.
func (d *Document) AllHF(f func(hf *HeaderFooter)) {
	for _, s := range d.Sections() {
		s.HF.All(f)
	}
}

// InsertSectionBreak ends the section at the caret's paragraph with a
// section break: the text before the caret ends a section with the
// current section's properties and headers, and the rest stays in the
// current section, which now starts with a break of kind k and shows the
// headers through the link to the previous section, as in Word. Inside a
// table nothing happens.
func (e *Editor) InsertSectionBreak(k SectionBreak) {
	defer e.Op("Section Break")()
	if e.locs[e.Sel.Caret.Para].Cell != nil {
		return
	}
	from, to := e.span()
	end := e.sectionEnd(to)
	if end >= 0 {
		to = end // the section's properties change with its blocks
	}
	saved := e.Doc.Section
	e.edit("insert", from, to, false, func() {
		p := e.deleteSelection()
		cur := &e.Doc.Section
		if end >= 0 {
			cur = e.Doc.Body[e.sectionEnd(e.locs[p.Para].Top)].(*Paragraph).Sect
		}
		q := e.splitPara(p)
		first := e.locs[q.Para-1].P
		first.Sect = cur.Clone()
		first.Sect.HF = cur.HF
		first.Sect.HF.EvenOdd = false
		cur.Break = k
		cur.HF = HeadersFooters{TitlePage: cur.HF.TitlePage, EvenOdd: cur.HF.EvenOdd}
		e.Sel = Selection{q, q}
	})
	if end < 0 && len(e.undo) > 0 {
		e.undo[len(e.undo)-1].sect = &saved
	}
}

// sectionEnd returns the index of the body paragraph that ends the
// section holding body block i, or -1 for the last section.
func (e *Editor) sectionEnd(i int) int {
	for ; i < len(e.Doc.Body); i++ {
		if p, ok := e.Doc.Body[i].(*Paragraph); ok && p.Sect != nil {
			return i
		}
	}
	return -1
}

// ChangeSections runs f, which changes the sections' properties without
// touching the text: their headers and footers (adding, removing, linking
// or unlinking them, Different First Page or Odd & Even) or their page
// numbering, as one undoable step named label. The step keeps copies of
// the section-ending paragraphs (which hold the earlier sections), of
// the last section, and of the styles (a new header adds the "header"
// style; see HFStyleID).
func (e *Editor) ChangeSections(label string, f func()) {
	defer e.Op(label)()
	from, to := 0, -1
	for i, b := range e.Doc.Body {
		if p, ok := b.(*Paragraph); ok && p.Sect != nil {
			if to < 0 {
				from = i
			}
			to = i
		}
	}
	last := e.Doc.Section.Clone()
	e.edit("format", from, to, true, f)
	e.undo[len(e.undo)-1].sect = last
	e.all = true // headers and numbering are laid out apart from the blocks the step holds
}

// UnlinkHeader gives section i of the document (see Sections) a header
// (or footer) of kind of its own: a copy of the one it shows through
// Link to Previous, or an empty one, and returns it. A section that
// already has its own is left as it is; there is none (nil) when the
// document has no section i.
func (d *Document) UnlinkHeader(i int, kind HFKind, footer bool) *HeaderFooter {
	secs := d.Sections()
	if i < 0 || i >= len(secs) {
		return nil
	}
	slot := secs[i].HF.Slot(kind, footer)
	if *slot != nil {
		return *slot
	}
	if i > 0 {
		if prev := HeaderFor(secs, i-1, kind, footer); prev != nil {
			// A part of its own when saved; Part names the part copied,
			// whose relationships its pictures and drawings refer to.
			c := &HeaderFooter{Blocks: CopyBlocks(prev.Blocks), Part: prev.Part}
			*slot = c
			return c
		}
	}
	return d.NewHeaderFooterIn(&secs[i].HF, kind, footer)
}

// LinkHeader links section i's header (or footer) of kind to the
// previous section's (Word's Link to Previous), dropping its own; the
// first section has no previous one and keeps its own, and a section
// the document doesn't have is ignored.
func (d *Document) LinkHeader(i int, kind HFKind, footer bool) {
	if secs := d.Sections(); i > 0 && i < len(secs) {
		*secs[i].HF.Slot(kind, footer) = nil
	}
}

// HeaderLinked reports whether section i shows the previous section's
// header (or footer) of kind, having none of its own.
func (d *Document) HeaderLinked(i int, kind HFKind, footer bool) bool {
	secs := d.Sections()
	return i > 0 && i < len(secs) && *secs[i].HF.Slot(kind, footer) == nil
}

// Margins are a page's four margins, in points.
type Margins struct{ Top, Bottom, Left, Right float64 }

// Margins returns the page's margins.
func (p PageSetup) Margins() Margins {
	return Margins{Top: p.MarginTop, Bottom: p.MarginBottom, Left: p.MarginLeft, Right: p.MarginRight}
}

// SetMargins sets the page's margins.
func (p *PageSetup) SetMargins(m Margins) {
	p.MarginTop, p.MarginBottom, p.MarginLeft, p.MarginRight = m.Top, m.Bottom, m.Left, m.Right
}

// MarginPreset is one of the margin settings Word's Layout > Margins
// gallery offers.
type MarginPreset struct {
	Name string
	Margins
}

// MarginPresets are Word's preset margins (Mirrored, which needs mirror
// margins, is left out): Normal is Word's default, 1" all round.
var MarginPresets = []MarginPreset{
	{"Normal", Margins{72, 72, 72, 72}},
	{"Narrow", Margins{36, 36, 36, 36}},
	{"Moderate", Margins{72, 72, 54, 54}},
	{"Wide", Margins{72, 72, 144, 144}},
	{"Office 2003 Default", Margins{72, 72, 90, 90}},
}

// SelectedSections returns the indexes (into Document.Sections) of the
// first and last sections the selection touches.
func (e *Editor) SelectedSections() (first, last int) {
	from, to := e.span()
	for i, b := range e.Doc.Body {
		if i >= to {
			break
		}
		if p, ok := b.(*Paragraph); ok && p.Sect != nil {
			if i < from {
				first++
			}
			last++
		}
	}
	return first, last
}

// SetMargins sets the margins of sections first to last (indexes into
// Document.Sections) as one undoable step; indexes past the document's
// sections are ignored.
func (e *Editor) SetMargins(first, last int, m Margins) {
	e.ChangePages("Margins", first, last, func(s *Section) { s.Page.SetMargins(m) })
}

// PaperSize is one of the paper sizes Word's Layout > Size gallery
// offers, portrait (Width ≤ Height), in points.
type PaperSize struct {
	Name          string
	Width, Height float64
}

// PaperSizes are Word's common paper sizes, Letter (its US default) first.
var PaperSizes = []PaperSize{
	{"Letter", 612, 792},
	{"Legal", 612, 1008},
	{"Executive", 522, 756},
	{"Tabloid", 792, 1224},
	{"A3", 841.9, 1190.55},
	{"A4", 595.3, 841.9},
	{"A5", 419.55, 595.3},
	{"B5 (JIS)", 515.9, 728.5},
}

// Size is the page's size as portrait: the shorter side as the width.
func (p PageSetup) Size() (w, h float64) {
	return min(p.Width, p.Height), max(p.Width, p.Height)
}

// SameSize reports whether the page is w × h (portrait, points) either
// way round, to within a point (sizes are stored in twips, and A sizes
// are metric).
func (p PageSetup) SameSize(w, h float64) bool {
	pw, ph := p.Size()
	near := func(a, b float64) bool { return a-b < 1 && b-a < 1 }
	return near(pw, min(w, h)) && near(ph, max(w, h))
}

// SetSize makes the page w × h (portrait, points), keeping its
// orientation: a landscape page gets the longer side across.
func (p *PageSetup) SetSize(w, h float64) {
	w, h = min(w, h), max(w, h)
	if p.Landscape {
		w, h = h, w
	}
	p.Width, p.Height = w, h
}

// SetLandscape turns the page to landscape (or portrait). As in Word, a
// turned page swaps its width and height and turns its margins with it:
// the top and left margins trade places, as do the bottom and right, so
// turning it back restores them.
func (p *PageSetup) SetLandscape(on bool) {
	if p.Landscape == on {
		return
	}
	p.Landscape = on
	if (p.Width > p.Height) != on {
		p.Width, p.Height = p.Height, p.Width
	}
	p.MarginTop, p.MarginLeft = p.MarginLeft, p.MarginTop
	p.MarginBottom, p.MarginRight = p.MarginRight, p.MarginBottom
}

// ColumnPreset is one of the layouts Word's Layout > Columns gallery
// offers.
type ColumnPreset struct {
	Name string
	// N is the number of columns; Narrow, when set, is which column (0
	// first, 1 last) is half as wide as the other, of two (Word's Left and
	// Right).
	N      int
	Narrow int
}

// ColumnPresets are Word's Columns gallery: One, Two, Three, Left (a
// narrow column on the left) and Right.
var ColumnPresets = []ColumnPreset{
	{"One", 1, -1}, {"Two", 2, -1}, {"Three", 3, -1}, {"Left", 2, 0}, {"Right", 2, 1},
}

// Columns returns the preset's layout for a text area width wide: equal
// columns, or for Left and Right one column half as wide as the other,
// with Word's 0.5" between.
func (c ColumnPreset) Columns(width float64) Columns {
	if c.Narrow < 0 {
		if c.N <= 1 {
			return Columns{}
		}
		return Columns{Count: c.N, Space: 36}
	}
	narrow := (width - 36) / 3
	ws := []float64{narrow, 2 * narrow}
	if c.Narrow == 1 {
		ws[0], ws[1] = ws[1], ws[0]
	}
	return Columns{Count: 2, Space: 36, Widths: ws, Spaces: []float64{36, 0}}
}

// Is reports whether columns c (in a text area width wide) are the
// preset's layout.
func (c ColumnPreset) Is(cols Columns) bool {
	if cols.N() != max(c.N, 1) {
		return false
	}
	if c.Narrow < 0 {
		return len(cols.Widths) == 0
	}
	if len(cols.Widths) != 2 {
		return false
	}
	a, b := cols.Widths[0], cols.Widths[1]
	if c.Narrow == 1 {
		a, b = b, a
	}
	return a < b*0.75 // the narrow one is clearly narrower
}

// ChangePages runs f on the page setup of sections first to last
// (indexes into Document.Sections; those past the end are ignored) as one
// undoable step named label.
func (e *Editor) ChangePages(label string, first, last int, f func(s *Section)) {
	e.ChangeSections(label, func() {
		secs := e.Doc.Sections()
		for i := max(first, 0); i <= last && i < len(secs); i++ {
			f(secs[i])
		}
	})
}
