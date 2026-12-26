package llm

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Edit is one correction the model offers.
type Edit struct {
	Start, End int    // the characters [Start, End) of the text; Start == End puts Suggestion in
	Suggestion string // the text to put in their place
	Kind       string // grammar, punct, case, spelling or guarded (see Checker.CheckSentence)
	Prob       float64
}

// The files of a model pack, in one folder.
const (
	ModelFile    = "model.gguf"    // the model, for llama.cpp
	ManifestFile = "manifest.json" // name, version, licences
	LibDir       = "lib"           // the llama.cpp libraries for this machine
)

// Manifest describes a pack.
type Manifest struct {
	Kind     string   `json:"kind"`     // "llm"
	Name     string   `json:"name"`     // qwen3.5-0.8b
	Version  string   `json:"version"`  // the date it was made
	About    string   `json:"about"`    // one line for the settings page
	Licences []string `json:"licences"` // what its parts come under
}

// ReadManifest reads a pack's manifest.
func ReadManifest(dir string) (Manifest, error) {
	var m Manifest
	b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	return m, err
}
