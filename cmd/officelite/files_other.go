// Everywhere but on a Mac, files come on the command line only.

//go:build !darwin

package main

import "gioui.org/app"

// blankUnlessFile calls decide(false) at once: no file is on its way.
func blankUnlessFile(decide func(file bool)) { decide(false) }

// runApp runs the windows until the program exits.
func runApp(func(path string)) { app.Main() }
