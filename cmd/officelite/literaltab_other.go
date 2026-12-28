//go:build !darwin || ios

package main

// handleLiteralTab does nothing here: elsewhere Gio delivers Ctrl+Tab
// (literaltab_darwin.go).
func handleLiteralTab() {}
