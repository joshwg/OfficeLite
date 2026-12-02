// Package model is the in-memory representation of a workbook, independent of
// the file format it was read from. Readers fill it in; the UI only draws it.
package model

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"officelite/excel"
)

// DefaultRowHeightPx is Excel's default row height at 96 DPI (Calibri 11).
const DefaultRowHeightPx = 20

// Column widths are stored the way Excel stores them: in characters, i.e.
// multiples of the maximum digit width (the pixel width of '0') of the
// workbook's default font. They only become pixels once that font is
// measured, so a Verdana 12 workbook gets wider columns than a Calibri 11
// one with the same stored widths.

// DefaultDigitWidth is the maximum digit width of Calibri 11 and Arial 10,
// used when the default font cannot be measured.
const DefaultDigitWidth = 7

// DefaultBaseColWidth is Excel's default column width in characters,
// excluding cell padding.
const DefaultBaseColWidth = 8

// ColWidthToPx converts a column width in characters (cell padding
// included) to pixels for a font whose digit width is mdw pixels.
func ColWidthToPx(chars, mdw float64) float32 {
	return float32(math.Trunc((256*chars + math.Trunc(128/mdw)) / 256 * mdw))
}

// PxToColWidth is the inverse of ColWidthToPx: the width in characters
// Excel stores for a column dragged to px pixels (0 hides it).
func PxToColWidth(px, mdw float64) float32 {
	if px <= 0 {
		return 0
	}
	chars := math.Trunc(max(px-5, 0)/mdw*100+0.5) / 100 // as Excel shows it, padding excluded
	return float32(math.Trunc((chars*mdw+5)/mdw*256) / 256)
}

// BaseColWidthToPx converts a default width in characters excluding
// padding; Excel adds the padding and rounds up to a multiple of 8 pixels.
func BaseColWidthToPx(chars, mdw float64) float32 {
	return float32(math.Ceil((chars*mdw+5)/8) * 8)
}

// PointsToPx converts points to 96-DPI pixels.
func PointsToPx(pt float64) float32 { return float32(math.Round(pt * 96 / 72)) }

// Kind is the type of a cell's value, which also drives General alignment.
type Kind uint8

const (
	KindEmpty Kind = iota
	KindText
	KindNumber
	KindBool
	KindError
)

// Cell is one sheet cell. Text is the value as Excel would display it (number
// format already applied); Num holds the raw value for numeric cells.
type Cell struct {
	Text    string
	Formula string // without the leading '='; empty if the cell is a constant
	Num     float64
	Style   uint32 // index into Workbook.Styles
	Kind    Kind
	// Dynamic marks a dynamic-array formula: its array result spills into
	// the neighboring cells instead of being reduced to one value.
	Dynamic bool
}

// IsBlank reports whether the cell holds neither a value nor a formula
// (it may still have a style).
func (c *Cell) IsBlank() bool { return c.Kind == KindEmpty && c.Formula == "" }

// HAlign is horizontal alignment. HAlignGeneral means "by value type".
type HAlign uint8

const (
	HAlignGeneral HAlign = iota
	HAlignLeft
	HAlignCenter
	HAlignRight
	HAlignFill
	HAlignJustify
	HAlignCenterContinuous
	HAlignDistributed
)

type VAlign uint8

const (
	VAlignBottom VAlign = iota // Excel's default
	VAlignTop
	VAlignCenter
	VAlignJustify
	VAlignDistributed
)

// BorderStyle uses the same numbering as both BIFF8 and OOXML (and excelize).
type BorderStyle uint8

const (
	BorderNone BorderStyle = iota
	BorderThin
	BorderMedium
	BorderDashed
	BorderDotted
	BorderThick
	BorderDouble
	BorderHair
	BorderMediumDashed
	BorderDashDot
	BorderMediumDashDot
	BorderDashDotDot
	BorderMediumDashDotDot
	BorderSlantDashDot
)

// Edge is one side of a cell border.
type Edge struct {
	Style BorderStyle
	Color color.NRGBA
}

// Border sides, indexes into Style.Border.
const (
	Left = iota
	Top
	Right
	Bottom
)

type Font struct {
	Family    string
	SizePt    float32
	Bold      bool
	Italic    bool
	Strike    bool
	Underline bool
	Color     color.NRGBA
}

