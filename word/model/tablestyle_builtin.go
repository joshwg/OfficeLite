// The built-in table styles the Table tab's gallery offers, made as
// Word's Office theme draws them: Table Grid, the Plain Tables, and
// Grid and List Tables in the theme's accent colors.

package model

import (
	"fmt"
	"strings"
)

// BuiltinTableStyles are the built-in table styles, in gallery order.
var BuiltinTableStyles = []string{
	"Table Grid",
	"Plain Table 1",
	"Plain Table 2",
	"Grid Table 1 Light",
	"Grid Table 4 Accent 1",
	"Grid Table 4 Accent 2",
	"Grid Table 4 Accent 6",
	"Grid Table 5 Dark Accent 1",
	"List Table 3 Accent 1",
}

// Office theme colors the built-in styles use.
const (
	accent1 = "4472C4"
	accent2 = "ED7D31"
	accent6 = "70AD47"
	gray50  = "7F7F7F"
	gray25  = "BFBFBF"
	gray5   = "F2F2F2"
	gray40  = "999999"
	gray60  = "666666"
	white   = "FFFFFF"
)

// tint mixes RRGGBB hex with white: frac 0.8 is Word's "Lighter 80%".
func tint(hex string, frac float64) string {
	var r, g, b int
	fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b)
	m := func(c int) int { return c + int(float64(255-c)*frac) } // Word truncates
	return fmt.Sprintf("%02X%02X%02X", m(r), m(g), m(b))
}

// line is a single border width points wide in color hex.
func line(width float64, hex string) *Border { return &Border{Width: width, Color: hex} }

// allEdges is the same border on all six edges of a region.
func allEdges(b *Border) [6]*Border { return [6]*Border{b, b, b, b, b, b} }

// boldRun is bold text (in color hex, unless "").
func boldRun(hex string) RunProps { return RunProps{Bold: On, Color: hex} }

