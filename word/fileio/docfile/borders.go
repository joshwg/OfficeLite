// Cell and paragraph borders in .doc: Brc80 (width in eighths of a point,
// type, Ico color) in the TC80 cell entries and sprmPBrc*80, and Brc
// (with an exact COLORREF) in sprmTSetBrc and sprmPBrc*, which Word 2000
// and later read in preference. Borders are single lines.

package docfile

import (
	"encoding/binary"

	"officelite/common/colors"
	"officelite/word/model"
)

// Border sprms: paragraph edges (top, left, bottom, right), old and new,
// and the table's per-cell border setting.
const (
	sprmPBrcTop80    = 0x6424
	sprmPBrcLeft80   = 0x6425
	sprmPBrcBottom80 = 0x6426
	sprmPBrcRight80  = 0x6427
	sprmPBrcTop      = 0xC64E
	sprmPBrcLeft     = 0xC64F
	sprmPBrcBottom   = 0xC650
	sprmPBrcRight    = 0xC651
	sprmTSetBrc      = 0xD62F

	brcSingle = 1 // brcType: a single line
)

// paraBrc80 and paraBrc are the paragraph border sprms by edge
// (model.EdgeTop...).
var (
	paraBrc80 = [4]uint16{sprmPBrcTop80, sprmPBrcLeft80, sprmPBrcBottom80, sprmPBrcRight80}
	paraBrc   = [4]uint16{sprmPBrcTop, sprmPBrcLeft, sprmPBrcBottom, sprmPBrcRight}
)

// brc80Border decodes a Brc80; nil when it is nil (0xFFFFFFFF) and an
// explicit none (Width 0) when it has no line.
func brc80Border(b []byte) *model.Border {
	if len(b) < 4 || b[0] == 0xFF && b[1] == 0xFF {
		return nil
	}
	if b[1] == 0 {
		return &model.Border{}
	}
	return &model.Border{Width: float64(b[0]) / 8, Color: icoColor(b[2]), Space: float64(b[3] & 0x1F)}
}

// brcBorder decodes a Brc (as brc80Border).
func brcBorder(b []byte) *model.Border {
	if len(b) < 8 || b[4] == 0xFF && b[5] == 0xFF {
		return nil
	}
	if b[5] == 0 {
		return &model.Border{}
	}
	return &model.Border{Width: float64(b[4]) / 8, Color: colorRef(b[0:4]), Space: float64(b[6] & 0x1F)}
}

// encBrc80 encodes a border as a Brc80 (the nearest Ico color).
func encBrc80(b *model.Border) []byte {
	if b == nil || b.Width <= 0 {
		return []byte{0, 0, 0, 0}
	}
	return []byte{dpt(b.Width), brcSingle, nearestIco(b.Color), byte(min(max(b.Space, 0), 31))}
}

// encBrc encodes a border as a Brc.
func encBrc(b *model.Border) []byte {
	if b == nil || b.Width <= 0 {
		return []byte{0, 0, 0, 0xFF, 0, 0, 0, 0}
	}
	cv := encColorRef(b.Color)
	return []byte{cv[0], cv[1], cv[2], cv[3], dpt(b.Width), brcSingle, byte(min(max(b.Space, 0), 31)), 0}
}

// dpt is a border width in eighths of a point, as Word allows (¼ to 6 pt).
func dpt(w float64) byte {
	return byte(min(max(int(w*8+0.5), 2), 48))
}

// nearestIco is the Ico color closest to hex (0, automatic, for "").
func nearestIco(hex string) byte {
	c, ok := colors.ParseHex(hex)
	if !ok {
		return 0
	}
	best, bestD := byte(1), 1<<30
	for i, h := range icoColors {
		if h == "" {
			continue
		}
		k, _ := colors.ParseHex(h)
		dr, dg, db := int(c.R)-int(k.R), int(c.G)-int(k.G), int(c.B)-int(k.B)
		if d := dr*dr + dg*dg + db*db; d < bestD {
			best, bestD = byte(i), d
		}
	}
	return best
}

// encParaBorders adds a paragraph's borders, both forms, to g.
func encParaBorders(g *grpprl, bs [4]*model.Border) {
	for edge, b := range bs {
		if b == nil {
			continue
		}
		g.l(paraBrc80[edge], binary.LittleEndian.Uint32(encBrc80(b)))
		g.v(paraBrc[edge], encBrc(b))
	}
}

// setBrcOps returns the sprmTSetBrc operands giving a row's cells their
// own borders' exact colors (one per cell edge set).
func setBrcOps(cells []*model.TableCell) [][]byte {
	var out [][]byte
	for i, c := range cells {
		for edge, b := range c.Borders {
			if b == nil {
				continue
			}
			op := []byte{byte(i), byte(i + 1), 1 << edge}
			out = append(out, append(op, encBrc(b)...))
		}
	}
	return out
}

// applySetBrc applies a sprmTSetBrc operand to a row's cells.
func applySetBrc(cells []*model.TableCell, a []byte) {
	if len(a) < 11 {
		return
	}
	first, lim, mask := int(a[0]), int(a[1]), a[2]
	b := brcBorder(a[3:11])
	if b == nil {
		return
	}
	for i := first; i < lim && i < len(cells); i++ {
		for edge := range 4 {
			if mask&(1<<edge) != 0 {
				bb := *b
				cells[i].Borders[edge] = &bb
			}
		}
	}
}
