// Command wordsample writes Samples/word/Layout-Tables-Notes.docx (and,
// with -doc, the .doc): a document made through the editor's commands
// that shows the Layout tab's page setup (landscape, paper size,
// columns, column and section breaks), the Table tab's commands (merged
// and split cells, borders, cell alignment, a header row repeated on
// each page, table styles, Table Properties), Borders and Shading on a
// paragraph, footnotes, an endnote, a text box, text wrapped beside
// floating shapes and tracked changes by two authors, for checking
// WordLite against Word.
//
//	go run ./word/cmd/wordsample [-doc] [-o Samples/word/Layout-Tables-Notes.docx]
package main

import (
	"flag"
	"log"
	"strconv"
	"strings"

	"officelite/word/fileio"
	"officelite/word/model"
)

// para is the text of a filler paragraph.
const para = "WordLite lays this paragraph out the way Word does: the lines wrap at the margins, " +
	"or beside a floating object that text wraps around, and the paragraph continues below it. "

// main builds the sample document and saves it.
func main() {
	out := flag.String("o", "", "output file (Samples/word/Layout-Tables-Notes.docx, or .doc with -doc)")
	asDoc := flag.Bool("doc", false, "write Word 97-2003 (.doc) instead of .docx")
	flag.Parse()
	name, format := "Samples/word/Layout-Tables-Notes.docx", fileio.DOCX
	if *asDoc {
		name, format = "Samples/word/Layout-Tables-Notes.doc", fileio.DOC
	}
	if *out != "" {
		name = *out
	}
	if err := fileio.SaveFile(build(), name, format); err != nil {
		log.Fatal(err)
	}
}