// BuiltinTableStyle returns a new built-in table style named name (case
// ignored), or nil when there is none by that name.
func BuiltinTableStyle(name string) *Style {
	var reg [NumRegions]*TableRegion
	var para ParaProps
	switch n := strings.ToLower(name); {
	case n == "table grid":
		reg[RegionWhole] = &TableRegion{Borders: allEdges(line(0.5, ""))}
		para = ParaProps{SpaceAfter: F(0), Line: 1, LineRule: LineAuto}
	case n == "plain table 1":
		reg[RegionWhole] = &TableRegion{Borders: allEdges(line(0.5, gray25))}
		reg[RegionFirstRow] = &TableRegion{Run: boldRun("")}
		reg[RegionLastRow] = &TableRegion{Run: boldRun(""), Borders: [6]*Border{EdgeTop: line(1.5, gray25)}}
		reg[RegionFirstCol] = &TableRegion{Run: boldRun("")}
		reg[RegionLastCol] = &TableRegion{Run: boldRun("")}
		reg[RegionBand1Vert] = &TableRegion{Shading: gray5}
		reg[RegionBand1Horz] = &TableRegion{Shading: gray5}
	case n == "plain table 2":
		reg[RegionWhole] = &TableRegion{Borders: [6]*Border{EdgeTop: line(0.5, gray50), EdgeBottom: line(0.5, gray50)}}
		reg[RegionFirstRow] = &TableRegion{Run: boldRun(""), Borders: [6]*Border{EdgeBottom: line(0.5, gray50)}}
		reg[RegionLastRow] = &TableRegion{Run: boldRun(""), Borders: [6]*Border{EdgeTop: line(0.5, gray50)}}
		reg[RegionFirstCol] = &TableRegion{Run: boldRun("")}
		reg[RegionLastCol] = &TableRegion{Run: boldRun("")}
		reg[RegionBand1Vert] = &TableRegion{Borders: [6]*Border{EdgeLeft: line(0.5, gray50), EdgeRight: line(0.5, gray50)}}
		reg[RegionBand1Horz] = &TableRegion{Borders: [6]*Border{EdgeTop: line(0.5, gray50), EdgeBottom: line(0.5, gray50)}}
	case n == "grid table 1 light":
		reg[RegionWhole] = &TableRegion{Borders: allEdges(line(0.5, gray40))}
		reg[RegionFirstRow] = &TableRegion{Run: boldRun(""), Borders: [6]*Border{EdgeBottom: line(1.5, gray60)}}
		reg[RegionLastRow] = &TableRegion{Run: boldRun(""), Borders: [6]*Border{EdgeTop: line(1.5, gray60)}}
		reg[RegionFirstCol] = &TableRegion{Run: boldRun("")}
		reg[RegionLastCol] = &TableRegion{Run: boldRun("")}
	case strings.HasPrefix(n, "grid table 4 accent "):
		a := accentColor(n)
		if a == "" {
			return nil
		}
		reg[RegionWhole] = &TableRegion{Borders: allEdges(line(0.5, tint(a, 0.4)))}
		reg[RegionFirstRow] = &TableRegion{Run: boldRun(white), Shading: a,
			Borders: [6]*Border{line(0.5, a), line(0.5, a), line(0.5, a), line(0.5, a), nil, &Border{}}}
		reg[RegionLastRow] = &TableRegion{Run: boldRun(""), Borders: [6]*Border{EdgeTop: line(1.5, a)}}
		reg[RegionFirstCol] = &TableRegion{Run: boldRun("")}
		reg[RegionLastCol] = &TableRegion{Run: boldRun("")}
		reg[RegionBand1Vert] = &TableRegion{Shading: tint(a, 0.8)}
		reg[RegionBand1Horz] = &TableRegion{Shading: tint(a, 0.8)}
	case strings.HasPrefix(n, "grid table 5 dark accent "):
		a := accentColor(n)
		if a == "" {
			return nil
		}
		dark := &TableRegion{Run: boldRun(white), Shading: a}
		reg[RegionWhole] = &TableRegion{Borders: allEdges(line(0.5, white)), Shading: tint(a, 0.8)}
		reg[RegionFirstRow], reg[RegionLastRow] = dark, dark
		reg[RegionFirstCol], reg[RegionLastCol] = dark, dark
		reg[RegionBand1Vert] = &TableRegion{Shading: tint(a, 0.6)}
		reg[RegionBand1Horz] = &TableRegion{Shading: tint(a, 0.6)}
	case strings.HasPrefix(n, "list table 3 accent "):
		a := accentColor(n)
		if a == "" {
			return nil
		}
		reg[RegionWhole] = &TableRegion{Borders: [6]*Border{line(0.5, a), line(0.5, a), line(0.5, a), line(0.5, a), {}, {}}}
		reg[RegionFirstRow] = &TableRegion{Run: boldRun(white), Shading: a}
		reg[RegionLastRow] = &TableRegion{Run: boldRun(""), Borders: [6]*Border{EdgeTop: line(1.5, a)}}
		reg[RegionFirstCol] = &TableRegion{Run: boldRun("")}
		reg[RegionLastCol] = &TableRegion{Run: boldRun("")}
		reg[RegionBand1Vert] = &TableRegion{Borders: [6]*Border{EdgeLeft: line(0.5, a), EdgeRight: line(0.5, a)}}
		reg[RegionBand1Horz] = &TableRegion{Borders: [6]*Border{EdgeTop: line(0.5, a), EdgeBottom: line(0.5, a)}}
	default:
		return nil
	}
	for _, b := range BuiltinTableStyles {
		if strings.EqualFold(b, name) {
			name = b
		}
	}
	return &Style{ID: strings.ReplaceAll(name, " ", ""), Name: name, Type: TableStyle, Para: para,
		Table: &TableStyleProps{Regions: reg}}
}

// accentColor is the Office theme accent a style name ends with
// ("… accent 2"), or "".
func accentColor(n string) string {
	switch n[len(n)-1] {
	case '1':
		return accent1
	case '2':
		return accent2
	case '6':
		return accent6
	}
	return ""
}
