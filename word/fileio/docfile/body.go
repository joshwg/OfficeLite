package docfile

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf16"

	"officelite/word"
	"officelite/word/model"
)

// opaqueBlob is the Data of a RunOpaque read from a .doc: the characters
// with their character formatting, so the writer can put them back.
type opaqueBlob struct {
	Kind  string      `json:"k"` // "field", "picture", "shape", "note", "comment"
	Segs  []opaqueSeg `json:"s,omitempty"`
	Flds  [][2]byte   `json:"d,omitempty"` // Fld of each 0x13/0x14/0x15, in order
	Fonts []string    `json:"f,omitempty"` // fonts referenced by Segs[].Chpx
}

// opaqueSeg is a stretch of characters with one CHPX. Font sprms index
// Fonts; sprmCIstd and sprmCPicLocation are removed (Pic carries the
// picture of a 0x01 character).
type opaqueSeg struct {
	Text []uint16 `json:"t"`
	Chpx []byte   `json:"c,omitempty"`
	Pic  []byte   `json:"p,omitempty"`
}

const opaqueFormat = "doc"

// readFields finds field begin/separator/end characters and decides which
// fields are kept as one opaque run and which (spanning paragraphs) are
// flattened into their result text.
func (r *reader) readFields() {
	r.skip = make([]bool, len(r.text))
	r.unitEnd = map[int]int{}
	r.fldAt = map[int][2]byte{}
	// The field descriptors of the main text and of the header, footnote and
	// endnote stories (whose CPs count from the story's start).
	for _, f := range []struct{ fc, lw int }{{fcPlcfFldMom, lwCcpText}, {fcPlcfFldHdr, lwCcpHdd}, {fcPlcfFldFtn, lwCcpFtn}, {fcPlcfFldEdn, lwCcpEdn}} {
		plc := r.fib.blob(r.table, f.fc)
		if len(plc) < 4 {
			continue
		}
		base := r.storyStart(f.lw)
		n := (len(plc) - 4) / 6
		for i := 0; i < n; i++ {
			cp := base + int(u32(plc[4*i:]))
			d := plc[4*(n+1)+2*i:]
			r.fldAt[cp] = [2]byte{d[0], d[1]}
		}
	}
	type open struct{ b, s int }
	type fld struct{ b, s, e, depth int }
	var stack []open
	var all []fld
	for cp, c := range r.text {
		switch c {
		case 0x13:
			stack = append(stack, open{cp, -1})
		case 0x14:
			if len(stack) == 0 {
				r.skip[cp] = true
			} else if stack[len(stack)-1].s < 0 {
				stack[len(stack)-1].s = cp
			}
		case 0x15:
			if len(stack) == 0 {
				r.skip[cp] = true
				continue
			}
			o := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			all = append(all, fld{o.b, o.s, cp, len(stack)})
		}
	}
	for _, o := range stack {
		r.skip[o.b] = true
		if o.s >= 0 {
			r.skip[o.s] = true
		}
	}
	// A field without paragraph marks is one opaque run (with the fields
	// nested in it). A field spanning paragraphs (a table of contents)
	// keeps its result as text between a run holding its begin character,
	// code and separator and one holding its end character; when its code
	// spans paragraphs too, it is flattened to its result.
	r.fieldBegin, r.fieldEnd = map[int]int{}, map[int]bool{}
	sort.Slice(all, func(i, j int) bool { return all[i].b < all[j].b })
	breaks := func(a, b int) bool {
		for cp := a; cp <= b; cp++ {
			if c := r.text[cp]; c == 0x0D || c == 0x07 || (c == 0x0C && r.sedCPs[cp+1]) {
				return true
			}
		}
		return false
	}
	flattened := 0
	var flat, kept []fld
	// Fields nest properly and each list below holds fields none of which
	// is inside another, added in CP order: a field (coming later in CP
	// order) can only be inside a list's last entry, so checking that one
	// keeps a file with many fields from taking quadratic time.
	inside := func(f fld, list []fld, code bool) bool {
		if len(list) == 0 {
			return false
		}
		t := list[len(list)-1]
		end := t.e
		if code && t.s >= 0 {
			end = t.s
		}
		return f.b > t.b && f.e <= end
	}
	var units []fld
	for _, f := range all {
		if inside(f, units, false) || inside(f, flat, false) || inside(f, kept, true) {
			continue
		}
		if !breaks(f.b, f.e) {
			r.unitEnd[f.b] = f.e
			units = append(units, f)
			continue
		}
		codeEnd := f.s
		if codeEnd < 0 {
			codeEnd = f.e
		}
		if breaks(f.b, codeEnd) {
			flattened++
			flat = append(flat, f)
			continue
		}
		r.fieldBegin[f.b] = codeEnd
		r.fieldEnd[f.e] = true
		kept = append(kept, f)
	}
	// Flatten: hide codes of the field and of every field nested in it.
	// The flattened fields are disjoint and in CP order, like all, so one
	// pass finds each field's; the code ranges (nested ones overlap) are
	// summed in a difference array so marking them takes linear time.
	cover := make([]int32, len(r.text)+1)
	j := 0
	for _, f := range all {
		for j < len(flat) && flat[j].e < f.b {
			j++
		}
		if j == len(flat) || f.b < flat[j].b || f.e > flat[j].e {
			continue
		}
		end := f.s
		if end < 0 {
			end = f.e
		}
		cover[f.b]++
		cover[end+1]--
		r.skip[f.e] = true
	}
	depth := int32(0)
	for cp, c := range r.text {
		depth += cover[cp]
		if depth > 0 && c != 0x0D && c != 0x07 {
			r.skip[cp] = true
		}
	}
	if flattened > 0 {
		r.warn(fmt.Sprintf("%d field(s) spanning several paragraphs (such as a table of contents) were converted to plain text.", flattened))
	}
}

