//go:build !ffi_no_embed && (darwin || (windows && amd64))

package ffi

import (
	_ "embed"
	"os"
	"path/filepath"
)

const libffiVersion = "3.8.0"

//go:embed assets/libffi/LICENSE
var embeddedLicense []byte

// extractEmbedded writes the bundled libffi to the user cache folder and
// points filename at it. OfficeLite's patch: upstream did it in init, so
// every program start wrote there; now Ready does it, on first use.
func extractEmbedded() {
	if os.Getenv("FFI_NO_EMBED") == "1" {
		return
	}

	userCacheDir, err := os.UserCacheDir()
	if err != nil {
		return
	}

	destDir := filepath.Join(userCacheDir, "github.com/jupiterrider/ffi/libffi", libffiVersion)
	destLib := filepath.Join(destDir, libname)
	destLicense := filepath.Join(destDir, "LICENSE")

	if os.MkdirAll(destDir, 0755) == nil {
		if fileInfo, err := os.Stat(destLib); err != nil {
			if os.IsNotExist(err) {
				if os.WriteFile(destLib, embeddedLib, 0644) == nil {
					filename = destLib
				}
			}
		} else {
			if fileInfo != nil && !fileInfo.IsDir() {
				filename = destLib
			}
		}

		if _, err := os.Stat(destLicense); err != nil {
			if os.IsNotExist(err) {
				os.WriteFile(destLicense, embeddedLicense, 0644)
			}
		}
	}
}
