// Text-editing icons for the Word ribbon.

package gui

import "golang.org/x/exp/shiny/materialdesign/icons"

// Text-editing icons for WordLite's ribbon (Material Design, Apache 2.0),
// and the Layout tab's Margins icon, drawn here: Material Design has no
// page with margins.
var (
	IconHighlight   = mustIcon(icons.EditorHighlight)
	IconFindReplace = mustIcon(icons.ActionFindReplace)
	IconSelectAll   = mustIcon(icons.ContentSelectAll)
	IconChangeCase  = mustIcon(icons.ContentTextFormat)
	IconMargins     = vectorIcon(pageMargins())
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
