// Text-editing icons for the Word ribbon.

package gui

import "golang.org/x/exp/shiny/materialdesign/icons"

// Text-editing icons for WordLite's ribbon (Material Design, Apache 2.0),
// and the Layout tab's Page Setup icons (Margins, Orientation, Size,
// Columns, Breaks), drawn here: Material Design has no page pictures.
var (
	IconHighlight   = mustIcon(icons.EditorHighlight)
	IconFindReplace = mustIcon(icons.ActionFindReplace)
	IconSelectAll   = mustIcon(icons.ContentSelectAll)
	IconChangeCase  = mustIcon(icons.ContentTextFormat)
	IconMargins     = vectorIcon(pageMargins())
	IconOrientation = vectorIcon(pageOrientation())
	IconPaperSize   = vectorIcon(paperSize())
	IconColumns     = vectorIcon(pageColumns())
	IconBreaks      = vectorIcon(pageBreaks())
	// The Table tab's Cell Size and Table Styles commands.
	IconTableProps   = mustIcon(icons.ImageTune)
	IconDistribute   = mustIcon(icons.ActionViewColumn)
	IconTableStyles  = mustIcon(icons.ImageStyle)
	IconStyleOptions = mustIcon(icons.ActionSettings)
)

// pageMargins is a page outline with lines of text inset from its edges
// and a shaded margin band down the left.
func pageMargins() (lines, fills [][]pt) {
	lines = [][]pt{{{5, 2}, {19, 2}, {19, 22}, {5, 22}, {5, 2}}}
	for y := float32(7); y <= 16; y += 3 {
		fills = append(fills, []pt{{9, y}, {16, y}, {16, y + 1.4}, {9, y + 1.4}})
	}
	fills = append(fills, []pt{{6, 3}, {7.5, 3}, {7.5, 21}, {6, 21}})
	return lines, fills
}

// pageOrientation is a portrait page with a landscape page over its
// lower right.
func pageOrientation() (lines, fills [][]pt) {
	lines = [][]pt{
		{{3, 2}, {13, 2}, {13, 9}},
		{{3, 2}, {3, 16}, {8, 16}},
		{{8, 10}, {22, 10}, {22, 20}, {8, 20}, {8, 10}},
	}
	return lines, nil
}

// paperSize is a page with a smaller page drawn inside its corner.
func paperSize() (lines, fills [][]pt) {
	lines = [][]pt{
		{{5, 2}, {19, 2}, {19, 22}, {5, 22}, {5, 2}},
		{{5, 13}, {12, 13}, {12, 22}},
	}
	return lines, nil
}

// pageColumns is a page holding two columns of text lines.
func pageColumns() (lines, fills [][]pt) {
	lines = [][]pt{{{4, 2}, {20, 2}, {20, 22}, {4, 22}, {4, 2}}}
	for y := float32(6); y <= 17; y += 3 {
		fills = append(fills, []pt{{7, y}, {11, y}, {11, y + 1.4}, {7, y + 1.4}},
			[]pt{{13, y}, {17, y}, {17, y + 1.4}, {13, y + 1.4}})
	}
	return lines, fills
}

// pageBreaks is the bottom of one page over the top of the next, a
// dashed line between them.
func pageBreaks() (lines, fills [][]pt) {
	lines = [][]pt{
		{{5, 2}, {5, 9}, {19, 9}, {19, 2}},
		{{5, 22}, {5, 15}, {19, 15}, {19, 22}},
	}
	for x := float32(3); x < 21; x += 4 {
		fills = append(fills, []pt{{x, 11.3}, {x + 2, 11.3}, {x + 2, 12.7}, {x, 12.7}})
	}
	return lines, fills
}
