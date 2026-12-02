// The desktop's Open dialogs give a path, so the picked file's name is
// never needed (see pickedname_js.go for the browser).

//go:build !js

package gui

// watchPicked does nothing on the desktop.
func watchPicked() {}

// picked is always "" on the desktop.
func picked() string { return "" }
