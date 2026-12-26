package engine

import (
	"errors"
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// checkRuntime reads the version of the system's msvcp140.dll (see
// runtime.go); an error means llama.cpp must not be loaded.
func checkRuntime() error {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return fmt.Errorf("find the system folder: %w", err)
	}
	path := filepath.Join(sys, "msvcp140.dll")
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return errors.New("the Microsoft Visual C++ runtime is not installed; " +
				"the grammar model needs it (install the latest Visual C++ Redistributable from Microsoft, then restart OfficeLite)")
		}
		return fmt.Errorf("read the version of %s: %w", path, err)
	}
	buf := make([]byte, size)
	if err := windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&buf[0])); err != nil {
		return fmt.Errorf("read the version of %s: %w", path, err)
	}
	var info *windows.VS_FIXEDFILEINFO
	var n uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\`, unsafe.Pointer(&info), &n); err != nil || info == nil {
		return fmt.Errorf("read the version of %s: %v", path, err)
	}
	if why := runtimeTooOld(uint16(info.FileVersionMS>>16), uint16(info.FileVersionMS),
		uint16(info.FileVersionLS>>16), uint16(info.FileVersionLS)); why != "" {
		return errors.New(why)
	}
	return nil
}
