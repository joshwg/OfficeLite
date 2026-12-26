//go:build ffi_no_embed || !(darwin || (windows && amd64))

package ffi

// extractEmbedded does nothing where no libffi is bundled: the system's
// is loaded (OfficeLite's patch, see init.go).
func extractEmbedded() {}