// chpAt returns the decoded character formatting of the character at cp.
func (r *reader) chpAt(cp int) *chpInfo {
	ri := findRun(r.chpx, r.cpFc[cp])
	pi := int(r.cpPiece[cp])
	key := [2]int{ri, pi}
	if c, ok := r.chpCache[key]; ok {
		return c
	}
	c := &chpInfo{istd: -1}
	var g []byte
	if ri >= 0 {
		g = append(g, r.chpx[ri].grpprl...)
	}
	g = append(g, r.pieceSprms(pi)...)
	c.grpprl = g
	r.decodeChp(c, g)
	r.chpCache[key] = c
	return c
}

// papAt returns the paragraph properties of the paragraph whose mark is at cp.
func (r *reader) papAt(cp int) (istd int, g []byte) {
	if ri := findRun(r.papx, r.cpFc[cp]); ri >= 0 {
		istd = int(r.papx[ri].istd)
		g = append(g, r.papx[ri].grpprl...)
	}
	return istd, append(g, r.pieceSprms(int(r.cpPiece[cp]))...)
}

// runProps resolves a character's formatting for a paragraph style.
func (r *reader) runProps(c *chpInfo, paraStyle string) (model.RunProps, string) {
	cs := r.styleID(c.istd)
	if c.istd == 10 || (c.istd >= 0 && c.istd < len(r.styles) && r.styles[c.istd] != nil && r.styles[c.istd].sti == 65) {
		cs = ""
	}
	if s := r.doc.Styles.Find(cs); s == nil || s.Type != model.CharacterStyle {
		cs = ""
	}
	base := r.doc.ResolveRun(&model.Paragraph{Style: paraStyle}, &model.Run{Style: cs})
	return resolveToggles(c, base), cs
}

// tableState collects a table's rows while walking paragraphs.
type tableState struct {
	table *model.Table
	cells []*model.TableCell
	cell  *model.TableCell
	rows  []rowTap
}

type rowTap struct {
	row *model.TableRow
	tap []byte
}

// buildBody builds the main document's blocks.
func (r *reader) buildBody() {
	r.doc.Body = r.blocks(0, int(r.fib.lw[lwCcpText]), true)
	if len(r.doc.Body) == 0 {
		r.doc.Body = []model.Block{&model.Paragraph{}}
	}
}