// Style is a fully resolved cell format (no theme/indexed colors left).
type Style struct {
	Font     Font
	Fill     color.NRGBA // A == 0 means no fill
	Border   [4]Edge
	HAlign   HAlign
	VAlign   VAlign
	Wrap     bool
	Indent   int
	Rotation int // degrees, 0 = horizontal

	// Number format: a built-in id, or a format code (which wins when set).
	NumFmtID   int
	NumFmtCode string
}

// Range is an inclusive, zero-based cell rectangle.
type Range struct {
	R1, C1, R2, C2 int
}

// Contains reports whether row, col lies inside r.
func (r Range) Contains(row, col int) bool {
	return row >= r.R1 && row <= r.R2 && col >= r.C1 && col <= r.C2
}

type Sheet struct {
	Name string

	// rows[r] holds cells 0..len-1 of row r; rows past the end are empty.
	rows [][]Cell

	ColWidth  map[int]float32 // characters (see ColWidthToPx); 0 = hidden
	RowHeight map[int]float32 // px; overrides DefaultRowHeight. 0 = hidden

	// Default column width in characters including padding; when zero, it
	// is derived from BaseColWidth (characters excluding padding).
	DefaultColWidth  float32
	BaseColWidth     float32
	DefaultRowHeight float32

	Merges     []Range
	FreezeRows int // rows frozen at the top
	FreezeCols int // columns frozen at the left

	ShowGridLines bool
	Hidden        bool

	// Saved view: the active cell and the top-left visible cell.
	ActiveRow, ActiveCol int
	TopRow, LeftCol      int

	// Spills maps a dynamic-array (or legacy array) formula's cell to the
	// range its result occupies.
	Spills map[[2]int]Range

	// Notes (Excel's comments) and hyperlinks by cell; see annot.go.
	Notes map[[2]int]Note
	Links map[[2]int]Hyperlink

	// AutoFilter is the sheet's AutoFilter, if any, and Filtered the rows
	// it hides (apart from rows hidden by their height); see filter.go.
	AutoFilter *AutoFilter
	Filtered   map[int]bool

	// Validations are the data validation rules; see validation.go.
	Validations []Validation

	// Outline is the grouped rows and columns; see outline.go.
	Outline Outline

	// Pivots are the sheet's PivotTable reports; see pivot.go.
	Pivots []*PivotTable

	// Charts are the charts on the sheet's drawing; ChartSheet is the
	// chart of a chart sheet, which has no cells. See chart.go.
	Charts     []*Chart
	ChartSheet *Chart

	// Pictures are the pictures on the sheet's drawing, drawn under its
	// charts; see picture.go.
	Pictures []*Picture
}

// NewSheet returns an empty sheet named name with Excel's default sizes
// and grid lines shown.
func NewSheet(name string) *Sheet {
	return &Sheet{
		Name:             name,
		ColWidth:         map[int]float32{},
		RowHeight:        map[int]float32{},
		BaseColWidth:     DefaultBaseColWidth,
		DefaultRowHeight: DefaultRowHeightPx,
		ShowGridLines:    true,
		Spills:           map[[2]int]Range{},
	}
}

// ClampView brings a file's saved view (active cell, top-left cell, frozen
// panes) within the sheet's limits; a damaged file can hold any value.
func (s *Sheet) ClampView() {
	clamp := func(v *int, n int) { *v = max(0, min(*v, n-1)) }
	clamp(&s.ActiveRow, excel.MaxRows)
	clamp(&s.ActiveCol, excel.MaxCols)
	clamp(&s.TopRow, excel.MaxRows)
	clamp(&s.LeftCol, excel.MaxCols)
	clamp(&s.FreezeRows, excel.MaxRows)
	clamp(&s.FreezeCols, excel.MaxCols)
}

// Set stores a cell. Out-of-limit coordinates are ignored and reported false.
func (s *Sheet) Set(row, col int, c Cell) bool {
	if row < 0 || col < 0 || row >= excel.MaxRows || col >= excel.MaxCols {
		return false
	}
	if row >= len(s.rows) {
		s.rows = append(s.rows, make([][]Cell, row+1-len(s.rows))...)
	}
	r := s.rows[row]
	if col >= len(r) {
		r = append(r, make([]Cell, col+1-len(r))...)
		s.rows[row] = r
	}
	r[col] = c
	return true
}

