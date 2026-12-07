// Package layout lays out a Word document into pages: paragraphs broken
// into lines with each run's resolved formatting, lists, tabs, tables and
// pagination, plus caret and hit-testing queries and drawing.
//
// Lengths are points (1/72 inch) throughout; drawing scales them to
// pixels. Text is measured and drawn with a Gio text.Shaper (which must
// only be used from one goroutine). Paragraph layouts are cached and only
// the paragraphs reported changed are laid out again; pagination over the
// cached lines is cheap and runs in full.
package layout

import (
	"image/color"
	"math"
	"strings"
	"unicode"

	"gioui.org/font"
	"gioui.org/text"
	"golang.org/x/image/math/fixed"

	"officelite/common/colors"
	"officelite/common/gui"
	"officelite/word"
	"officelite/word/model"
)

// measureScale is the pixels-per-point text is shaped at for measuring;
// shaping is linear (no hinting), so a larger size only adds precision.
const measureScale = 4

// shapeScale returns the pixels per point to shape text of size pt at
// when scale is wanted: scale, or less when that passes
// word.LayoutMaxShapePx.
func shapeScale(pt, scale float64) float64 {
	if pt*scale > word.LayoutMaxShapePx {
		return word.LayoutMaxShapePx / pt
	}
	return scale
}

// TextStyle is the display formatting of a piece of text.
type TextStyle struct {
	Font      font.Font
	Family    string
	Size      float64 // points, after super/subscript or small-caps scaling
	Color     color.NRGBA
	Underline bool
	Strike    bool
	Highlight color.NRGBA // highlight or character shading; A == 0: none
	Shift     float64     // baseline shift in points, up positive
	Hidden    bool
	// Revealed is hidden text laid out and shown (SetShowHidden).
	Revealed bool
}

type measureKey struct {
	font font.Font
	size float64
	text string
}

// measured is the shaped width of a string: one advance per rune (a
// cluster's advance is shared by its runes) and the font's line metrics:
// Gio's, and Word's (wasc, wdesc; see gui.WordMetrics), which decide how
// tall a line mixing fonts is.
type measured struct {
	adv           []float32
	ascent, desc  float64
	wasc, wdesc   float64
	width         float64
	trailingSpace float64
}

type measurer struct {
	shaper *text.Shaper
	cache  map[measureKey]*measured
	covers map[measureKey]bool
}

func (m *measurer) measure(st *TextStyle, s string) *measured {
	k := measureKey{st.Font, st.Size, s}
	if r, ok := m.cache[k]; ok {
		return r
	}
	n := 0
	for range s {
		n++
	}
	r := &measured{adv: make([]float32, n)}
	if !(st.Size > 0) {
		// A zero, negative (or NaN) size from a file: the text takes no room.
		if m.cache == nil {
			m.cache = map[measureKey]*measured{}
		}
		m.cache[k] = r
		return r
	}
	sc := shapeScale(st.Size, measureScale) // shaping is linear: any scale measures the same
	shaped := s
	if s == "" {
		// An empty string (a paragraph mark, an empty paragraph, an object's
		// line metrics) is shaped by Gio in the shaper's first font, not in
		// st.Font: Calibri's taller lines on every empty paragraph of a Times
		// document. A space gives the metrics of the font asked for; it has
		// no runes to measure, so the width stays 0.
		shaped = " "
	}
	m.shaper.LayoutString(text.Parameters{
		Font:             st.Font,
		PxPerEm:          fixed.Int26_6(st.Size * sc * 64),
		MaxWidth:         word.LayoutUnwrappedWidth,
		MaxLines:         1,
		DisableSpaceTrim: true,
	}, shaped)
	i := 0
	var cluster float64
	first := true
	for {
		g, ok := m.shaper.NextGlyph()
		if !ok {
			break
		}
		if first {
			r.ascent = float64(g.Ascent) / 64 / sc
			r.desc = float64(g.Descent) / 64 / sc
			first = false
		}
		if a, d, ok := gui.WordMetrics(m.shaper, g.ID); ok {
			r.wasc, r.wdesc = max(r.wasc, a*st.Size), max(r.wdesc, d*st.Size)
		}
		cluster += float64(g.Advance) / 64 / sc
		if g.Flags&text.FlagClusterBreak != 0 && g.Runes > 0 {
			per := cluster / float64(g.Runes)
			for j := 0; j < int(g.Runes) && i < n; j++ {
				r.adv[i] = float32(per)
				i++
			}
			cluster = 0
		}
	}
	if r.wasc == 0 && r.wdesc == 0 {
		r.wasc, r.wdesc = r.ascent, r.desc
	}
	rs := []rune(s)
	for _, a := range r.adv {
		r.width += float64(a)
	}
	for j := len(rs) - 1; j >= 0 && rs[j] == ' '; j-- {
		r.trailingSpace += float64(r.adv[j])
	}
	if m.cache == nil {
		m.cache = map[measureKey]*measured{}
	}
	m.cache[k] = r
	return r
}

