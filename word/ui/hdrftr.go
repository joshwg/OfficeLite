// Editing headers and footers, as in Word: double-click the top or bottom
// margin of a page to edit its header or footer (the body dims and a
// Header & Footer bar shows); Esc, Close or a double-click in the body
// goes back. While a header is edited d.ed is an editor over a document
// holding the header's blocks (model.Document.SubDocument) and d.hf.view
// lays it out where it shows on the page, for the caret and hit testing.
//
// Footnotes, endnotes and text boxes are edited the same way (notes.go):
// d.hf.story says which kind of story is edited.

package ui

import (
	"image"
	"math"
	"strconv"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"officelite/common/colors"
	"officelite/common/gui"
	wl "officelite/word/layout"
	"officelite/word/model"
)

// storyKind is the kind of story edited apart from the body.
type storyKind int8

const (
	storyHF   storyKind = iota // a header or footer
	storyNote                  // a footnote or endnote (notes.go)
	storyBox                   // a text box (notes.go)
)

// hfEdit is the state of editing a story other than the body: a header
// or footer, a note or a text box.
type hfEdit struct {
	on     bool
	story  storyKind
	page   int // page whose header/footer is edited (a note's or box's first page)
	footer bool
	kind   model.HFKind
	hf     *model.HeaderFooter // the header or footer edited (storyHF)
	note   *model.Note         // the note edited (storyNote)
	box    *model.Floating     // the text box edited (storyBox)
	blocks *[]model.Block      // where the story's blocks live in the document
	view   *wl.Engine          // the edited story laid out on its page
	body   *model.Editor       // the body's editor, while d.ed edits the story
	synced int                 // story editor version synced into the document
	eds    map[any]*model.Editor

	pageNum, numPages, pageOf, fmtNums, firstPg, oddEven, linkPrev, gotoOther, closeBtn widget.Clickable
	nums                                                                                pageNumDialog // Format Page Numbers (pagenum.go)
}

// editingHF reports whether a header or footer (not a note or text box)
// is being edited.
func (d *window) editingHF() bool { return d.hf.on && d.hf.story == storyHF }

// bodyEd is the body's editor (d.ed unless a header is being edited).
func (d *window) bodyEd() *model.Editor {
	if d.hf.on {
		return d.hf.body
	}
	return d.ed
}

// ceng is the engine positions of d.ed are laid out in: the header's view
// while editing one, else the page layout.
func (d *window) ceng() *wl.Engine {
	if d.hf.on && d.hf.view != nil {
		return d.hf.view
	}
	return d.eng
}

// enterHF starts editing the header (or footer) shown on page i, creating
// it when the page has none.
func (d *window) enterHF(i int, footer bool) {
	if d.hf.on {
		d.exitHF()
	}
	doc := d.doc
	hfs, kind := d.eng.PageHF(i) // the page's section's
	hf := d.eng.PageHeader(i, footer)
	if hf == nil {
		n := len(doc.Styles.Styles)
		hf = doc.NewHeaderFooterIn(hfs, kind, footer)
		d.ed.Version++ // a change to save
		d.eng.Invalidate(nil, len(doc.Styles.Styles) != n)
	}
	d.enterStory(storyHF, hf, &hf.Blocks, i)
	d.hf.footer, d.hf.kind, d.hf.hf = footer, kind, hf
	d.eng.InvalidateHF()
	d.edited()
}

// enterStory starts editing a story other than the body whose blocks
// are *blocks, keyed by its header, note or text box (each keeps its own
// editor, and so its undo history, for the session), shown first on page
// i. The caller sets the story's own fields and lays it out.
func (d *window) enterStory(k storyKind, key any, blocks *[]model.Block, i int) {
	doc := d.doc
	if len(*blocks) == 0 {
		// The editor keeps the paragraph the sub-document starts with, so
		// the story must hold that very paragraph.
		*blocks = []model.Block{&model.Paragraph{}}
	}
	if d.hf.eds == nil {
		d.hf.eds = map[any]*model.Editor{}
	}
	ed := d.hf.eds[key]
	if ed == nil {
		ed = model.NewEditor(doc.SubDocument(*blocks))
		ed.Author = d.ed.Author
		d.hf.eds[key] = ed
	}
	sub := ed.Doc
	sub.Styles, sub.Lists, sub.Body = doc.Styles, doc.Lists, *blocks
	sub.TrackChanges = doc.TrackChanges
	ed.Doc.Page = doc.Page
	h := &d.hf
	h.on, h.story, h.page, h.blocks, h.body, h.synced = true, k, i, blocks, d.ed, ed.Version
	h.hf, h.note, h.box, h.footer, h.kind = nil, nil, nil, false, model.HFDefault
	d.ed = ed
	d.ed.SetCaret(model.Pos{}, false)
	d.painterOff()
	d.laidOut = -1
}

