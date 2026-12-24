// The go:generate directive that redraws the program icon.

package main

// The icon (officelite.png, officelite.ico, and officelite.icns for the Mac
// application) and the Windows resource that embeds it in the .exe
// (rsrc_windows_amd64.syso) are drawn by mkicon,
// with the apps' own icons for the start window (common/gui/wordlite.png
// and excellite.png).
//go:generate go run ../mkicon -apps ../../common/gui
