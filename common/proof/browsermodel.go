// What the settings page needs to know about running the grammar model
// in a browser (model_js.go fills it in).

package proof

// BrowserModelState is the grammar model in this browser: whether it can
// run, and whether the user has turned it on.
type BrowserModelState struct {
	Supported bool   // this browser can run it
	Why       string // if not, the reason, as the end of a sentence
	Threads   int    // the processor threads the browser reports
	MemoryGB  int    // the memory it reports, 0 if it does not say
	On        bool   // the user's choice, kept in this browser
	Kept      bool   // the model, or part of it, is in the browser's storage
}
