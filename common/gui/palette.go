// Palette: the chrome's light and dark colors, the switch between them at
// the start of a frame, and the watcher that wakes the windows when the
// Automatic appearance turns from day to night or the user picks another
// mode. In dark mode documents (Word's pages, Excel's cells) go dark as in
// Office's dark mode: DocColor turns each color the file gives over, white
// becoming the page color and black the text color, which the user may
// pick. A file keeps its colors; only the screen shows them turned.

package gui

import (
	"image/color"
	"log"
	"sync"
	"time"

	"officelite/common/appearance"
	"officelite/common/colors"
	"officelite/common/limits"
)

// Palette is a set of chrome colors, one per role.
type Palette struct {
	ChromeBG   color.NRGBA // the ribbon, menu bar, status bar, dialogs' ground
	ChromeLine color.NRGBA // borders and separators
	ChromeText color.NRGBA // text and icons
	MutedText  color.NRGBA // secondary text
	HoverBG    color.NRGBA // a control under the pointer
	PressedBG  color.NRGBA // a control held down
	ErrorText  color.NRGBA // error messages
	Surface    color.NRGBA // panels, menus, lists and fields: white in light mode
	InsetBG    color.NRGBA // a well inside a panel (the pivot field list's boxes)
	CanvasBG   color.NRGBA // around Word's pages
	Shadow     color.NRGBA // drop shadows under panels and menus
	Dim        color.NRGBA // over the window behind a modal dialog

	ScrollTrack, ScrollThumb, ScrollHot, ScrollPressed, ScrollArrow color.NRGBA

	HeaderBG, HeaderLine, HeaderText color.NRGBA // Excel's row and column headings
	HeaderSelBG                      color.NRGBA // a heading of the selection

	// AccentTintMix is how far an accent is mixed toward Surface for its
	// tint (a selection on a surface); AccentTextLight is the lightness
	// (0–1) of the accent used as text or icon color on a surface, 0 to
	// use the accent itself.
	AccentTintMix   float64
	AccentTextLight float64

	// DocPage and DocInk are a document's page (or cell) and text colors:
	// white and black in light mode; in dark mode the defaults of the
	// colors the user may pick. DocSel is a selection on a document's
	// page.
	DocPage, DocInk, DocSel color.NRGBA
}

// LightPalette is OfficeLite's light chrome: Office's grays.
var LightPalette = Palette{
	ChromeBG:   colors.RGB(0xF3F3F3),
	ChromeLine: colors.RGB(0xD4D4D4),
	ChromeText: colors.RGB(0x262626),
	MutedText:  colors.RGB(0x6E6E6E),
	HoverBG:    colors.RGB(0xE6E6E6),
	PressedBG:  colors.RGB(0xDADADA),
	ErrorText:  colors.RGB(0xC42B1C),
	Surface:    colors.White,
	InsetBG:    colors.RGB(0xF8F8F8),
	CanvasBG:   colors.RGB(0xE3E3E3),
	Shadow:     colors.RGBA(0, 0, 0, 0x22),
	Dim:        colors.RGBA(0, 0, 0, 0x30),

	ScrollTrack:   colors.RGB(0xF1F1F1),
	ScrollThumb:   colors.RGB(0xC1C1C1),
	ScrollHot:     colors.RGB(0xA8A8A8),
	ScrollPressed: colors.RGB(0x787878),
	ScrollArrow:   colors.RGB(0x606060),

	HeaderBG:    colors.RGB(0xF5F5F5),
	HeaderLine:  colors.RGB(0xD4D4D4),
	HeaderText:  colors.RGB(0x444444),
	HeaderSelBG: colors.RGB(0xF6E2C6),

	AccentTintMix: 0.85,

	DocPage: colors.White,
	DocInk:  colors.Black,
	DocSel:  colors.RGB(0xDDD3F7),
}

// DarkPalette is the dark chrome: a deep indigo night, lavender-white
// text, the violet and amber accents lifted to read on it. The site's
// dark theme (web/server/static/style.css) uses the same colors.
var DarkPalette = Palette{
	ChromeBG:   colors.RGB(0x1B1928),
	ChromeLine: colors.RGB(0x3A3651),
	ChromeText: colors.RGB(0xECE9F7),
	MutedText:  colors.RGB(0xA9A4C2),
	HoverBG:    colors.RGB(0x2E2A44),
	PressedBG:  colors.RGB(0x3A3654),
	ErrorText:  colors.RGB(0xFF8A7A),
	Surface:    colors.RGB(0x232034),
	InsetBG:    colors.RGB(0x1E1B2D),
	CanvasBG:   colors.RGB(0x121019),
	Shadow:     colors.RGBA(0, 0, 0, 0x60),
	Dim:        colors.RGBA(0x08, 0x06, 0x12, 0x80),

	ScrollTrack:   colors.RGB(0x1E1B2D),
	ScrollThumb:   colors.RGB(0x4A4566),
	ScrollHot:     colors.RGB(0x5E587E),
	ScrollPressed: colors.RGB(0x7A7399),
	ScrollArrow:   colors.RGB(0xB8B3D1),

	HeaderBG:    colors.RGB(0x232034),
	HeaderLine:  colors.RGB(0x3A3651),
	HeaderText:  colors.RGB(0xC9C5DC),
	HeaderSelBG: colors.RGB(0x4A3822),

	AccentTintMix:   0.72,
	AccentTextLight: 0.74,

	DocPage: colors.HexOr(appearance.DefaultDarkPage, colors.Black),
	DocInk:  colors.HexOr(appearance.DefaultDarkText, colors.White),
	DocSel:  colors.RGB(0x4B3F7E),
}