// blocks builds the blocks of CPs [start, end): paragraphs and tables,
// nested tables included (a paragraph's itap is its table depth; the
// cells of a table at depth 2 or more end with sprmPFInnerTableCell and
// its rows with sprmPFInnerTtp). In the main document (main set) a
// section mark (0x0C at a section boundary) ends a paragraph and its
// section.
func (r *reader) blocks(start, end int, main bool) []model.Block {
	var out []model.Block
	var stack []*tableState // stack[d-1] is the open table at depth d
	// pop finishes the innermost open table and puts it in its parent's
	// cell (or the output).
	pop := func() {
		ts := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if ts.cell != nil && len(ts.cell.Blocks) > 0 {
			ts.cells = append(ts.cells, ts.cell)
		}
		if len(ts.cells) > 0 {
			ts.rows = append(ts.rows, rowTap{&model.TableRow{Cells: ts.cells}, nil})
		}
		if len(ts.rows) == 0 {
			return
		}
		r.finishTable(ts)
		if len(stack) == 0 {
			out = append(out, ts.table)
			return
		}
		parent := stack[len(stack)-1]
		if parent.cell == nil {
			parent.cell = &model.TableCell{Span: 1}
		}
		parent.cell.Blocks = append(parent.cell.Blocks, ts.table)
	}
	ps := start
	for cp := start; cp < end && cp < len(r.text); cp++ {
		c := r.text[cp]
		section := main && c == 0x0C && r.sedCPs[cp+1] && cp+1 < end
		if c != 0x0D && c != 0x07 && !section {
			continue
		}
		istd, g := r.papAt(cp)
		var pi papInfo
		r.decodePap(&pi, g)
		itap := 0
		if pi.inTable {
			itap = 1
		}
		if pi.hasItap {
			itap = min(pi.itap, word.DocMaxTableDepth) // a damaged depth could be billions
		}
		para := r.paragraph(ps, cp, istd, &pi)
		if section {
			para.Sect = r.sectEnding(cp + 1)
		}
		ps = cp + 1
		for len(stack) > itap {
			pop()
		}
		if itap <= 0 {
			out = append(out, para)
			continue
		}
		for len(stack) < itap {
			stack = append(stack, &tableState{table: &model.Table{}})
		}
		ts := stack[itap-1]
		rowEnd, cellEnd := pi.ttp, c == 0x07
		if itap > 1 {
			rowEnd, cellEnd = pi.innerTtp, pi.innerCell && !pi.innerTtp
		}
		if rowEnd {
			if ts.cell != nil && len(ts.cell.Blocks) > 0 {
				ts.cells = append(ts.cells, ts.cell)
			}
			ts.rows = append(ts.rows, rowTap{&model.TableRow{Cells: ts.cells}, g})
			ts.cells, ts.cell = nil, nil
			continue
		}
		if ts.cell == nil {
			ts.cell = &model.TableCell{Span: 1}
		}
		ts.cell.Blocks = append(ts.cell.Blocks, para)
		if cellEnd {
			ts.cells = append(ts.cells, ts.cell)
			ts.cell = nil
		}
	}
	for len(stack) > 0 {
		pop()
	}
	return out
}

// paragraph builds the paragraph with text [start, mark) and mark at mark.
func (r *reader) paragraph(start, mark, istd int, pi *papInfo) *model.Paragraph {
	p := &model.Paragraph{Style: r.styleID(istd), Props: pi.props}
	if s := r.doc.Styles.Find(p.Style); s == nil || s.Type != model.ParagraphStyle || s.Default {
		p.Style = ""
	}
	p.Props.List = pi.listRef()
	if p.Props.List != nil && p.Props.List.NumID != 0 && r.doc.Lists[p.Props.List.NumID] == nil {
		p.Props.List = nil
	}
	mc := r.chpAt(mark)
	p.Mark, _ = r.runProps(mc, p.Style)
	p.Runs = r.runs(start, mark, p.Style)
	return p
}