// Get returns the cell at row, col, or a zero Cell if it is empty.
func (s *Sheet) Get(row, col int) *Cell {
	if row < 0 || row >= len(s.rows) || col < 0 || col >= len(s.rows[row]) {
		return &emptyCell
	}
	return &s.rows[row][col]
}

var emptyCell Cell

// RowLen is the number of cells stored in row r (trailing empty cells
// included); cells past it are empty.
func (s *Sheet) RowLen(r int) int {
	if r < 0 || r >= len(s.rows) {
		return 0
	}
	return len(s.rows[r])
}

// UsedRows is the number of stored rows; rows past it are empty.
func (s *Sheet) UsedRows() int { return len(s.rows) }

// UsedCols is the length of the longest stored row; columns past it are
// empty.
func (s *Sheet) UsedCols() int {
	n := 0
	for _, r := range s.rows {
		n = max(n, len(r))
	}
	return n
}

// DefaultColWidthPx is the width of columns without their own width, for
// a default font with digit width mdw.
func (s *Sheet) DefaultColWidthPx(mdw float64) float32 {
	if s.DefaultColWidth > 0 {
		return ColWidthToPx(float64(s.DefaultColWidth), mdw)
	}
	return BaseColWidthToPx(float64(s.BaseColWidth), mdw)
}

// ColWidthPx is the pixel width of col for a default font with digit
// width mdw.
func (s *Sheet) ColWidthPx(col int, mdw float64) float32 {
	if w, ok := s.ColWidth[col]; ok {
		return ColWidthToPx(float64(w), mdw)
	}
	return s.DefaultColWidthPx(mdw)
}

// RowHeightPx is the height of row in pixels: 0 when it is hidden, by
// its height or by the AutoFilter.
func (s *Sheet) RowHeightPx(row int) float32 {
	if s.Filtered[row] {
		return 0
	}
	if h, ok := s.RowHeight[row]; ok {
		return h
	}
	return s.DefaultRowHeight
}

// MergeAt returns the merged range covering row, col, if any.
func (s *Sheet) MergeAt(row, col int) (Range, bool) {
	for _, m := range s.Merges {
		if m.Contains(row, col) {
			return m, true
		}
	}
	return Range{}, false
}

type Workbook struct {
	Name     string
	Sheets   []*Sheet
	Styles   []Style // Styles[0] is the workbook default
	Warnings []string
	Date1904 bool // dates count from 1904-01-01 (old Mac workbooks)
	Names    []DefinedName
	// Theme is the workbook's theme (charts use its colors and fonts);
	// nil for Office's default.
	Theme *Theme
	// HasMacros: the file held VBA macros or Excel 4 macro sheets, which
	// are never run and which a save leaves out (see DropMacros).
	HasMacros bool
}

// MacroWarning is the load warning of a workbook with macros.
const MacroWarning = "This workbook contains macros. ExcelLite never runs them, and they are lost when the workbook is saved."

// MarkMacros records that the file being read has macros, with the load
// warning.
func (wb *Workbook) MarkMacros() {
	if !wb.HasMacros {
		wb.HasMacros = true
		wb.Warnings = append(wb.Warnings, MacroWarning)
	}
}

// DropMacros records that wb's file no longer has macros: it was saved
// without them.
func (wb *Workbook) DropMacros() {
	wb.HasMacros = false
	wb.Warnings = slices.DeleteFunc(wb.Warnings, func(w string) bool { return w == MacroWarning })
}

// DefinedName is a workbook or sheet-level name such as TaxRate =
// Sheet1!$B$2.
type DefinedName struct {
	Name    string
	Sheet   int // -1 for workbook scope, else the sheet index it belongs to
	Formula string
}

// WarnDropped records that n cells of sheet fell outside the size limits.
func (wb *Workbook) WarnDropped(sheet string, n int) {
	if n > 0 {
		wb.Warnings = append(wb.Warnings, fmt.Sprintf(
			"%s: %d cells beyond %d rows × %d columns were not loaded", sheet, n, excel.MaxRows, excel.MaxCols))
	}
}

// AddStyle appends st and returns its index; identical styles share an index
// when the caller passes the same cache.
func (wb *Workbook) AddStyle(st Style, cache map[Style]uint32) uint32 {
	if i, ok := cache[st]; ok {
		return i
	}
	i := uint32(len(wb.Styles))
	wb.Styles = append(wb.Styles, st)
	if cache != nil {
		cache[st] = i
	}
	return i
}

