//go:build !js

package engine

import "fmt"

// The llama.cpp release for Windows is built with Visual Studio 2022
// 17.10 or newer, whose C++ library makes std::mutex a constexpr
// constructor. With an older msvcp140.dll in the system folder (14.39 or
// before) the first lock reads a mutex that was never set up and the
// process dies with an access violation inside llama_backend_init: not an
// error that can be caught, the whole program goes. So on Windows the
// runtime's version is read before llama.cpp is loaded, and an old one
// makes the model unavailable instead (first seen 2026-12-26 on a Windows
// 11 machine with runtime 14.30).
const (
	minRuntimeMajor = 14
	minRuntimeMinor = 40
)

// runtimeTooOld says why the Visual C++ runtime of the given version
// cannot run llama.cpp, or "" if it can.
func runtimeTooOld(major, minor, build, rev uint16) string {
	if major > minRuntimeMajor || major == minRuntimeMajor && minor >= minRuntimeMinor {
		return ""
	}
	return fmt.Sprintf("the Microsoft Visual C++ runtime on this computer is version %d.%d.%d.%d; "+
		"the grammar model needs %d.%d or newer (install the latest Visual C++ Redistributable from Microsoft, then restart OfficeLite)",
		major, minor, build, rev, minRuntimeMajor, minRuntimeMinor)
}