// exitHF goes back to editing the body.
func (d *window) exitHF() {
	if !d.hf.on {
		return
	}
	d.hfSync()
	d.ed = d.hf.body
	h := &d.hf
	h.on, h.view, h.body, h.blocks, h.hf, h.note, h.box = false, nil, nil, nil, nil, nil, nil
	d.laidOut = -1
	d.edited()
}

// hfSync copies header edits into the document; it runs before every
// layout while a header is edited.
func (d *window) hfSync() {
	if !d.hf.on {
		return
	}
	sub := d.ed.Doc
	*d.hf.blocks = sub.Body
	d.doc.Styles, d.doc.Lists = sub.Styles, sub.Lists
	if d.ed.Version != d.hf.synced {
		d.hf.synced = d.ed.Version
		d.hf.body.Version++ // the document changed
	}
	d.eng.InvalidateHF()
}

// hfAfterLayout lays the edited story out on its page again.
func (d *window) hfAfterLayout() {
	if !d.hf.on {
		return
	}
	if d.hf.story != storyHF {
		d.storyAfterLayout() // notes.go
		return
	}
	i := min(d.hf.page, len(d.eng.Pages)-1)
	d.hf.page = i
	d.hf.view = d.eng.EditView(i, d.hf.footer, d.ed.Doc)
}

// hfPress handles a press in the page view for headers and footers and
// reports whether it consumed it: a double-click in a page's top or
// bottom margin edits its header or footer; while editing, presses in the
// body do nothing and a double-click there returns to the body.
func (d *window) hfPress(p f32.Point, clicks int) bool {
	v := &d.v
	if v.scale == 0 || len(d.eng.Pages) == 0 {
		return false
	}
	y := v.scrollY + float64(p.Y)/v.scale
	page, py := d.eng.PageAt(y)
	footer, inHF := d.eng.InHFArea(page, py)
	if consumed, handled := d.storyPress(p); handled { // notes.go
		return consumed
	}
	if !d.hf.on {
		if clicks == 2 && inHF {
			d.enterHF(page, footer)
			d.relayout()
			d.ed.SetCaret(d.viewPos(p), false)
			v.clicks = 0
			return true
		}
		return false
	}
	if !inHF {
		if clicks == 2 {
			d.exitHF()
			d.relayout()
			d.ed.SetCaret(d.viewPos(p), false)
			v.clicks = 0
		}
		return true
	}
	if page != d.hf.page || footer != d.hf.footer {
		d.enterHF(page, footer)
		d.relayout()
	}
	return false
}

// hfInsertPageXofY inserts "Page X of Y" (PAGE and NUMPAGES fields) at
// the caret in the header or footer being edited, entering the footer of
// the caret's page when none is.
func (d *window) hfInsertPageXofY() {
	if !d.hf.on {
		d.enterHF(d.eng.PageOfPos(d.ed.Sel.Caret), true)
	}
	defer d.ed.Op("Page X of Y")()
	d.ed.InsertText("Page ")
	d.hfInsertField(model.FieldPage)
	d.ed.InsertText(" of ")
	d.hfInsertField(model.FieldNumPages)
}

// hfInsertField inserts a field (PAGE, NUMPAGES) at the caret in the
// header or footer being edited, entering the footer of the caret's page
// when none is.
func (d *window) hfInsertField(instr string) {
	if !d.hf.on {
		d.enterHF(d.eng.PageOfPos(d.ed.Sel.Caret), true)
	}
	v, _ := d.eng.PageFieldValue(d.hf.page, instr)
	d.ed.InsertSimpleField(instr, v)
	d.edited()
}

// hfStructure runs f, a change to the sections' headers and footers, as
// one undoable step of the body named label, then lays the pages out
// again; while a header is edited it is left first, and the header the
// same page then shows is edited again.
func (d *window) hfStructure(label string, f func()) {
	d.changeSections(func() { d.ed.ChangeSections(label, f) })
}

// changeSections runs change, which changes the sections' properties
// through the body editor (d.ed once header editing is left), then lays
// the document out again and goes back to the header or footer being
// edited.
func (d *window) changeSections(change func()) {
	editing, page, footer := d.hf.on && d.hf.story == storyHF, d.hf.page, d.hf.footer
	d.exitHF()
	change()
	d.eng.InvalidateHF()
	d.laidOut = -1
	d.relayout()
	if editing && len(d.eng.Pages) > 0 {
		d.enterHF(min(page, len(d.eng.Pages)-1), footer) // new margins can take pages away
	}
	d.edited()
}

