//go:build !js

// Opening the grammar model on the desktop: a pack folder on the disk,
// run by llama.cpp's own libraries. The browser's is model_js.go.

package proof

import (
	"path/filepath"
	"runtime"

	"officelite/common/limits"
	"officelite/common/proof/engine"
	"officelite/common/proof/llm"
)

// openPack loads the model of the pack in dir. More threads help it:
// about 0.3 s a sentence on eight.
func openPack(dir string, misspelled func(string) bool) (sentenceModel, error) {
	threads := min(max(runtime.NumCPU()/2, 1), limits.ProofModelMaxThreads)
	lm, err := engine.LoadLM(filepath.Join(dir, llm.LibDir), filepath.Join(dir, llm.ModelFile), threads, 0)
	if err != nil {
		return nil, err
	}
	return llm.Load(dir, lm, misspelled)
}

// packManifest describes the pack in dir (empty if it cannot be read).
func packManifest(dir string) llm.Manifest {
	m, _ := llm.ReadManifest(dir)
	return m
}

// BrowserModel is the grammar model's state in a browser; on the desktop
// there is none (ok is false) and the Model… functions of download.go say
// what is installed.
func BrowserModel() (st BrowserModelState, ok bool) { return BrowserModelState{}, false }

// SetBrowserModel does nothing on the desktop.
func SetBrowserModel(bool) {}
