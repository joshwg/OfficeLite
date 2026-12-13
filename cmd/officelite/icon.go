// The go:generate directive that redraws the program icon.

package main

// The icon (officelite.png, officelite.ico, and officelite.icns for the Mac
// application) and the Windows resource that embeds it in the .exe
// (rsrc_windows_amd64.syso) are drawn by mkicon.
//go:generate go run ../mkicon