// has reports whether the font family itself (not a fallback face) has a
// glyph for every rune of s. Without a FontLibrary shaper (tests) nothing
// is known and it reports false.
func (m *measurer) has(st *TextStyle, family string, s string) bool {
	k := measureKey{st.Font, 0, family + "\x00" + s}
	if v, ok := m.covers[k]; ok {
		return v
	}
	m.shaper.LayoutString(text.Parameters{Font: st.Font, PxPerEm: fixed.I(16), MaxWidth: word.LayoutUnwrappedWidth, MaxLines: 1}, s)
	ok := true
	for {
		g, more := m.shaper.NextGlyph()
		if !more {
			break
		}
		if g.Flags&text.FlagParagraphBreak == 0 && (uint32(g.ID) == 0 || !strings.EqualFold(gui.GlyphFamily(m.shaper, g.ID), family)) {
			ok = false
		}
	}
	if m.covers == nil {
		m.covers = map[measureKey]bool{}
	}
	m.covers[k] = ok
	return ok
}

// highlightColors are Word's named highlight colors.
var highlightColors = map[string]uint32{
	"yellow": 0xFFFF00, "green": 0x00FF00, "cyan": 0x00FFFF, "magenta": 0xFF00FF,
	"blue": 0x0000FF, "red": 0xFF0000, "darkBlue": 0x000080, "darkCyan": 0x008080,
	"darkGreen": 0x008000, "darkMagenta": 0x800080, "darkRed": 0x800000,
	"darkYellow": 0x808000, "darkGray": 0x808080, "lightGray": 0xC0C0C0, "black": 0x000000,
	"white": 0xFFFFFF,
}

// styleOf converts resolved run properties into a display style.
func styleOf(rp model.RunProps) *TextStyle {
	st := &TextStyle{Family: rp.Font, Size: rp.Size, Color: colors.HexOr(rp.Color, colors.RGB(0))}
	st.Font = font.Font{Typeface: gui.Typeface(rp.Font)}
	if rp.Bold.Bool(false) {
		st.Font.Weight = font.Bold
	}
	if rp.Italic.Bool(false) {
		st.Font.Style = font.Italic
	}
	st.Underline = rp.Underline != model.UnderlineUnset && rp.Underline != model.UnderlineNone
	st.Strike = rp.Strike.Bool(false)
	st.Hidden = rp.Hidden.Bool(false)
	if h := rp.Highlight; h != "" && h != "none" {
		if v, ok := highlightColors[h]; ok {
			st.Highlight = colors.RGB(v)
		} else if c, ok := colors.ParseHex(h); ok {
			st.Highlight = c
		}
	}
	// Character shading fills the same box as highlighting, which covers
	// it when the text has both.
	if c, ok := colors.ParseHex(rp.Shading); ok && st.Highlight.A == 0 {
		st.Highlight = c
	}
	switch rp.Vert {
	case model.VertSuper:
		st.Shift = rp.Size * 0.33
		st.Size = rp.Size * 0.65
	case model.VertSub:
		st.Shift = -rp.Size * 0.14
		st.Size = rp.Size * 0.65
	}
	if p := rp.Position; p != 0 && !math.IsNaN(p) && !math.IsInf(p, 0) {
		st.Shift += max(min(p, word.LayoutMaxPosition), -word.LayoutMaxPosition)
	}
	return st
}

