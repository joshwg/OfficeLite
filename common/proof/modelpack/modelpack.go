// Package modelpack says what the grammar model's pack is made of: the
// small files that come with OfficeLite (files/: the prompt, the
// threshold, the licences) and the large ones the program downloads the
// first time the user agrees (the model from Hugging Face, the llama.cpp
// libraries for the machine from llama.cpp's own release), each pinned to
// one version by its size and SHA-256. common/proof's download.go
// fetches and installs them.
//
// To move to another model or llama.cpp release: change the entries here
// (and the prompt and threshold, which were measured with this model:
// see spikes/llm/RESULTS.md in the research folder). A program with new
// entries downloads only what changed; the small files are written from
// here at every start, so a new threshold needs no download at all.
package modelpack

import (
	"embed"
	"encoding/json"
	"runtime"
	"strings"
)

// Files are the pack's small files, written into the pack folder as
// they are.
//
//go:embed files
var Files embed.FS

// Name, Version and Threshold describe the model as the manifest and the
// settings page show it, and the confidence a mark needs (measured:
// spikes/llm/RESULTS.md, "The in-app path in 4-bit").
const (
	Name      = "qwen3.5-0.8b"
	Version   = "2026-12-26"
	Threshold = 0.80
)

// Manifest and Thresholds are the pack's manifest.json and
// thresholds.json.
func Manifest() []byte {
	b, _ := json.MarshalIndent(map[string]any{
		"kind": "llm", "name": Name, "version": Version,
		"about": "Qwen3.5-0.8B (4-bit), asked to correct each sentence",
		"licences": []string{
			"Model: Qwen3.5-0.8B by the Qwen team, Apache-2.0 (LICENSE-Qwen3.5); 4-bit GGUF conversion by Unsloth",
			"llama.cpp and ggml: MIT (LICENSE-llama.cpp)",
		},
	}, "", " ")
	return b
}

// Thresholds is the pack's thresholds.json.
func Thresholds() []byte {
	b, _ := json.Marshal(map[string]float64{"grammar": Threshold})
	return b
}

// Download is one file to fetch.
type Download struct {
	Name   string // short, for progress and the installed record
	URL    string
	Size   int64
	SHA256 string
	// Archive is "" for a file saved as Target, or "zip" or "tar.gz" for an
	// archive whose files with a name matching Keep (path.Match patterns,
	// on the base name) are put, without their folders, in the folder Target.
	Archive string
	Target  string
	Keep    []string
}

// Model is the model file: Qwen3.5-0.8B, 4-bit (Q4_K_M), as converted by
// Unsloth, at one fixed revision of their Hugging Face repository.
var Model = Download{
	Name:   "model",
	URL:    "https://huggingface.co/unsloth/Qwen3.5-0.8B-GGUF/resolve/6ab461498e2023f6e3c1baea90a8f0fe38ab64d0/Qwen3.5-0.8B-Q4_K_M.gguf",
	Size:   532517120,
	SHA256: "bd258782e35f7f458f8aced1adc053e6e92e89bc735ba3be89d38a06121dc517",
	Target: "model.gguf",
}

// llamaCpp is where llama.cpp release b12977's builds are.
const llamaCpp = "https://github.com/ggml-org/llama.cpp/releases/download/b12977/"

// libsUnix and libsWindows are the files kept from a llama.cpp build:
// the libraries the model needs (ggml with its CPU and GPU back ends, and
// llama) and the licences; not the tools'.
var (
	libsUnix    = []string{"libllama.so*", "libggml*.so*", "libllama.*dylib", "libggml*.dylib", "LICENSE*"}
	libsWindows = []string{"llama.dll", "ggml*.dll", "libomp.dll", "LICENSE*"}
)

// libs are the llama.cpp builds, by GOOS/GOARCH. The CPU builds carry a
// back end for each processor family and pick the best at run time; the
// Apple Silicon one adds Metal, the Mac's GPU.
var libs = map[string]Download{
	"linux/amd64":   {URL: llamaCpp + "llama-b12977-bin-ubuntu-x64.tar.gz", Size: 23770604, SHA256: "59087e9af2e630a53bc41949c297b69a34d8c2b5aa6b60e1aa1fe11804d0a76b", Archive: "tar.gz", Keep: libsUnix},
	"linux/arm64":   {URL: llamaCpp + "llama-b12977-bin-ubuntu-arm64.tar.gz", Size: 19314037, SHA256: "529eec8ca95e3efda5bfe0adc5d9b14ea034dfeb43d6916028f75e74aa071b8d", Archive: "tar.gz", Keep: libsUnix},
	"darwin/arm64":  {URL: llamaCpp + "llama-b12977-bin-macos-arm64.tar.gz", Size: 17066377, SHA256: "3eca6041c3a4e1a42c56136c34b88c55f5dc52028b8947f3e688548de1d7b1c9", Archive: "tar.gz", Keep: libsUnix},
	"darwin/amd64":  {URL: llamaCpp + "llama-b12977-bin-macos-x64.tar.gz", Size: 12780508, SHA256: "3c8fd1a9910907f13bb47481499222bad2ad47d23772347cb1c16663ace83a0f", Archive: "tar.gz", Keep: libsUnix},
	"windows/amd64": {URL: llamaCpp + "llama-b12977-bin-win-cpu-x64.zip", Size: 25598865, SHA256: "1c61e1b217253870cd32b1f8b066c8d9873776b30a3f26720f33468361dd78f8", Archive: "zip", Keep: libsWindows},
	"windows/arm64": {URL: llamaCpp + "llama-b12977-bin-win-cpu-arm64.zip", Size: 13533655, SHA256: "623c2062368a14660c16d837c6b9c71e36981f21ed0bb80e226ac631552f0782", Archive: "zip", Keep: libsWindows},
}

// Downloads returns what this machine needs, model first; ok is false
// on a system with no llama.cpp build.
func Downloads() (list []Download, ok bool) { return DownloadsFor(runtime.GOOS, runtime.GOARCH) }

// DownloadsFor is Downloads for another system.
func DownloadsFor(goos, goarch string) ([]Download, bool) {
	l, ok := libs[goos+"/"+goarch]
	if !ok {
		return nil, false
	}
	l.Name, l.Target = "llama.cpp", "lib"
	return []Download{Model, l}, true
}

// TotalSize is the bytes to download for list.
func TotalSize(list []Download) int64 {
	var n int64
	for _, d := range list {
		n += d.Size
	}
	return n
}

// BrowserChunkBytes is the size of the pieces the browser build downloads
// the model in (the last is shorter). Each is checked by itself, since a
// browser can only hash what is in memory, and kept once it is right, so
// that a download that stopped goes on from there.
const BrowserChunkBytes = 16 << 20

// modelChunks is the SHA-256 of each piece of Model, one a line. To make
// it for another model: split -b 16M model.gguf, then sha256sum the parts.
//
//go:embed model-chunks.txt
var modelChunks string

// BrowserChunks returns the SHA-256 of each piece of Model, in order.
func BrowserChunks() []string { return strings.Fields(modelChunks) }

// Prompt is the pack's prompt.json.
func Prompt() []byte {
	b, _ := Files.ReadFile("files/prompt.json")
	return b
}
