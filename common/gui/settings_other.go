// Where the desktop builds have the settings (settings.go).

//go:build !js

package gui

import "runtime"

// systemSettingsHome is the place this system's applications have their
// settings.
func systemSettingsHome() settingsHome {
	switch runtime.GOOS {
	case "windows":
		return settingsInFile
	case "darwin":
		return settingsInSystemMenu
	}
	return settingsInWindowMenu
}
