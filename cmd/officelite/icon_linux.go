// The program icon for the windows' title bars and the taskbar on Linux,
// where the window has to carry it (gui.WindowIcon).

package main

import (
	_ "embed"

	"officelite/common/gui"
)

//go:embed officelite.png
var iconPNG []byte

func init() { gui.AppIcon = iconPNG }