// symbolMap translates the private-use characters of the Symbol and
// Wingdings fonts used for bullets into Unicode, for when the font isn't
// there (or the text isn't in it).
var symbolMap = map[rune]rune{
	0xF0B7: '•', 0xF0A7: '▪', 0xF06F: '○', 0xF0D8: '➢', 0xF0FC: '✓',
	0xF076: '❖', 0xF0E8: '➔', 0xF0A8: '□', 0xF06E: '■', 0xF071: '❑',
}

// symbolLow and symbolHigh are the characters of the Symbol font, which
// has its own code for each instead of Unicode's: the Greek alphabet on
// the letters (m is μ, W is Ω) and mathematical signs elsewhere.
// symbolLow starts at code 0x20 and symbolHigh at 0xA0; U+FFFD is a code
// with no character.
var (
	symbolLow  = []rune(" !\u2200#\u2203%&\u220B()\u2217+,\u2212./0123456789:;<=>?\u2245\u0391\u0392\u03A7\u0394\u0395\u03A6\u0393\u0397\u0399\u03D1\u039A\u039B\u039C\u039D\u039F\u03A0\u0398\u03A1\u03A3\u03A4\u03A5\u03C2\u03A9\u039E\u03A8\u0396[\u2234]\u22A5_\u203E\u03B1\u03B2\u03C7\u03B4\u03B5\u03C6\u03B3\u03B7\u03B9\u03D5\u03BA\u03BB\u03BC\u03BD\u03BF\u03C0\u03B8\u03C1\u03C3\u03C4\u03C5\u03D6\u03C9\u03BE\u03C8\u03B6{|}\u223C")
	symbolHigh = []rune("\u20AC\u03D2\u2032\u2264\u2044\u221E\u0192\u2663\u2666\u2665\u2660\u2194\u2190\u2191\u2192\u2193\u00B0\u00B1\u2033\u2265\u00D7\u221D\u2202\u2022\u00F7\u2260\u2261\u2248\u2026\u23D0\u23AF\u21B5\u2135\u2111\u211C\u2118\u2297\u2295\u2205\u2229\u222A\u2283\u2287\u2284\u2282\u2286\u2208\u2209\u2220\u2207\u00AE\u00A9\u2122\u220F\u221A\u22C5\u00AC\u2227\u2228\u21D4\u21D0\u21D1\u21D2\u21D3\u25CA\u2329\u00AE\u00A9\u2122\u2211\u239B\u239C\u239D\u23A1\u23A2\u23A3\u23A7\u23A8\u23A9\u23AA\uFFFD\u232A\u222B\u2320\u23AE\u2321\u239E\u239F\u23A0\u23A4\u23A5\u23A6\u23AB\u23AC\u23AD")
)

// symbolText returns text as it is to be drawn, given the font it is
// in. Text in the Symbol font is put into Unicode, whether Word stored
// it by the font's codes (m) or in the private-use range it keeps symbol
// fonts' characters in (U+F06D): no font has anything to draw there but
// the old Symbol itself, and today's Symbol goes by Unicode. Other text
// has only the private-use characters used for bullets translated
// (mapSymbols).
func symbolText(s, font string) string {
	if !strings.EqualFold(font, "Symbol") {
		return mapSymbols(s)
	}
	return strings.Map(func(r rune) rune {
		if r >= 0xF000 && r <= 0xF0FF {
			r -= 0xF000
		}
		var m rune = 0xFFFD
		switch {
		case r >= 0x20 && r < 0x7F:
			m = symbolLow[r-0x20]
		case r >= 0xA0 && r < 0xFF:
			m = symbolHigh[r-0xA0]
		default:
			return r
		}
		if m == 0xFFFD {
			return r
		}
		return m
	}, s)
}

func mapSymbols(s string) string {
	if !strings.ContainsFunc(s, func(r rune) bool { return r >= 0xF000 && r <= 0xF0FF }) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r < 0xF000 || r > 0xF0FF {
			return r
		}
		if m, ok := symbolMap[r]; ok {
			return m
		}
		return r - 0xF000
	}, s)
}

// upper uppercases rune by rune, keeping the rune count (caret offsets).
func upper(s string) string {
	return strings.Map(unicode.ToUpper, s)
}