// The chrome colors in use, from LightPalette or DarkPalette. They change
// only at the start of a frame (Theme.Frame), while no window is laying
// out.
var (
	ChromeBG   = LightPalette.ChromeBG
	ChromeLine = LightPalette.ChromeLine
	ChromeText = LightPalette.ChromeText
	MutedText  = LightPalette.MutedText
	HoverBG    = LightPalette.HoverBG
	PressedBG  = LightPalette.PressedBG
	ErrorText  = LightPalette.ErrorText
	Surface    = LightPalette.Surface
	InsetBG    = LightPalette.InsetBG
	CanvasBG   = LightPalette.CanvasBG
	Shadow     = LightPalette.Shadow
	Dim        = LightPalette.Dim

	ScrollTrack   = LightPalette.ScrollTrack
	ScrollThumb   = LightPalette.ScrollThumb
	ScrollHot     = LightPalette.ScrollHot
	ScrollPressed = LightPalette.ScrollPressed
	ScrollArrow   = LightPalette.ScrollArrow

	HeaderBG    = LightPalette.HeaderBG
	HeaderLine  = LightPalette.HeaderLine
	HeaderText  = LightPalette.HeaderText
	HeaderSelBG = LightPalette.HeaderSelBG

	// DocPage and DocInk are the document colors in use: the palette's,
	// or in dark mode the ones the user picked. DocSel is the palette's.
	DocPage = LightPalette.DocPage
	DocInk  = LightPalette.DocInk
	DocSel  = LightPalette.DocSel
)

// current is the palette in use; palMu guards it and the variables above:
// windows hold it for reading while they lay out a frame, and a switch
// takes it for writing between frames.
var (
	palMu   sync.RWMutex
	current = &LightPalette
	palGen  int // counts switches, so each Theme notices one
)

// docColors are what DocColor has turned for the dark page, so that each
// color is worked out once per palette switch: windows lay out at once,
// holding palMu for reading.
var docColors sync.Map // color.NRGBA → color.NRGBA

// apply makes p the palette in use, with page and ink as the document
// colors; palMu must be held for writing.
func apply(p *Palette, page, ink color.NRGBA) {
	current = p
	palGen++
	DocPage, DocInk, DocSel = page, ink, p.DocSel
	docColors.Clear()
	ChromeBG, ChromeLine, ChromeText, MutedText = p.ChromeBG, p.ChromeLine, p.ChromeText, p.MutedText
	HoverBG, PressedBG, ErrorText, Surface = p.HoverBG, p.PressedBG, p.ErrorText, p.Surface
	InsetBG, CanvasBG, Shadow, Dim = p.InsetBG, p.CanvasBG, p.Shadow, p.Dim
	ScrollTrack, ScrollThumb, ScrollHot, ScrollPressed, ScrollArrow = p.ScrollTrack, p.ScrollThumb, p.ScrollHot, p.ScrollPressed, p.ScrollArrow
	HeaderBG, HeaderLine, HeaderText, HeaderSelBG = p.HeaderBG, p.HeaderLine, p.HeaderText, p.HeaderSelBG
}

// paletteFor is the palette mode m calls for at time t.
func paletteFor(m appearance.Mode, t time.Time) *Palette {
	if m.IsDark(t) {
		return &DarkPalette
	}
	return &LightPalette
}

// docColorsFor are the document colors with palette p: in dark mode the
// ones the user picked, where they did.
func docColorsFor(p *Palette) (page, ink color.NRGBA) {
	page, ink = p.DocPage, p.DocInk
	if p == &DarkPalette {
		pg, tx := appearance.DarkColors()
		page, ink = colors.HexOr(pg, page), colors.HexOr(tx, ink)
	}
	return page, ink
}