// hfPage is the page whose headers the Header & Footer commands work on:
// the one being edited, else the caret's.
func (d *window) hfPage() int {
	if d.hf.on {
		return d.hf.page
	}
	return d.eng.PageOfPos(d.bodyEd().Sel.Caret)
}

// setHFSwitch turns Different First Page (for the page's section) or
// Different Odd & Even Pages (for the document) on or off, undoably.
func (d *window) setHFSwitch(first bool, on bool) {
	if first {
		hfs, _ := d.eng.PageHF(d.hfPage()) // per section
		d.hfStructure("Different First Page", func() { hfs.TitlePage = on })
	} else {
		d.hfStructure("Different Odd & Even Pages", func() { d.doc.HF.EvenOdd = on })
	}
}

// pageSection is the index of page i's section (model.Document.Sections).
func (d *window) pageSection(i int) int {
	if i < 0 || i >= len(d.eng.Pages) {
		return 0
	}
	return d.eng.Pages[i].Section
}

// setLinkToPrevious links the header (or footer) being edited to the
// previous section's, dropping the section's own, or unlinks it, giving
// the section a copy of its own to change (Word's Link to Previous).
func (d *window) setLinkToPrevious(link bool) {
	if !d.hf.on {
		return
	}
	sec, footer := d.pageSection(d.hf.page), d.hf.footer
	_, kind := d.eng.PageHF(d.hf.page)
	if sec == 0 || d.doc.HeaderLinked(sec, kind, footer) == link {
		return
	}
	d.hfStructure("Link to Previous", func() {
		if link {
			d.doc.LinkHeader(sec, kind, footer)
		} else {
			d.doc.UnlinkHeader(sec, kind, footer)
		}
	})
}

// removeHF deletes the header (or footer) of the kind the caret's page
// shows, undoably.
func (d *window) removeHF(footer bool) {
	page := d.hfPage()
	hfs, kind := d.eng.PageHF(page)
	shown := d.eng.PageHeader(page, footer)
	if shown == nil {
		return
	}
	label := "Remove Header"
	if footer {
		label = "Remove Footer"
	}
	d.exitHF() // the header being edited goes
	d.hfStructure(label, func() {
		if slot := hfs.Slot(kind, footer); *slot != nil {
			*slot = nil
			return
		}
		// The page's section links to an earlier one's: remove it where it
		// is defined, as Word does for linked sections.
		for _, sec := range d.doc.Sections() {
			for _, k := range []model.HFKind{model.HFDefault, model.HFFirst, model.HFEven} {
				if p := sec.HF.Slot(k, footer); *p == shown {
					*p = nil
				}
			}
		}
	})
}

