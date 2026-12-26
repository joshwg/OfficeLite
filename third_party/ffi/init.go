//go:build ((freebsd || linux || windows || darwin) && (amd64 || arm64)) || (linux && riscv64)

package ffi

import (
	"fmt"
	"runtime"
	"sync"
)

// filename is the name or path to the libffi shared library.
var filename string

var (
	readyOnce sync.Once
	readyErr  error
)

// Ready loads libffi, once, and reports whether it could. OfficeLite's
// patch: upstream loads it in init and panics when the system has none,
// which stopped every program that imported the package, whether it used
// it or not. Every function that calls into libffi calls this first.
func Ready() error {
	readyOnce.Do(func() {
		extractEmbedded()
		readyErr = loadLibffi()
	})
	return readyErr
}

// mustReady is Ready for the calls that cannot return an error; they are
// reached only after Ready succeeded (or they panic, as upstream did).
func mustReady() {
	if err := Ready(); err != nil {
		panic(err)
	}
}

func loadLibffi() error {
	if len(filename) == 0 {
		switch runtime.GOOS {
		case "freebsd", "linux":
			filename = "libffi.so.8"
		case "windows":
			filename = "libffi-8.dll"
		case "darwin":
			filename = "libffi.8.dylib"
		}
	}

	libffi, err := Load(filename)
	if err != nil {
		return fmt.Errorf("ffi: %w", err)
	}

	prepCif, err = libffi.Get("ffi_prep_cif")
	if err != nil {
		return fmt.Errorf("ffi: %w", err)
	}

	prepCifVar, err = libffi.Get("ffi_prep_cif_var")
	if err != nil {
		return fmt.Errorf("ffi: %w", err)
	}

	call, err = libffi.Get("ffi_call")
	if err != nil {
		return fmt.Errorf("ffi: %w", err)
	}

	closureAlloc, err = libffi.Get("ffi_closure_alloc")
	if err != nil {
		return fmt.Errorf("ffi: %w", err)
	}

	closureFree, err = libffi.Get("ffi_closure_free")
	if err != nil {
		return fmt.Errorf("ffi: %w", err)
	}

	prepClosureLoc, err = libffi.Get("ffi_prep_closure_loc")
	if err != nil {
		return fmt.Errorf("ffi: %w", err)
	}

	getStructOffsets, err = libffi.Get("ffi_get_struct_offsets")
	if err != nil {
		return fmt.Errorf("ffi: %w", err)
	}

	// Because ffi_get_version and ffi_get_version_number just exist since libffi 3.5.0, we don't panic here.
	getVersion, _ = libffi.Get("ffi_get_version")

	getVersionNumber, _ = libffi.Get("ffi_get_version_number")
	return nil
}
