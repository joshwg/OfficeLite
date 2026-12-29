// Where the settings are found, by system: on a Mac "Settings…" (Cmd+,)
// in the system's application menu, on Linux the same item (Ctrl+,) in an
// application menu at the left of the window's own menu bar, and on
// Windows "Options" at the foot of the File page, as in Office. The
// browser follows the system it runs on. The page itself is the same
// everywhere (SettingsRows).

package gui

import (
	"slices"
	"sync"
	"sync/atomic"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"officelite/common/version"
)

// settingsHome is a place the settings are opened from.
type settingsHome int

const (
	settingsInFile       settingsHome = iota // Options on the File page (Windows)
	settingsInWindowMenu                     // an application menu in the window's menu bar (Linux)
	settingsInSystemMenu                     // the system's application menu (a Mac)
)

// settingsAt is where this system has the settings; tests change it.
var settingsAt = systemSettingsHome()

// MenuApp is the Menu of a MenuEvent from the application menu, whose
// only item is Settings.
const MenuApp = -1

// SettingsKey reports whether Cmd+, (Ctrl+, on Linux) opens the settings.
// Windows has no such custom.
func SettingsKey() bool { return settingsAt != settingsInFile }

// settingsShortcut is the settings' shortcut as shown in the menu.
func settingsShortcut() string {
	if key.ModShortcut == key.ModCommand {
		return "Cmd+,"
	}
	return "Ctrl+,"
}

// SettingsPlace says where the settings are, for use in a sentence.
func SettingsPlace() string {
	if settingsAt == settingsInFile {
		return "Options on the File menu"
	}
	return "Settings (" + settingsShortcut() + ")"
}

// settingsName is the settings page's title.
func settingsName() string {
	if settingsAt == settingsInFile {
		return "Options"
	}
	return "Settings"
}

// appMenu is the application menu of the window's own menu bar.
func appMenu() Menu {
	return Menu{Label: version.Product, Items: []MenuItem{
		{Label: "Settings…", Shortcut: settingsShortcut(), Tip: "Change AutoRecover, AutoSave, appearance and proofing."},
	}}
}

// SettingsRows are the settings page's rows. ext is the file type the
// app's AutoSave writes, such as ".docx".
func (b *Backstage) SettingsRows(th *Theme, ext string) []layout.Widget {
	return slices.Concat(b.AutoRecoverRows(th), b.AutoSaveRows(th, ext), b.AppearanceRows(th), b.ProofingRows(th))
}

// settingsWindows are the open windows that can show the settings, the
// one last focused at the end.
var settingsWindows struct {
	sync.Mutex
	ws []*SettingsTarget
}

// SettingsTarget lets the system's application menu, which belongs to no
// window, open the settings in the window last used.
type SettingsTarget struct {
	wake  func()
	asked atomic.Bool
}

// Open lists the window as one that can show the settings; wake has it
// draw. The function returned takes it off the list, when it closes.
func (t *SettingsTarget) Open(wake func()) (closed func()) {
	t.wake = wake
	settingsWindows.Lock()
	defer settingsWindows.Unlock()
	settingsWindows.ws = append(settingsWindows.ws, t)
	return func() {
		settingsWindows.Lock()
		defer settingsWindows.Unlock()
		settingsWindows.ws = slices.DeleteFunc(settingsWindows.ws, func(w *SettingsTarget) bool { return w == t })
	}
}

// Event notes from the window's events when it gets the focus.
func (t *SettingsTarget) Event(e event.Event) {
	if c, ok := e.(app.ConfigEvent); ok && c.Config.Focused {
		t.focused()
	}
}

// focused makes the window the one last used.
func (t *SettingsTarget) focused() {
	settingsWindows.Lock()
	defer settingsWindows.Unlock()
	if i := slices.Index(settingsWindows.ws, t); i >= 0 {
		settingsWindows.ws = append(slices.Delete(settingsWindows.ws, i, i+1), t)
	}
}

// Asked reports, once, that the settings were asked for in this window.
func (t *SettingsTarget) Asked() bool { return t.asked.Swap(false) }

// CanShowSettings reports whether a window is open to show the settings.
func CanShowSettings() bool {
	settingsWindows.Lock()
	defer settingsWindows.Unlock()
	return len(settingsWindows.ws) > 0
}

// RequestSettings asks the window last used to show the settings.
func RequestSettings() {
	settingsWindows.Lock()
	var t *SettingsTarget
	if n := len(settingsWindows.ws); n > 0 {
		t = settingsWindows.ws[n-1]
	}
	settingsWindows.Unlock()
	if t != nil {
		t.asked.Store(true)
		t.wake()
	}
}