// build makes the sample document.
func build() *model.Document {
	doc := model.New("Layout-Tables-Notes")
	e := model.NewEditor(doc)
	heading := func(s string) {
		e.InsertText(s)
		e.SetParaStyle("Heading1")
		e.Enter()
		e.SetParaStyle("Normal")
	}
	text := func(s string) {
		e.InsertText(s)
		e.Enter()
	}

	// Wrapping beside floating shapes, and notes.
	heading("Text wrapping and notes")
	e.InsertText("A shape at the right margin with square wrapping: ")
	insertFloat(e, shape(140, 110, "right", model.WrapSquare, "DDEBF7"))
	e.InsertText(strings.Repeat(para, 3))
	e.InsertNote(false)
	e.Enter()
	e.InsertText("A shape at the left margin with tight wrapping: ")
	insertFloat(e, shape(120, 90, "left", model.WrapTight, "FCE4D6"))
	e.InsertText(strings.Repeat(para, 2))
	e.Enter()
	e.InsertText("A shape wrapped top and bottom, which text keeps above and below: ")
	insertFloat(e, shape(300, 50, "center", model.WrapTopBottom, "E2EFDA"))
	e.InsertText(para)
	e.InsertNote(true)
	e.Enter()
	box := shape(180, 70, "right", model.WrapSquare, "FFF2CC")
	box.Blocks = []model.Block{&model.Paragraph{Runs: []model.Run{{Text: "A text box: click in it to edit its text."}}}}
	box.Inset, box.Line, box.LineWidth = model.DefaultInset, "7F7F7F", 0.75
	e.InsertText("A text box with square wrapping. ")
	insertFloat(e, box)
	e.InsertText(strings.Repeat(para, 2))
	e.Enter()
	fillNotes(doc)
	tracked(e, doc)

	// A table whose header row repeats, with merged and split cells.
	e.InsertSectionBreak(model.BreakNextPage)
	heading("Tables")
	text("The first row repeats at the top of each page the table goes on to. Its top-left cells are merged, " +
		"the cell beside them is centered top to bottom, one cell is split in two and the last row has a thick outside border.")
	e.InsertTable(70, 3)
	t := tableAt(doc)
	for r := range t.Rows {
		for c := range 3 {
			s := "Item " + strconv.Itoa(r) + "." + strconv.Itoa(c+1)
			if r == 0 {
				s = [...]string{"Name", "Count", "Notes"}[c]
			}
			e.InsertText(s)
			if r < len(t.Rows)-1 || c < 2 {
				e.NextCell(1)
			}
		}
	}
	cell := func(r, c int) model.Pos {
		a, _, _ := e.CellBounds(tableAt(doc).Rows[r].Cells[c])
		return a
	}
	e.SetCaret(cell(0, 0), false)
	e.ToggleHeaderRows()
	e.SetCaret(cell(1, 0), false)
	e.SetCaret(cell(2, 1), true)
	e.MergeCells()
	e.SetCaret(cell(2, 1), false) // beside the merged cell, so as tall as its rest
	e.SetCellVAlign(1)
	e.SetCaret(cell(4, 2), false)
	e.SplitCells(2, 1)
	n := len(tableAt(doc).Rows)
	e.SetCaret(cell(n-1, 0), false)
	e.SetCaret(cell(n-1, 2), true)
	e.SetCellBorders(model.BorderOutside, 2.25)

	// A table style with a total row, exact column widths, and a boxed,
	// shaded paragraph from Borders and Shading.
	e.SetCaret(tableEnd(e, doc), false)
	text("A table in the Grid Table 4 Accent 1 style with its Total Row on, its first column 2\" wide " +
		"and the table centered (Table Properties):")
	e.InsertTable(4, 3)
	styled := doc.Body[len(doc.Body)-2].(*model.Table)
	for r := range 4 {
		for c := range 3 {
			e.InsertText([...][3]string{{"Region", "Q1", "Q2"}, {"North", "12", "15"}, {"South", "9", "11"}, {"Total", "21", "26"}}[r][c])
			if r < 3 || c < 2 {
				e.NextCell(1)
			}
		}
	}
	e.SetTableStyle("Grid Table 4 Accent 1")
	e.ToggleTableLook(model.LookLastRow)
	a, _, _ := e.CellBounds(styled.Rows[0].Cells[0])
	e.SetCaret(a, false)
	e.SetTableSize(model.TableSize{ColWidth: 144, RowHeight: -1, Align: model.AlignCenter})
	e.SetCaret(docEnd(doc), false)
	e.InsertText("A paragraph with a ¾ pt blue box and light shading, from Borders and Shading.")
	bb := model.BorderBox{Line: model.Border{Width: 0.75, Color: "2E75B6"}, Shading: "DDEBF7"}
	bb.On = [6]bool{true, true, true, true}
	e.SetParaBorderBox(bb)
	e.Enter()
	e.SetParaBorderBox(model.BorderBox{})

	// Page setup: a landscape A4 section in three columns with a column
	// break, then two narrow-left columns.
	e.SetCaret(docEnd(doc), false)
	e.InsertSectionBreak(model.BreakNextPage)
	secs := doc.Sections()
	last := len(secs) - 1
	e.ChangePages("Size", last, last, func(s *model.Section) {
		s.Page.SetLandscape(true)
		s.Page.SetSize(595.3, 841.9)
		s.Columns = model.Columns{Count: 3, Space: 18, Separator: true}
	})
	heading("Landscape A4 in three columns")
	text(strings.Repeat(para, 2))
	e.InsertText("This column ends early with a column break.")
	e.InsertSpecial(model.RunColumnBreak)
	text(strings.Repeat(para, 3))
	e.InsertSectionBreak(model.BreakContinuous)
	secs = doc.Sections()
	last = len(secs) - 1
	tw := secs[last].Page.Width - secs[last].Page.MarginLeft - secs[last].Page.MarginRight
	e.ChangePages("Columns", last, last, func(s *model.Section) { s.Columns = model.ColumnPresets[3].Columns(tw) })
	text("Two columns, the left one half as wide as the right, after a continuous section break. " + strings.Repeat(para, 3))
	return doc
}