// runs builds the runs of CPs [start, end).
func (r *reader) runs(start, end int, paraStyle string) []model.Run {
	var out []model.Run
	var buf []uint16
	var cur model.Run
	flushText := func() {
		if len(buf) > 0 {
			cur.Kind = model.RunText
			cur.Text = string(utf16.Decode(buf))
			out = append(out, cur)
			buf = buf[:0]
		}
	}
	add := func(run model.Run) {
		flushText()
		out = append(out, run)
	}
	for cp := start; cp < end; cp++ {
		r.commentMarksAt(cp, add)
		if r.skip[cp] {
			continue
		}
		if e, ok := r.unitEnd[cp]; ok && e < end {
			add(r.fieldRun(cp, e, paraStyle))
			cp = e
			continue
		}
		if e, ok := r.fieldBegin[cp]; ok && e < end {
			add(r.fieldCharRun(cp, e, "fieldbegin", paraStyle))
			cp = e
			continue
		}
		if r.fieldEnd[cp] {
			add(r.fieldCharRun(cp, cp, "fieldend", paraStyle))
			continue
		}
		c := r.text[cp]
		chp := r.chpAt(cp)
		props, cs := r.runProps(chp, paraStyle)
		rev := r.revOf(chp)
		run := model.Run{Props: props, Style: cs, Rev: rev}
		if note := r.noteAt[cp]; note != nil && c != 0x02 {
			// A custom mark (an asterisk...) is the reference's own text,
			// with no special character in front of it.
			o := r.simpleOpaque(run, "note", note.Mark, cp)
			o.Opaque.Note = note
			add(o)
			continue
		}
		switch {
		case c == 0x09:
			run.Kind = model.RunTab
			add(run)
		case c == 0x0B:
			run.Kind = model.RunBreak
			add(run)
		case c == 0x0E:
			run.Kind = model.RunColumnBreak
			add(run)
		case c == 0x0C:
			run.Kind = model.RunPageBreak
			add(run)
		case c == 0x01 && chp.spec:
			if chp.fData {
				continue
			}
			if o := r.pictureRun(cp, cp, run); o != nil {
				add(*o)
			}
		case c == 0x08 && chp.spec:
			o := r.simpleOpaque(run, "shape", "", cp)
			if f := r.floatAt(cp); f != nil {
				o.Opaque.Float = f
			} else {
				r.warn("Some floating pictures and drawings can't be shown; they are not kept when saving.")
				o.Text = "[shape]"
			}
			add(o)
		case c == 0x02 && chp.spec:
			if note := r.noteAt[cp]; note != nil {
				o := r.simpleOpaque(run, "note", "", cp)
				o.Opaque.Note = note
				add(o)
			} else if r.inNote {
				o := r.simpleOpaque(run, "notemark", "", cp)
				o.Opaque.NoteMark = true
				add(o)
			} else {
				add(r.simpleOpaque(run, "note", "*", cp))
			}
		case c == 0x05 && chp.spec:
			if cm := r.atn.ref[cp]; cm != nil && !r.inNote {
				add(model.Run{Kind: model.RunOpaque, Opaque: &model.Opaque{Comment: cm, CommentMark: model.CommentRef}})
			}
			// else the mark that starts a comment's own text
		case c < 0x20 && c != 0x1E && c != 0x1F:
			continue
		default:
			switch c {
			case 0x1E:
				c = 0x2011
			case 0x1F:
				c = 0x00AD
			}
			if len(buf) > 0 && (cur.Props != props || cur.Style != cs || !model.SameRev(cur.Rev, rev)) {
				flushText()
			}
			if len(buf) == 0 {
				if n := len(out); n > 0 && out[n-1].Kind == model.RunText && out[n-1].Props == props && out[n-1].Style == cs &&
					model.SameRev(out[n-1].Rev, rev) {
					cur = out[n-1]
					out = out[:n-1]
					buf = utf16.Encode([]rune(cur.Text))
				} else {
					cur = run
				}
			}
			buf = append(buf, c)
		}
	}
	flushText()
	return out
}

// segs collects the opaque segments of CPs [b, e].
func (r *reader) segs(b, e int, blob *opaqueBlob) {
	fontIdx := map[string]int{}
	for i, f := range blob.Fonts {
		fontIdx[f] = i
	}
	for cp := b; cp <= e; cp++ {
		chp := r.chpAt(cp)
		c := r.text[cp]
		if c >= 0x13 && c <= 0x15 {
			fld, ok := r.fldAt[cp]
			if !ok {
				fld = [2]byte{byte(c), 0}
				if c == 0x15 {
					fld[1] = 0x40
				}
			}
			blob.Flds = append(blob.Flds, fld)
		}
		chpx := r.portableChpx(chp.grpprl, blob, fontIdx)
		var pic []byte
		if c == 0x01 && chp.spec && chp.hasPic && !chp.fData {
			pic = r.picData(chp.picLoc)
		}
		n := len(blob.Segs)
		if pic == nil && n > 0 && blob.Segs[n-1].Pic == nil && string(blob.Segs[n-1].Chpx) == string(chpx) {
			blob.Segs[n-1].Text = append(blob.Segs[n-1].Text, c)
			continue
		}
		blob.Segs = append(blob.Segs, opaqueSeg{Text: []uint16{c}, Chpx: chpx, Pic: pic})
	}
}