// DefaultStyle is Excel 2007+'s Normal style.
func DefaultStyle() Style {
	return Style{Font: Font{Family: "Calibri", SizePt: 11, Color: color.NRGBA{A: 255}}}
}

// ColName converts a zero-based column index to letters: 0 -> A, 27 -> AB.
func ColName(col int) string {
	if col < 0 {
		return ""
	}
	var b [14]byte // enough for any int: a damaged file's column must not panic
	i := len(b)
	for col++; col > 0; col = (col - 1) / 26 {
		i--
		b[i] = byte('A' + (col-1)%26)
	}
	return string(b[i:])
}

// CellName returns the A1-style reference for zero-based row, col.
func CellName(row, col int) string {
	return ColName(col) + strconv.Itoa(row+1)
}

// ParseColName is the inverse of ColName; it returns -1 for invalid input.
func ParseColName(s string) int {
	s = strings.ToUpper(s)
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 'A' || c > 'Z' {
			return -1
		}
		if n > excel.MaxCols*26*26 {
			return -1 // far past any column (and safe from overflow)
		}
		n = n*26 + int(c-'A'+1)
	}
	return n - 1
}

// ParseCell parses an A1-style cell reference (without '$') into zero-based
// row and column within [0, maxRows) × [0, maxCols).
func ParseCell(s string, maxRows, maxCols int) (row, col int, ok bool) {
	i := 0
	for i < len(s) && (s[i] >= 'A' && s[i] <= 'Z' || s[i] >= 'a' && s[i] <= 'z') {
		i++
	}
	if i == 0 || i == len(s) || i > excel.ExcelMaxColLetters {
		return 0, 0, false
	}
	n, err := strconv.Atoi(s[i:])
	if err != nil || n < 1 || n > maxRows {
		return 0, 0, false
	}
	col = ParseColName(s[:i])
	if col < 0 || col >= maxCols {
		return 0, 0, false
	}
	return n - 1, col, true
}

// ParseRange parses an A1:B2 range (or a single cell, with optional '$') into
// a normalized Range within [0, maxRows) × [0, maxCols).
func ParseRange(s string, maxRows, maxCols int) (Range, bool) {
	s = strings.ReplaceAll(s, "$", "")
	a, b, found := strings.Cut(s, ":")
	if !found {
		b = a
	}
	r1, c1, ok1 := ParseCell(a, maxRows, maxCols)
	r2, c2, ok2 := ParseCell(b, maxRows, maxCols)
	if !ok1 || !ok2 {
		return Range{}, false
	}
	return Range{R1: min(r1, r2), C1: min(c1, c2), R2: max(r1, r2), C2: max(c1, c2)}, true
}

// SanitizeSheetName makes name a valid, unique Excel sheet name: at most
// excel.MaxSheetName characters, none of : \ / ? * [ ] or control characters,
// no leading or trailing apostrophe, falling back to fallback when blank, and
// deduplicated case-insensitively against used (which is updated in place).
func SanitizeSheetName(name, fallback string, used map[string]bool) string {
	n := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`:\/?*[]`, r) || r < ' ' {
			return '_'
		}
		return r
	}, name)
	n = truncRunes(strings.Trim(n, "'"), excel.MaxSheetName)
	if strings.TrimSpace(n) == "" {
		n = fallback
	}
	for k, base := 2, n; used[strings.ToLower(n)]; k++ {
		suffix := " (" + strconv.Itoa(k) + ")"
		n = strings.TrimRight(truncRunes(base, excel.MaxSheetName-len(suffix)), " ") + suffix
	}
	used[strings.ToLower(n)] = true
	return n
}

// SanitizeSheetNames returns valid, case-insensitively unique Excel sheet
// names for sheets.
func SanitizeSheetNames(sheets []*Sheet) []string {
	out := make([]string, len(sheets))
	used := make(map[string]bool, len(sheets))
	for i, sh := range sheets {
		out[i] = SanitizeSheetName(sh.Name, "Sheet"+strconv.Itoa(i+1), used)
	}
	return out
}

// truncRunes cuts s to at most n characters (runes, not bytes).
func truncRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
