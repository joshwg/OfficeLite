// Table styles in .docx: reading a table style's borders, shading and
// character formatting for the whole table (w:tblPr, w:tcPr, w:rPr) and
// its conditional regions (w:tblStylePr), and a table's Table Style
// Options (w:tblLook); writing both for the styles WordLite adds.

package docxfile

import (
	"math"
	"strconv"
	"strings"

	"officelite/word/model"
)

// borderSlots names the six table border elements in model.Edge* order
// (w:start and w:end are read as left and right).
var borderSlots = [6]string{"top", "left", "bottom", "right", "insideH", "insideV"}

// parseBorders6 reads a w:tblBorders or w:tcBorders element's edges.
func parseBorders6(k *node) [6]*model.Border {
	var out [6]*model.Border
	if k == nil {
		return out
	}
	for _, b := range k.kids {
		name := strings.TrimPrefix(b.name, "w:")
		switch name {
		case "start":
			name = "left"
		case "end":
			name = "right"
		}
		for i, s := range borderSlots {
			if s == name {
				out[i] = parseBorder(b)
			}
		}
	}
	return out
}

// parseTableRegion reads the formatting of one table style region from
// the children of a w:style or w:tblStylePr; nil when it has none.
func parseTableRegion(k *node, th *theme) *model.TableRegion {
	reg := &model.TableRegion{}
	found := false
	for _, b := range [][6]*model.Border{parseBorders6(k.child("w:tblPr").child("w:tblBorders")),
		parseBorders6(k.child("w:tcPr").child("w:tcBorders"))} {
		for i, e := range b {
			if e != nil {
				reg.Borders[i], found = e, true
			}
		}
	}
	for _, shd := range []*node{k.child("w:tblPr").child("w:shd"), k.child("w:tcPr").child("w:shd")} {
		if c := shdColor(shd, th); c != "" && c != "auto" {
			reg.Shading, found = c, true
		}
	}
	if rp := k.child("w:rPr"); rp != nil {
		reg.Run, _ = parseRPr(rp.kids, th)
		reg.Run.DocxXML = ""
		found = true
	}
	if !found {
		return nil
	}
	return reg
}

// parseTableStyle reads a table style's regions into st.Table.
func parseTableStyle(st *model.Style, k *node, th *theme) {
	var tp model.TableStyleProps
	found := false
	if reg := parseTableRegion(k, th); reg != nil {
		tp.Regions[model.RegionWhole], found = reg, true
	}
	for _, c := range k.children("w:tblStylePr") {
		for i, name := range model.RegionNames {
			if name == c.attr("w:type") {
				if reg := parseTableRegion(c, th); reg != nil {
					tp.Regions[i], found = reg, true
				}
			}
		}
	}
	if found {
		st.Table = &tp
	}
}

// parseTblLook reads a w:tblLook: its attributes, or the older hex w:val.
func parseTblLook(k *node) uint16 {
	if v := k.attr("w:val"); v != "" && k.attr("w:firstRow") == "" {
		n, _ := strconv.ParseUint(v, 16, 16)
		return uint16(n)
	}
	var look uint16
	for _, a := range []struct {
		attr string
		bit  uint16
	}{{"w:firstRow", model.LookFirstRow}, {"w:lastRow", model.LookLastRow}, {"w:firstColumn", model.LookFirstCol},
		{"w:lastColumn", model.LookLastCol}, {"w:noHBand", model.LookNoHBand}, {"w:noVBand", model.LookNoVBand}} {
		if onOffAttr(k.attr(a.attr)) {
			look |= a.bit
		}
	}
	return look
}

// tblLookXML writes a table's Table Style Options, both forms.
func tblLookXML(look uint16) string {
	b := func(bit uint16) string {
		if look&bit != 0 {
			return "1"
		}
		return "0"
	}
	return `<w:tblLook w:val="` + strings.ToUpper(strconv.FormatUint(uint64(look)|0x10000, 16)[1:]) +
		`" w:firstRow="` + b(model.LookFirstRow) + `" w:lastRow="` + b(model.LookLastRow) +
		`" w:firstColumn="` + b(model.LookFirstCol) + `" w:lastColumn="` + b(model.LookLastCol) +
		`" w:noHBand="` + b(model.LookNoHBand) + `" w:noVBand="` + b(model.LookNoVBand) + `"/>`
}

// borders6XML writes a borders element for the six table edges set.
func borders6XML(tag string, bs [6]*model.Border) string {
	var b strings.Builder
	for i, br := range bs {
		if br == nil {
			continue
		}
		name := "<w:" + borderSlots[i]
		if br.Width <= 0 {
			b.WriteString(name + ` w:val="nil"/>`)
			continue
		}
		color := br.Color
		if color == "" {
			color = "auto"
		}
		b.WriteString(name + ` w:val="single" w:sz="` + strconv.Itoa(max(int(math.Round(br.Width*8)), 2)) +
			`" w:space="0" w:color="` + escAttr(color) + `"/>`)
	}
	if b.Len() == 0 {
		return ""
	}
	return "<" + tag + ">" + b.String() + "</" + tag + ">"
}

// shdXML is a clear w:shd with background hex ("" for none).
func shdXML(hex string) string {
	if hex == "" {
		return ""
	}
	return `<w:shd w:val="clear" w:color="auto" w:fill="` + escAttr(hex) + `"/>`
}

// tableStyleXML writes a table style's whole-table properties (tblPr,
// tcPr) and its regions (tblStylePr), for a style WordLite made.
func (w *writer) tableStyleXML(tp *model.TableStyleProps) (tblPr, tcPr, regions string) {
	if whole := tp.Regions[model.RegionWhole]; whole != nil {
		if x := borders6XML("w:tblBorders", whole.Borders); x != "" {
			tblPr = "<w:tblPr>" + x + "</w:tblPr>"
		}
		if x := shdXML(whole.Shading); x != "" {
			tcPr = "<w:tcPr>" + x + "</w:tcPr>"
		}
	}
	var b strings.Builder
	for i := model.RegionWhole + 1; i < model.NumRegions; i++ {
		reg := tp.Regions[i]
		if reg == nil {
			continue
		}
		b.WriteString(`<w:tblStylePr w:type="` + model.RegionNames[i] + `">`)
		if x := rPrXML("", reg.Run, w.th); x != "" {
			b.WriteString("<w:rPr>" + x + "</w:rPr>")
		}
		var tc string
		if x := borders6XML("w:tcBorders", reg.Borders); x != "" {
			tc += x
		}
		tc += shdXML(reg.Shading)
		if tc != "" {
			b.WriteString("<w:tcPr>" + tc + "</w:tcPr>")
		}
		b.WriteString("</w:tblStylePr>")
	}
	return tblPr, tcPr, b.String()
}