// portableChpx removes file-specific sprms and makes font sprms index
// blob.Fonts.
func (r *reader) portableChpx(g []byte, blob *opaqueBlob, fontIdx map[string]int) []byte {
	var out grpprl
	eachSprm(g, func(op uint16, a []byte) {
		switch op {
		case sprmCIstd, sprmCPicLocation, 0xCA31, 0xCA57, 0xCA89, sprmCFOle2:
			return
		case sprmCRgFtc0, sprmCRgFtc1, sprmCRgFtc2, sprmCFtcBi, sprmCFtcDefault:
			f := r.font(u16(a))
			i, ok := fontIdx[f]
			if !ok {
				i = len(blob.Fonts)
				blob.Fonts = append(blob.Fonts, f)
				fontIdx[f] = i
			}
			out.w(op, uint16(i))
			return
		}
		out.op(op)
		if op>>13 == 6 {
			out = append(out, byte(len(a)))
		}
		out = append(out, a...)
	})
	return out
}

// picData returns the PICFAndOfficeArtData at offset loc of the Data stream.
func (r *reader) picData(loc uint32) []byte {
	if int(loc)+4 > len(r.data) {
		return nil
	}
	lcb := int(u32(r.data[loc:]))
	if lcb < 0x44 || int(loc)+lcb > len(r.data) {
		return nil
	}
	return append([]byte(nil), r.data[loc:int(loc)+lcb]...)
}

// picSize returns a picture's displayed size in points from its PICF.
func picSize(pic []byte) (w, h float64) {
	if len(pic) < 0x44 {
		return 0, 0
	}
	dxa, dya := float64(u16(pic[28:])), float64(u16(pic[30:]))
	mx, my := float64(u16(pic[32:])), float64(u16(pic[34:]))
	if mx == 0 {
		mx = 1000
	}
	if my == 0 {
		my = 1000
	}
	return dxa * mx / 1000 / 20, dya * my / 1000 / 20
}

func (r *reader) opaqueRun(base model.Run, text string, blob *opaqueBlob) model.Run {
	data, _ := json.Marshal(blob)
	base.Kind = model.RunOpaque
	base.Text = text
	base.Opaque = &model.Opaque{Format: opaqueFormat, Data: data}
	for _, s := range blob.Segs {
		if s.Pic != nil {
			base.Opaque.Width, base.Opaque.Height = picSize(s.Pic)
			break
		}
	}
	return base
}

func (r *reader) simpleOpaque(run model.Run, kind, text string, cp int) model.Run {
	blob := &opaqueBlob{Kind: kind}
	r.segs(cp, cp, blob)
	return r.opaqueRun(run, text, blob)
}

// pictureRun makes the opaque run of an inline picture at cp.
func (r *reader) pictureRun(b, e int, run model.Run) *model.Run {
	blob := &opaqueBlob{Kind: "picture"}
	r.segs(b, e, blob)
	if len(blob.Segs) == 0 || blob.Segs[0].Pic == nil {
		r.warn("Some pictures could not be read and are left out.")
		return nil
	}
	o := r.opaqueRun(run, "[picture]", blob)
	return &o
}

// fieldRun makes the opaque run of the field [b, e]; its text is the
// field result.
func (r *reader) fieldRun(b, e int, paraStyle string) model.Run {
	var res []uint16
	depth, inResult := 0, []bool{}
	firstRes := -1
	ole := false
	for cp := b; cp <= e; cp++ {
		c := r.text[cp]
		switch c {
		case 0x13:
			depth++
			inResult = append(inResult, false)
			continue
		case 0x14:
			if depth > 0 {
				inResult[depth-1] = true
			}
			continue
		case 0x15:
			if depth > 0 {
				depth--
				inResult = inResult[:depth]
			}
			continue
		}
		all := depth > 0
		for _, v := range inResult {
			all = all && v
		}
		if !all {
			continue
		}
		if firstRes < 0 {
			firstRes = cp
		}
		if chp := r.chpAt(cp); c == 0x01 && chp.spec && chp.ole2 {
			ole = true
		}
		if c >= 0x20 || c == 0x09 {
			res = append(res, c)
		}
	}
	fmtCp := b
	if firstRes >= 0 {
		fmtCp = firstRes
	}
	props, cs := r.runProps(r.chpAt(fmtCp), paraStyle)
	run := model.Run{Props: props, Style: cs}
	if ole {
		// An embedded object: keep only its picture.
		for cp := b; cp <= e; cp++ {
			if chp := r.chpAt(cp); r.text[cp] == 0x01 && chp.spec && chp.ole2 && chp.hasPic {
				if o := r.pictureRun(cp, cp, run); o != nil {
					r.warn("Embedded objects are shown as their pictures only.")
					return *o
				}
			}
		}
	}
	blob := &opaqueBlob{Kind: "field"}
	r.segs(b, e, blob)
	text := string(utf16.Decode(res))
	o := r.opaqueRun(run, text, blob)
	o.Opaque.Field = r.fieldInstr(b, e)
	return o
}

