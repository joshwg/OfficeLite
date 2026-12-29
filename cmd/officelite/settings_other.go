//go:build !darwin || ios

package main

// handleSettingsMenu does nothing here: elsewhere the settings are opened
// from the window (common/gui/settings.go).
func handleSettingsMenu() {}
