// Package appearance is the light or dark mode setting: Automatic (light
// by day, dark at night), Light or Dark, and the page and text colors the
// user picked for documents in dark mode. The desktop app keeps it in the
// settings file. In the browser it belongs to the user's account on the
// web server; the app reads and writes the page's copy in localStorage,
// which web/server/static/theme.js keeps in step with the account.
package appearance

import (
	"strconv"
	"sync"
	"time"

	"officelite/common/colors"
	"officelite/common/limits"
)

// DefaultDarkPage and DefaultDarkText are dark mode's document page and
// text colors until the user picks others: a deep indigo page (a step
// lighter than the area around Word's pages) and near-white text. The
// app's dark palette (common/gui/palette.go) and the Account page use them.
const (
	DefaultDarkPage = "#1E1C2A"
	DefaultDarkText = "#F5F3FA"
)

// The setting's keys: in the settings file, and (as localStorage keys,
// see store_js.go) in the browser.
const (
	modeKey     = "appearance"
	darkPageKey = "darkPage"
	darkTextKey = "darkText"
)

// Mode is the user's choice of appearance.
type Mode int

const (
	Auto  Mode = iota // light during the day, dark at night
	Light             // always light
	Dark              // always dark
)

// Modes are the choices in the order the settings list them.
var Modes = []Mode{Auto, Light, Dark}

// names are the modes as stored: in the settings file and in
// localStorage, shared with web/server/static/theme.js.
var names = [...]string{Auto: "auto", Light: "light", Dark: "dark"}

// String is the mode's stored name.
func (m Mode) String() string {
	if m < 0 || int(m) >= len(names) {
		return names[Auto]
	}
	return names[m]
}

// Label is the mode as the settings show it.
func (m Mode) Label() string {
	switch m {
	case Light:
		return "Light"
	case Dark:
		return "Dark"
	}
	return "Automatic"
}

// Parse reads a stored mode name; ok is false for anything else.
func Parse(s string) (m Mode, ok bool) {
	for i, n := range names {
		if s == n {
			return Mode(i), true
		}
	}
	return Auto, false
}

// IsNight reports whether t is in the hours the Automatic appearance is
// dark (limits.AppearanceNightFrom until limits.AppearanceNightUntil,
// local time).
func IsNight(t time.Time) bool {
	h := t.Hour()
	return h >= limits.AppearanceNightFrom || h < limits.AppearanceNightUntil
}

// NightHours names the hours the Automatic appearance is dark: "7 p.m. to
// 7 a.m.".
func NightHours() string {
	return hourLabel(limits.AppearanceNightFrom) + " to " + hourLabel(limits.AppearanceNightUntil)
}

// hourLabel is hour h (0–23) on a 12-hour clock: "7 p.m.".
func hourLabel(h int) string {
	suffix := " a.m."
	if h >= 12 {
		suffix = " p.m."
	}
	h %= 12
	if h == 0 {
		h = 12
	}
	return strconv.Itoa(h) + suffix
}

// IsDark reports whether mode m is dark at time t.
func (m Mode) IsDark(t time.Time) bool {
	switch m {
	case Light:
		return false
	case Dark:
		return true
	}
	return IsNight(t)
}

var state struct {
	sync.Mutex
	loaded bool
	mode   Mode
	chosen bool // the user has picked a mode (it was stored)

	page, text string // dark mode's document colors, "#RRGGBB"; "" = the default
}

// load reads the stored mode once per process; state must be locked.
func load() {
	if state.loaded {
		return
	}
	state.loaded = true
	state.mode, state.chosen = Auto, false
	if s, ok := stored(modeKey); ok {
		if m, ok := Parse(s); ok {
			state.mode, state.chosen = m, true
		}
	}
	state.page, _ = ParseColor(storedOr(darkPageKey))
	state.text, _ = ParseColor(storedOr(darkTextKey))
}

// storedOr is key's stored value, "" when there is none.
func storedOr(key string) string {
	s, _ := stored(key)
	return s
}

// ParseColor reads a stored dark mode color: "#RRGGBB" (or "RRGGBB"), or ""
// for the default. It returns the color as stored, "#RRGGBB" upper case;
// ok is false (and the color "") for anything else.
func ParseColor(s string) (string, bool) {
	if s == "" {
		return "", true
	}
	c, ok := colors.ParseHex(s)
	if !ok || len(s) > len("#RRGGBB") {
		return "", false
	}
	return "#" + colors.Hex(c), true
}

// Current is the mode the user chose; Automatic until they choose.
func Current() Mode {
	state.Lock()
	defer state.Unlock()
	load()
	return state.mode
}

// Chosen reports whether the user has ever chosen a mode: until they
// have, the app asks at its first start.
func Chosen() bool {
	state.Lock()
	defer state.Unlock()
	load()
	return state.chosen
}

// Set changes the mode for every window of this process and stores it
// for later ones.
func Set(m Mode) error {
	state.Lock()
	defer state.Unlock()
	load()
	state.mode, state.chosen = m, true
	return store(modeKey, m.String())
}

// DarkColors are the page (or cell) and text colors the user picked for
// documents in dark mode, "#RRGGBB"; "" for one they left at its default.
func DarkColors() (page, text string) {
	state.Lock()
	defer state.Unlock()
	load()
	return state.page, state.text
}

// SetDarkColors changes dark mode's document colors ("#RRGGBB", or "" for
// the default; anything else is taken as "") and stores them.
func SetDarkColors(page, text string) error {
	state.Lock()
	defer state.Unlock()
	load()
	state.page, _ = ParseColor(page)
	state.text, _ = ParseColor(text)
	if err := store(darkPageKey, state.page); err != nil {
		return err
	}
	return store(darkTextKey, state.text)
}

// Reload forgets the mode read, so the next Current reads it again: in
// the browser, after another tab or a site page changed it.
func Reload() {
	state.Lock()
	defer state.Unlock()
	state.loaded = false
}
