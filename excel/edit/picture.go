// picture.go holds picture editing: adding one, moving and sizing it,
// replacing it with a changed copy and deleting it, each an undoable
// sheet change (as charts are, chartedit.go).

package edit

import (
	"fmt"
	"strings"

	"officelite/excel/calc"
	"officelite/excel/model"
)

// pictureAt returns picture idx of sheet, or nil.
func (b *Book) pictureAt(sheet, idx int) *model.Picture {
	if sheet < 0 || sheet >= len(b.WB.Sheets) {
		return nil
	}
	sh := b.WB.Sheets[sheet]
	if idx < 0 || idx >= len(sh.Pictures) {
		return nil
	}
	return sh.Pictures[idx]
}

// pictureWhere is the cell at p's top-left anchor, for Undo to select.
func pictureWhere(sheet int, p *model.Picture) Where {
	a := p.Anchor.From
	return Where{sheet, model.Range{R1: a.Row, C1: a.Col, R2: a.Row, C2: a.Col}}
}

// NextPictureName is the first free "Picture n" name of the workbook.
func NextPictureName(wb *model.Workbook) string {
	used := map[string]bool{}
	for _, sh := range wb.Sheets {
		for _, p := range sh.Pictures {
			used[strings.ToLower(p.Name)] = true
		}
	}
	for i := 1; ; i++ {
		if n := fmt.Sprintf("Picture %d", i); !used[strings.ToLower(n)] {
			return n
		}
	}
}

// AddPicture adds p to sheet's pictures (named Picture n when it has no
// name) and returns its index.
func (b *Book) AddPicture(sheet int, p *model.Picture) (int, calc.Result) {
	defer b.Op("Insert Picture")()
	sh := b.WB.Sheets[sheet]
	p = p.Clone()
	if p.Name == "" {
		p.Name = NextPictureName(b.WB)
	}
	ch := &sheetChange{sheet: sheet, before: propsOf(sh)}
	ch.after = propsOf(sh)
	ch.after.pictures = append(ch.after.pictures, p)
	res := b.applySheet(pictureWhere(sheet, p), ch, nil)
	return len(sh.Pictures) - 1, res
}

// MovePicture moves or sizes picture idx of sheet to anchor a.
func (b *Book) MovePicture(sheet, idx int, a model.Anchor) calc.Result {
	old := b.pictureAt(sheet, idx)
	if old == nil || old.Anchor == a {
		return calc.Result{}
	}
	defer b.Op("Move Picture")()
	p := old.Clone()
	p.Anchor = a
	return b.SetPicture(sheet, idx, p)
}

// SetPicture replaces picture idx of sheet with a copy of p; nothing
// happens when there is no such picture.
func (b *Book) SetPicture(sheet, idx int, p *model.Picture) calc.Result {
	if b.pictureAt(sheet, idx) == nil {
		return calc.Result{}
	}
	defer b.Op("Format Picture")()
	sh := b.WB.Sheets[sheet]
	p = p.Clone()
	ch := &sheetChange{sheet: sheet, before: propsOf(sh)}
	ch.after = propsOf(sh)
	ch.after.pictures[idx] = p
	return b.applySheet(pictureWhere(sheet, p), ch, nil)
}

// DeletePicture removes picture idx of sheet.
func (b *Book) DeletePicture(sheet, idx int) calc.Result {
	p := b.pictureAt(sheet, idx)
	if p == nil {
		return calc.Result{}
	}
	defer b.Op("Delete Picture")()
	sh := b.WB.Sheets[sheet]
	ch := &sheetChange{sheet: sheet, before: propsOf(sh)}
	ch.after = propsOf(sh)
	ch.after.pictures = append(ch.after.pictures[:idx:idx], ch.after.pictures[idx+1:]...)
	return b.applySheet(pictureWhere(sheet, p), ch, nil)
}

// ReorderPicture moves picture idx of sheet to position to among the
// sheet's pictures (0 is drawn first, at the back), as one undo step.
func (b *Book) ReorderPicture(sheet, idx, to int) calc.Result {
	p := b.pictureAt(sheet, idx)
	if p == nil || b.pictureAt(sheet, to) == nil || idx == to {
		return calc.Result{}
	}
	defer b.Op(either(to > idx, "Bring to Front", "Send to Back"))()
	sh := b.WB.Sheets[sheet]
	ch := &sheetChange{sheet: sheet, before: propsOf(sh)}
	ch.after = propsOf(sh)
	moved := ch.after.pictures[idx]
	rest := append(ch.after.pictures[:idx:idx], ch.after.pictures[idx+1:]...)
	ch.after.pictures = append(rest[:to:to], append([]*model.Picture{moved}, rest[to:]...)...)
	return b.applySheet(pictureWhere(sheet, p), ch, nil)
}
