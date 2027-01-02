//go:build js

// The grammar model's download in the browser, done by grammar.js (see
// model_js.go); download.go is the desktop's. The user turns the model on
// in the settings page: the first window does not ask.

package proof

import (
	"fmt"

	"officelite/common/proof/modelpack"
)

// installedPack is browserPack when the model is turned on and downloaded.
func installedPack() string {
	if !browserGrammar.Truthy() || !browserFlag("on") || !browserFlag("downloaded") {
		return ""
	}
	return browserPack
}

// modelDownloadStatus is the download's part of ModelStatus, or "".
func modelDownloadStatus() string {
	if !browserGrammar.Truthy() {
		return ""
	}
	s := browserGrammar.Get("state")
	if s.Get("downloading").Truthy() {
		return fmt.Sprintf("downloading, %.0f MB of %.0f MB", s.Get("done").Float()/1e6, float64(ModelDownloadSize())/1e6)
	}
	if e := s.Get("error").String(); e != "" {
		return "the download stopped: " + e
	}
	return ""
}

// ModelDownloadOffered: the browser is never asked at the start.
func ModelDownloadOffered() bool { return false }

// ModelDownloadSize is the bytes a download fetches: the model alone,
// since the engine comes from OfficeLite's own server.
func ModelDownloadSize() int64 { return modelpack.Model.Size }

// DeclineModelDownload: there is no question to decline.
func DeclineModelDownload() {}

// StartModelDownload turns the model on, which downloads it.
func StartModelDownload() { SetBrowserModel(true) }

// CancelModelDownload turns the model off; what has arrived is kept.
func CancelModelDownload() { SetBrowserModel(false) }

// RemoveModel turns the model off and deletes it from this browser.
func RemoveModel() error {
	if browserGrammar.Truthy() {
		browserGrammar.Call("remove")
	}
	return nil
}

// ModelDownloading reports whether a download is under way.
func ModelDownloading() bool { return browserGrammar.Truthy() && browserFlag("downloading") }
