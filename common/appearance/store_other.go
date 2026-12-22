// The appearance setting on the desktop: keys of the per-user settings
// file (common/autorecover's settings.json).

//go:build !js

package appearance

import "officelite/common/autorecover"

// stored is key's value in the settings file, if there is one.
func stored(key string) (string, bool) {
	s, ok := autorecover.Setting(key).(string)
	return s, ok
}

// store writes key's value to the settings file.
func store(key, value string) error { return autorecover.SaveSetting(key, value) }
