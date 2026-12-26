//go:build !js

// Package engine runs a model with llama.cpp, the native library loaded
// at run time through yzma and purego (no cgo, so a build needs no C
// compiler, and a machine without the library runs as before). It runs
// the grammar model of package llm (lm.go).
//
// The library is not part of OfficeLite: it comes with the model pack
// (its lib folder), built for the machine's system and processor, and is
// loaded once per process.
//
// It is built into every desktop build. The library that calls into
// llama.cpp for yzma (github.com/jupiterrider/ffi) needs libffi; upstream
// loads it when the program starts and panics on a Linux system without
// one, so OfficeLite carries a patched copy (third_party/ffi, OFFICELITE.md
// there) that loads it on first use: here, before llama.cpp, where a
// missing libffi is an error, the model is unavailable, and nothing else
// changes.
package engine

import (
	"fmt"
	"sync"

	"github.com/hybridgroup/yzma/pkg/llama"
	"github.com/jupiterrider/ffi"
)

var lib struct {
	sync.Mutex
	dir string // the folder loaded from, "" until loaded
	err error
}

// loadLibrary loads llama.cpp from dir, once; a second folder is refused.
func loadLibrary(dir string) error {
	lib.Lock()
	defer lib.Unlock()
	if lib.dir != "" || lib.err != nil {
		if lib.err == nil && lib.dir != dir {
			return fmt.Errorf("engine: llama.cpp is already loaded from %s", lib.dir)
		}
		return lib.err
	}
	if err := checkRuntime(); err != nil {
		lib.err = fmt.Errorf("engine: %w", err)
		return lib.err
	}
	if err := ffi.Ready(); err != nil {
		lib.err = fmt.Errorf("engine: %w", err)
		return lib.err
	}
	if err := llama.Load(dir); err != nil {
		lib.err = fmt.Errorf("engine: load llama.cpp from %s: %w", dir, err)
		return lib.err
	}
	llama.LogSet(llama.LogSilent())
	if err := llama.Init(); err != nil {
		lib.err = fmt.Errorf("engine: start llama.cpp: %w", err)
		return lib.err
	}
	lib.dir = dir
	return nil
}
