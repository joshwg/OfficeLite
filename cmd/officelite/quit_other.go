//go:build !darwin || ios

package main

// handleQuit does nothing here: only macOS has an application-wide Quit
// that bypasses the windows (quit_darwin.go).
func handleQuit(quit func()) {}
