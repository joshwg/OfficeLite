// Where the browser build has the settings: as on the system the browser
// runs on, but in the window, since a page has no system menu.

//go:build js

package gui

import (
	"strings"
	"syscall/js"
)

// systemSettingsHome is Options on the File page in a browser on Windows,
// and the application menu in the window elsewhere.
func systemSettingsHome() settingsHome {
	nav := js.Global().Get("navigator")
	if nav.Truthy() {
		if ua := nav.Get("userAgent"); ua.Truthy() && strings.Contains(ua.String(), "Windows") {
			return settingsInFile
		}
	}
	return settingsInWindowMenu
}
