//go:build !js

package proof

// defaultRemote is nil outside the browser: the settings are in the
// settings file and the words in dictionary.txt.
func defaultRemote() remote { return nil }
