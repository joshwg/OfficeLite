// The grammar model's first-start question: download it? Asked once, by
// one window, after the light-or-dark question has been answered, and
// never again once answered either way (the settings page's Proofing section
// can still download or remove it). The download itself is
// proof.StartModelDownload.

package gui

import (
	"fmt"
	"sync/atomic"

	"gioui.org/layout"

	"officelite/common/appearance"
	"officelite/common/proof"
)

// askModel is whether this process asks about the model at all
// (OfferModelDownload); modelAsked is set once a window has taken the
// question.
var askModel, modelAsked atomic.Bool

// OfferModelDownload has the first window of this process ask whether
// to download the grammar model, if it is not installed and the user has
// not said no. The app calls it at startup; tests and previews don't.
func OfferModelDownload() { askModel.Store(true) }

// ModelPrompt is a window's question about the grammar model. At most
// one window of the process shows it.
type ModelPrompt struct {
	dlg  Dialog
	done bool
}

// ModelAbout says what the model is and costs, for the question and the
// settings page.
func ModelAbout() string {
	return fmt.Sprintf("OfficeLite can check grammar with a small language model that runs on this computer, "+
		"so what you write never leaves it. It is a one-time download of %.0f MB (from Hugging Face and "+
		"llama.cpp's releases) and uses about 1 GB of memory while it runs.", float64(proof.ModelDownloadSize())/1e6)
}

// Layout shows the question over the window, if this window is the one to
// ask, and acts on the answer. Lay it out after everything else.
func (p *ModelPrompt) Layout(gtx layout.Context, th *Theme) {
	if p.done {
		return
	}
	if !p.dlg.Visible {
		if !askModel.Load() || !appearance.Chosen() {
			return // ask after the light-or-dark question
		}
		if !proof.ModelDownloadOffered() || !modelAsked.CompareAndSwap(false, true) {
			p.done = true
			return
		}
		p.dlg.Show("Check grammar with a language model?", ModelAbout()+
			" You can download or remove it later in "+SettingsPlace()+".", "Download", "No thanks")
	}
	switch p.dlg.Clicked(gtx) {
	case 0:
		p.done = true
		proof.StartModelDownload()
		return
	case 1:
		p.done = true
		proof.DeclineModelDownload()
		return
	}
	p.dlg.Layout(gtx, th)
}