// fieldInstr returns the instruction of the field [b, e]: its own code
// characters (nested fields contribute their results).
func (r *reader) fieldInstr(b, e int) string {
	var code []uint16
	depth, inCode := 0, []bool{}
	for cp := b; cp <= e; cp++ {
		switch c := r.text[cp]; c {
		case 0x13:
			depth++
			inCode = append(inCode, true)
		case 0x14:
			if depth > 0 {
				inCode[depth-1] = false
			}
		case 0x15:
			if depth > 0 {
				depth--
				inCode = inCode[:depth]
			}
		default:
			// Top-level code, or the result of a field nested in the code.
			if depth >= 1 && inCode[0] && (depth == 1 || !inCode[depth-1]) && (c >= 0x20 || c == 0x09) {
				code = append(code, c)
			}
		}
	}
	return strings.TrimSpace(string(utf16.Decode(code)))
}

// finishTable applies each row's TAP and computes the grid.
// noEdge marks a cell whose right boundary the row doesn't give.
const noEdge = -1 << 31

func (r *reader) finishTable(ts *tableState) {
	t := ts.table
	type rowGeom struct {
		centers []int
	}
	var geoms []rowGeom
	borders := false
	for ri, rt := range ts.rows {
		row := rt.row
		var centers []int
		var tcs [][]byte
		var shd []string
		var setBrc [][]byte // sprmTSetBrc operands, applied over the TC80 borders
		eachSprm(rt.tap, func(op uint16, a []byte) {
			switch op {
			case sprmTDefTable:
				if len(a) < 1 {
					return
				}
				n := int(a[0])
				if 1+2*(n+1) > len(a) {
					return
				}
				centers = make([]int, n+1)
				for i := range centers {
					centers[i] = int(i16(a[1+2*i:]))
				}
				rest := a[1+2*(n+1):]
				tcs = nil
				for i := 0; i < n && len(rest) >= 20; i++ {
					tcs = append(tcs, rest[:20])
					rest = rest[20:]
				}
			case sprmTDyaRowHeight:
				row.Height = twips(abs(int(i16(a))))
			case sprmTTableHeader:
				row.Header = u8(a) != 0
			case sprmTFCantSplit, sprmTFCantSplit90:
				row.CantSplit = u8(a) != 0
			case sprmTJc90:
				t.Align = tableAlign(u16(a))
			case sprmTJc:
				t.Align = tableAlign(uint16(u8(a)))
			case sprmTIstd:
				// The table style, for the paragraph spacing it gives cells.
				if st := r.doc.Styles.Find(r.styleID(int(u16(a)))); st != nil && st.Type == model.TableStyle {
					t.Style = st.ID
				}
			case sprmTDefTableShd, sprmTDefTableShd2nd, sprmTDefTableShd3rd,
				sprmTDefTableShdRaw, sprmTDefTableShdRaw2, sprmTDefTableShdRaw3:
				off := 0
				switch op {
				case sprmTDefTableShd2nd, sprmTDefTableShdRaw2:
					off = 22
				case sprmTDefTableShd3rd, sprmTDefTableShdRaw3:
					off = 44
				}
				for i := 0; 10*i+10 <= len(a); i++ {
					for len(shd) <= off+i {
						shd = append(shd, "")
					}
					shd[off+i] = shdColor(a[10*i:])
				}
			case sprmTDefTableShd80:
				if shd == nil {
					for i := 0; 2*i+2 <= len(a); i++ {
						shd = append(shd, shd80Color(u16(a[2*i:])))
					}
				}
			case sprmTTableBorders80:
				for i := 0; i < 6 && 4*i+4 <= len(a); i++ {
					if bt := a[4*i+1]; bt != 0 && bt != 0xFF {
						borders = true
					}
				}
			case sprmTTableBorders:
				for i := 0; i < 6 && 8*i+8 <= len(a); i++ {
					if bt := a[8*i+5]; bt != 0 && bt != 0xFF {
						borders = true
					}
				}
			case sprmTVertMerge:
				if len(a) >= 2 {
					if i := int(a[0]); i < len(row.Cells) {
						row.Cells[i].VMerge = vmerge(a[1])
					}
				}
			case sprmTSetBrc:
				setBrc = append(setBrc, a)
			case sprmTVertAlign:
				if len(a) >= 3 {
					for i := int(a[0]); i < int(a[1]) && i < len(row.Cells); i++ {
						row.Cells[i].VAlign = int8(a[2])
					}
				}
			}
		})
		if ri == 0 && len(centers) > 0 {
			t.Indent = twips(centers[0]) // the table's left edge
		}
		// The cells' own borders: the TC80 entries', then exact colors.
		for i, c := range row.Cells {
			if i >= len(tcs) {
				break
			}
			for k := range 4 {
				if b := tcs[i][4+4*k:]; b[1] != 0 && b[1] != 0xFF {
					c.Borders[k] = brc80Border(b)
				}
			}
		}
		for _, a := range setBrc {
			applySetBrc(row.Cells, a)
		}
		// Cell geometry and TC flags; horizontally merged cells fold into the first.
		var cells []*model.TableCell
		var merged []int // right boundary of each kept cell
		for i, c := range row.Cells {
			var tc []byte
			if i < len(tcs) {
				tc = tcs[i]
			}
			right := noEdge
			if i+1 < len(centers) {
				right = centers[i+1]
				c.Width = twips(centers[i+1] - centers[i])
			}
			if i < len(shd) {
				c.Shading = shd[i]
			}
			if tc != nil {
				grf := u16(tc)
				if v := grf >> 5 & 3; v != 0 {
					c.VMerge = vmerge(byte(v))
				}
				if v := int8(grf >> 7 & 3); v != 0 {
					c.VAlign = v
				}
				for k := 0; k < 4; k++ {
					if bt := tc[4+4*k+1]; bt != 0 && bt != 0xFF {
						borders = true
					}
				}
				if h := grf & 3; h >= 2 && len(cells) > 0 {
					prev := cells[len(cells)-1]
					prev.Width += c.Width
					if hasText(c.Blocks) {
						prev.Blocks = append(prev.Blocks, c.Blocks...)
					}
					merged[len(merged)-1] = right
					continue
				}
			}
			cells = append(cells, c)
			merged = append(merged, right)
		}
		row.Cells = cells
		g := rowGeom{}
		if len(centers) > 0 {
			g.centers = []int{centers[0]}
			for _, m := range merged {
				if m != noEdge { // a cell beyond the row's boundaries has no right edge
					g.centers = append(g.centers, m)
				}
			}
		}
		geoms = append(geoms, g)
		t.Rows = append(t.Rows, row)
	}
	t.Borders = borders
	// Grid: every distinct cell boundary.
	set := map[int]bool{}
	for _, g := range geoms {
		for _, x := range g.centers {
			set[x] = true
		}
	}
	var grid []int
	for x := range set {
		grid = append(grid, x)
	}
	sort.Ints(grid)
	for i := 1; i < len(grid); i++ {
		t.Columns = append(t.Columns, twips(grid[i]-grid[i-1]))
	}
	for ri, row := range t.Rows {
		g := geoms[ri]
		for ci, c := range row.Cells {
			c.Span = 1
			if ci+1 < len(g.centers) {
				l, rt := g.centers[ci], g.centers[ci+1]
				n := 0
				for _, x := range grid {
					if x > l && x <= rt {
						n++
					}
				}
				if n > 1 {
					c.Span = n
				}
			}
			if len(c.Blocks) == 0 {
				c.Blocks = []model.Block{&model.Paragraph{}}
			}
		}
	}
}

func hasText(blocks []model.Block) bool {
	has := false
	model.WalkBlocks(blocks, func(p *model.Paragraph) bool {
		if len(p.Runs) > 0 {
			has = true
		}
		return !has
	})
	return has
}

func vmerge(v byte) int8 {
	switch v {
	case 3: // first cell of a vertical merge
		return 1
	case 1, 2: // merged with the cell above
		return 2
	}
	return 0
}

func tableAlign(jc uint16) model.Align {
	switch jc {
	case 1:
		return model.AlignCenter
	case 2:
		return model.AlignRight
	}
	return model.AlignUnset
}