// tracked adds a paragraph edited with Track Changes on by two authors:
// insertions, deletions and a replacement, left for review.
func tracked(e *model.Editor, doc *model.Document) {
	e.InsertText("Tracked changes: Ann and Bob edited this sentence while Track Changes was on, so it shows " +
		"what they inserted and deleted until someone accepts or rejects it.")
	start := e.Sel.Caret
	start.Off = 0
	find := func(s string) model.Pos {
		i := strings.Index(e.Para(start.Para).Text(), s)
		return model.Pos{Para: start.Para, Off: len([]rune(e.Para(start.Para).Text()[:i]))}
	}
	doc.TrackChanges = true
	e.Author = "Ann"
	at := find("this sentence")
	e.Select(at, model.Pos{Para: at.Para, Off: at.Off + len("this")})
	e.InsertText("the next") // a replacement
	at = find("inserted and deleted")
	e.SetCaret(at, false)
	e.InsertText("both ")
	e.Author = "Bob"
	at = find(" until")
	e.Select(at, model.Pos{Para: at.Para, Off: at.Off + len(" until someone accepts or rejects it")})
	e.DeleteSelection() // the caret goes after the deleted text
	e.InsertText(", for review")
	doc.TrackChanges = false
	e.Author = ""
	e.SetCaret(model.Pos{Para: at.Para, Off: e.Para(at.Para).Len()}, false)
	e.Enter()
}

// insertFloat inserts floating object f at the caret: an object run
// that anchors it, as a .docx's drawing does.
func insertFloat(e *model.Editor, f *model.Floating) {
	e.InsertSpecial(model.RunOpaque)
	p := e.Para(e.Sel.Caret.Para)
	off := 0
	for i := range p.Runs {
		r := &p.Runs[i]
		n := 1
		if r.Kind == model.RunText {
			n = len([]rune(r.Text))
		}
		if r.Kind == model.RunOpaque && off+n == e.Sel.Caret.Off {
			r.Opaque = &model.Opaque{Float: f}
			return
		}
		off += n
	}
}

// shape is a w × h rectangle filled with fill, aligned at the margin's
// left, center or right and at the paragraph's top, wrapped as wrap.
func shape(w, h float64, align string, wrap model.FloatWrap, fill string) *model.Floating {
	return &model.Floating{W: w, H: h, RelX: model.RelMargin, AlignX: align, RelY: model.RelParagraph, Wrap: wrap,
		Distance: [4]float64{9, 0, 9, 0}, Fill: fill, Line: "7F7F7F", LineWidth: 0.75}
}

// fillNotes gives the document's notes their text.
func fillNotes(doc *model.Document) {
	for i, n := range model.NotesIn(doc.Body) {
		p := n.Blocks[0].(*model.Paragraph)
		s := "A footnote, at the bottom of its page: click it to edit it."
		if n.Endnote {
			s = "An endnote, after the document's text."
		}
		p.Runs = append(p.Runs, model.Run{Text: s + " (note " + strconv.Itoa(i+1) + ")"})
	}
}

// docEnd is the end of the document's last paragraph.
func docEnd(doc *model.Document) model.Pos {
	locs := doc.Locate()
	return model.Pos{Para: len(locs) - 1, Off: locs[len(locs)-1].P.Len()}
}

// tableAt is the document's first table.
func tableAt(doc *model.Document) *model.Table {
	for _, b := range doc.Body {
		if t, ok := b.(*model.Table); ok {
			return t
		}
	}
	return nil
}

// tableEnd is the start of the paragraph after the document's first
// table.
func tableEnd(e *model.Editor, doc *model.Document) model.Pos {
	locs := doc.Locate()
	t := tableAt(doc)
	for i, l := range locs {
		if l.Cell == nil && i > 0 && locs[i-1].Cell != nil {
			if _, ok := doc.Body[l.Top].(*model.Paragraph); ok && doc.Body[l.Top-1] == model.Block(t) {
				return model.Pos{Para: i}
			}
		}
	}
	return model.Pos{Para: len(locs) - 1}
}
