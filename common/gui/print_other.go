// Platforms without OfficeLite's own printing: the Print page opens a PDF
// instead (PrintViaPDF).

//go:build !windows

package gui

import "officelite/common/pdf"

// HasPrintDialog reports whether Print can print.
func HasPrintDialog() bool { return false }

// printDocument returns ErrNoFileDialog.
func printDocument(*FileDialog, string, *pdf.Document, int) (string, int, error) {
	return "", 0, ErrNoFileDialog
}