// hfBar is the Header & Footer bar shown while a header or footer is
// edited (nothing otherwise).
func (d *window) hfBar(gtx layout.Context) layout.Dimensions {
	if !d.editingHF() {
		return layout.Dimensions{}
	}
	h := &d.hf
	th := d.th
	for h.pageNum.Clicked(gtx) {
		d.hfInsertField(model.FieldPage)
	}
	for h.numPages.Clicked(gtx) {
		d.hfInsertField(model.FieldNumPages)
	}
	for h.pageOf.Clicked(gtx) {
		d.hfInsertPageXofY()
	}
	for h.fmtNums.Clicked(gtx) {
		d.openPageNumbers() // pagenum.go
	}
	sec := d.pageSection(h.page)
	_, kind := d.eng.PageHF(h.page)
	linked := d.doc.HeaderLinked(sec, kind, h.footer)
	for h.linkPrev.Clicked(gtx) {
		d.setLinkToPrevious(!linked)
	}
	secHF, _ := d.eng.PageHF(h.page)
	for h.firstPg.Clicked(gtx) {
		d.setHFSwitch(true, !secHF.TitlePage)
	}
	for h.oddEven.Clicked(gtx) {
		d.setHFSwitch(false, !d.doc.HF.EvenOdd)
	}
	for h.gotoOther.Clicked(gtx) {
		d.enterHF(h.page, !h.footer)
	}
	for h.closeBtn.Clicked(gtx) {
		d.exitHF()
	}
	if !h.on {
		return layout.Dimensions{}
	}
	ht := gtx.Dp(34)
	w := gtx.Constraints.Max.X
	gtx.Constraints = layout.Exact(image.Pt(w, ht))
	gui.FillRect(gtx.Ops, image.Rect(0, 0, w, ht), th.AccentTint)
	gui.HLine(gtx.Ops, 0, w, ht-1, 1, gui.ChromeLine)
	what := "Header"
	other := "Go to Footer"
	if h.footer {
		what, other = "Footer", "Go to Header"
	}
	switch h.kind {
	case model.HFFirst:
		what = "First Page " + what
	case model.HFEven:
		what = "Even Page " + what
	default:
		if d.doc.HF.EvenOdd {
			what = "Odd Page " + what
		}
	}
	if sec > 0 {
		what += " - Section " + strconv.Itoa(sec+1)
	}
	k := &gui.RibbonKit{Th: th}
	text := func(b *widget.Clickable, label string, checked bool) layout.FlexChild {
		return layout.Rigid(k.Text(b, label, checked))
	}
	check := func(b *widget.Clickable, label string, on bool) layout.FlexChild {
		mark := "☐ "
		if on {
			mark = "☑ "
		}
		return text(b, mark+label, false)
	}
	linkCheck := layout.Rigid(layout.Spacer{}.Layout) // the first section has nothing to link to
	if sec > 0 {
		linkCheck = check(&h.linkPrev, "Link to Previous", linked)
	}
	return layout.Inset{Left: 10, Right: 10, Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(th.Label(13, "Header & Footer", th.AccentDark, font.SemiBold).Layout),
			layout.Rigid(layout.Spacer{Width: 10}.Layout),
			layout.Rigid(th.Label(12, "Editing: "+what, gui.MutedText, font.Normal).Layout),
			layout.Rigid(layout.Spacer{Width: 6}.Layout),
			layout.Rigid(gui.ToolSeparator),
			text(&h.pageNum, "# Page Number", false),
			text(&h.numPages, "Number of Pages", false),
			text(&h.pageOf, "Page X of Y", false),
			text(&h.fmtNums, "Format Page Numbers…", false),
			layout.Rigid(gui.ToolSeparator),
			check(&h.firstPg, "Different First Page", secHF.TitlePage),
			check(&h.oddEven, "Different Odd & Even Pages", d.doc.HF.EvenOdd),
			linkCheck,
			layout.Rigid(gui.ToolSeparator),
			text(&h.gotoOther, other, false),
			layout.Flexed(1, layout.Spacer{}.Layout),
			text(&h.closeBtn, "Close Header and Footer", false),
		)
	})
}

var (
	hfSelColor = colors.RGBA(0x80, 0x60, 0xE0, 0x50)
	findColor  = colors.RGBA(0xFF, 0xD7, 0x00, 0x70)
	findCur    = colors.RGBA(0xFF, 0x8C, 0x00, 0x80)
	hfTagBG    = colors.RGB(0xDDE4F0)
	hfTagText  = colors.RGB(0x2B579A)
)

// drawPageExtras draws over page pg (at the current origin): the find
// matches, and while a header is edited its selection and the Header /
// Footer tags.
func (d *window) drawPageExtras(gtx layout.Context, pg *wl.Page) {
	s := d.v.scale
	px := func(v float64) int { return int(math.Round(v * s)) }
	rect := func(r wl.Rect) image.Rectangle {
		return image.Rect(px(r.X0), px(r.Y0), max(px(r.X1), px(r.X0)+1), max(px(r.Y1), px(r.Y0)+1))
	}
	eng := d.ceng()
	if pg.Index < len(eng.Pages) {
		cpg := eng.Pages[pg.Index]
		d.drawComments(gtx, eng, cpg, rect)
		d.drawMatches(gtx, eng, cpg, rect)
		d.drawSpelling(gtx, eng, cpg, s)
		d.drawGhost(gtx, eng, cpg, s)
		if d.hf.on && (pg.Index == d.hf.page || !d.editingHF()) && !d.ed.Sel.Empty() {
			a, b := d.ed.Sel.Ordered()
			for _, r := range eng.SelectionRects(cpg, a, b) {
				gui.FillRect(gtx.Ops, rect(r), hfSelColor)
			}
		}
	}
	if !d.editingHF() {
		return
	}
	// Tags at the left of the boundaries, as Word labels them.
	tag := func(label string, y int, above bool) {
		gtx := gtx
		gtx.Constraints.Min = image.Point{}
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, d.th.Label(11, label, hfTagText, font.Normal).Layout)
		call := m.Stop()
		if above {
			y -= dims.Size.Y
		}
		o := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		gui.FillRect(gtx.Ops, image.Rectangle{Max: dims.Size}, hfTagBG)
		call.Add(gtx.Ops)
		o.Pop()
	}
	names := [3]string{"", "First Page ", "Even Page "}
	_, k := d.eng.PageHF(pg.Index)
	pre := names[k]
	if k == model.HFDefault && d.doc.HF.EvenOdd {
		pre = "Odd Page "
	}
	tag(pre+"Header", px(pg.BodyTop)+1, false)
	tag(pre+"Footer", px(pg.BodyBottom), true)
}