// DocColor is a document's color c as the screen shows it: c itself in
// light mode; in dark mode turned over for the dark page (see
// colors.ForDark), white becoming DocPage and black DocInk. Call it while
// laying out a frame. A picture keeps its colors.
func DocColor(c color.NRGBA) color.NRGBA {
	if current != &DarkPalette {
		return c
	}
	if v, ok := docColors.Load(c); ok {
		return v.(color.NRGBA)
	}
	d := colors.ForDark(c, DocPage, DocInk)
	docColors.Store(c, d)
	return d
}

// IsDark reports whether the dark palette is in use. Call it while laying
// out a frame (between Theme.Frame and its release), when the palette
// can't change.
func IsDark() bool { return current == &DarkPalette }

// usePalette switches to p, with the document colors the user picked, if
// they aren't in use already. It must not be called while holding palMu
// (as during a frame).
func usePalette(p *Palette) {
	page, ink := docColorsFor(p)
	palMu.Lock()
	defer palMu.Unlock()
	if current != p || DocPage != page || DocInk != ink {
		apply(p, page, ink)
	}
}

// Frame starts a frame of t's window: it switches the palette if the
// appearance setting (or, when Automatic, the time of day) calls for the
// other one, brings t's own colors up to date, and holds the palette
// until the returned release is called, once the frame is laid out.
func (t *Theme) Frame() (release func()) {
	usePalette(paletteFor(appearance.Current(), time.Now()))
	palMu.RLock()
	if t.gen != palGen {
		t.refresh()
	}
	return palMu.RUnlock
}

// refresh derives t's colors from the palette in use; palMu must be held.
func (t *Theme) refresh() {
	p := current
	t.gen = palGen
	t.AccentTint = colors.Mix(t.Accent, p.Surface, p.AccentTintMix)
	t.AccentText = t.Accent
	if p.AccentTextLight > 0 {
		h, s, _ := colors.ToHSL(t.Accent)
		t.AccentText = colors.FromHSL(h, s, p.AccentTextLight)
	}
	t.Theme.Fg = p.ChromeText
	t.Theme.Bg = p.Surface
	t.Theme.ContrastBg = t.Accent
	t.Theme.ContrastFg = colors.White
}

// watchers are the wake functions (each window's Invalidate) of the open
// windows, called when the palette is to change.
var watchers struct {
	sync.Mutex
	wakes   map[int]func()
	next    int
	running bool
}

// WatchAppearance has wake called (from another goroutine) whenever the
// window should redraw in the other palette: the Automatic appearance
// turned from day to night or back, or the user picked another mode here
// or in another OfficeLite (or, in the browser, another tab). Call the
// returned stop when the window closes.
func WatchAppearance(wake func()) (stop func()) {
	watchers.Lock()
	defer watchers.Unlock()
	if watchers.wakes == nil {
		watchers.wakes = map[int]func(){}
	}
	id := watchers.next
	watchers.next++
	watchers.wakes[id] = wake
	if !watchers.running {
		watchers.running = true
		go watchAppearance()
	}
	return func() {
		watchers.Lock()
		defer watchers.Unlock()
		delete(watchers.wakes, id)
	}
}

// watchAppearance looks every limits.AppearanceCheckEvery whether the
// palette called for differs from the one in use, rereading the stored
// setting so that a change elsewhere is seen, and wakes the windows when
// it does. It runs for the life of the process.
func watchAppearance() {
	for range time.Tick(limits.AppearanceCheckEvery) {
		appearance.Reload()
		want := paletteFor(appearance.Current(), time.Now())
		page, ink := docColorsFor(want)
		palMu.RLock()
		stale := want != current || page != DocPage || ink != DocInk
		palMu.RUnlock()
		if stale {
			wakeAll()
		}
	}
}

// wakeAll asks every watching window for a frame.
func wakeAll() {
	watchers.Lock()
	wakes := make([]func(), 0, len(watchers.wakes))
	for _, w := range watchers.wakes {
		wakes = append(wakes, w)
	}
	watchers.Unlock()
	for _, w := range wakes {
		w()
	}
}

// SetAppearance changes the appearance mode, stores it, and has every
// window of this process redraw in it.
func SetAppearance(m appearance.Mode) {
	if err := appearance.Set(m); err != nil {
		log.Printf("save appearance setting: %v", err)
	}
	wakeAll()
}

// SetDarkColors changes the page and text colors of documents in dark
// mode ("#RRGGBB", or "" for the default), stores them, and has every
// window of this process redraw with them.
func SetDarkColors(page, text string) {
	if err := appearance.SetDarkColors(page, text); err != nil {
		log.Printf("save dark mode colors: %v", err)
	}
	wakeAll()
}

// UsePalette switches to the dark palette, or back to the light one,
// whatever the appearance setting: for the screenshot tools, which lay out
// without Theme.Frame, and tests. Call it before making their Theme.
func UsePalette(dark bool) {
	if dark {
		usePalette(&DarkPalette)
	} else {
		usePalette(&LightPalette)
	}
}
