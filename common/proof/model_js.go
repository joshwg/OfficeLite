//go:build js

// The grammar model in the browser: web/server/static/grammar.js
// (globalThis.officewebGrammar) downloads the model into the browser's
// storage and runs it with a WebAssembly build of llama.cpp. It is off
// until the user turns it on in the settings page, and the choice and the
// download belong to the browser, not the account: another computer may
// be too slow for it.

package proof

import (
	"encoding/json"
	"errors"
	"syscall/js"

	"officelite/common/limits"
	"officelite/common/proof/engine"
	"officelite/common/proof/llm"
	"officelite/common/proof/modelpack"
)

// browserPack is what installedPack answers in place of a folder.
const browserPack = "browser"

// browserGrammar is grammar.js's object, or undefined on another page.
var browserGrammar = startBrowserGrammar()

// browserActive is whether the model was in use at the last change, to
// tell a change of that from a download's progress. Only the callback of
// startBrowserGrammar touches it, and callbacks run one at a time.
var browserActive bool

// startBrowserGrammar tells grammar.js which model to use and has it
// report changes: the choice, the download, another tab's.
func startBrowserGrammar() js.Value {
	g := js.Global().Get("officewebGrammar")
	if !g.Truthy() {
		return js.Undefined()
	}
	chunks := []any{}
	for _, h := range modelpack.BrowserChunks() {
		chunks = append(chunks, h)
	}
	g.Set("onchange", js.FuncOf(func(js.Value, []js.Value) any {
		active := browserFlag("on") && browserFlag("downloaded")
		changed := active != browserActive
		browserActive = active
		go browserChanged(changed) // it takes locks, which an event handler should not wait for
		return nil
	}))
	g.Call("configure", map[string]any{
		"url": modelpack.Model.URL, "sha256": modelpack.Model.SHA256, "size": modelpack.Model.Size,
		"chunkBytes": modelpack.BrowserChunkBytes, "chunks": chunks,
		"connections": limits.ProofBrowserDownloads, "tries": limits.ProofBrowserDownloadTries,
		"maxThreads": limits.ProofModelMaxThreads, "contextTokens": engine.LMMaxTokens,
	})
	return g
}

// browserChanged has the windows draw again; if the model came into use
// or went out of it, it starts afresh and the text is checked again.
func browserChanged(active bool) {
	if active {
		resetModel()
		Changed()
	}
	if f := OnModelResults; f != nil {
		f()
	}
}

// browserFlag is a yes-or-no part of grammar.js's state.
func browserFlag(name string) bool {
	return js.Global().Get("officewebGrammar").Get("state").Get(name).Truthy()
}

// BrowserModel is the grammar model's state in this browser; ok is false
// on a page without grammar.js.
func BrowserModel() (st BrowserModelState, ok bool) {
	if !browserGrammar.Truthy() {
		return st, false
	}
	s := browserGrammar.Get("state")
	return BrowserModelState{
		Supported: s.Get("supported").Truthy(), Why: s.Get("why").String(),
		Threads: s.Get("threads").Int(), MemoryGB: s.Get("memoryGB").Int(),
		On: s.Get("on").Truthy(), Kept: s.Get("kept").Truthy(),
	}, true
}

// SetBrowserModel turns the grammar model on or off in this browser. On
// downloads it first if it is not there; off stops a download.
func SetBrowserModel(on bool) {
	if browserGrammar.Truthy() {
		browserGrammar.Call("setOn", on)
	}
}

// openPack loads the browser's model.
func openPack(_ string, misspelled func(string) bool) (sentenceModel, error) {
	if !browserGrammar.Truthy() {
		return nil, errors.New("this page has no grammar model")
	}
	lm, err := engine.LoadLM("", "", 0, 0) // grammar.js knows the model and picks the threads
	if err != nil {
		return nil, err
	}
	return llm.New(modelpack.Prompt(), modelpack.Thresholds(), lm, misspelled)
}

// packManifest describes the model, which is the one the program names.
func packManifest(string) (m llm.Manifest) {
	_ = json.Unmarshal(modelpack.Manifest(), &m)
	return m
}
