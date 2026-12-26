//go:build js

package proof

// The browser build has no grammar model (download.go is the desktop's).

func installedPack() string       { return "" }
func modelDownloadStatus() string { return "" }
func ModelDownloadOffered() bool  { return false }
func ModelDownloadSize() int64    { return 0 }
func DeclineModelDownload()       {}
func StartModelDownload()         {}
func CancelModelDownload()        {}
func RemoveModel() error          { return nil }
func ModelDownloading() bool      { return false }
