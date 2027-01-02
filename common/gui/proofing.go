// The settings page's Proofing settings: whether spelling is checked as you
// type, the dictionary language, and what the checker leaves alone. They
// apply to every window at once and are saved for later (proof.SetSettings).

package gui

import (
	"fmt"
	"image"
	"log"
	"slices"
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"officelite/common/limits"
	"officelite/common/proof"
	"officelite/common/proof/grammar"
)

// proofingDrops are the Proofing settings' drop-downs, in row order.
type proofingDrops struct {
	spelling, lang, upper, digits, addresses, grammar, rules, predict DropDown
	// the grammar model's buttons (modelRow)
	modelGet, modelStop, modelRemove widget.Clickable
	inBrowser                        DropDown // the model in the browser, off or on
}

// ProofingRows are the settings page's Proofing settings.
func (b *Backstage) ProofingRows(th *Theme) []layout.Widget {
	cur := proof.CurrentSettings()
	set := func(change func(*proof.Settings)) {
		s := cur
		change(&s)
		proof.ApplySettings(s)
		proof.Async(func() {
			if err := proof.SaveSettings(); err != nil {
				log.Printf("save Proofing settings: %v", err)
			}
		})
	}
	// row is a label and a drop-down with its current choice.
	row := func(label string, d *DropDown, width int, current string, items []DropItem, chosen func(i int)) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(th.Label(13, label, ChromeText, font.Normal).Layout),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if i := d.Layout(gtx, th, unit.Dp(width), current, items); i >= 0 {
						chosen(i)
					}
					return layout.Dimensions{Size: image.Pt(gtx.Dp(unit.Dp(width)), gtx.Dp(24))}
				}),
			)
		}
	}
	onOff := []DropItem{{Label: "Off"}, {Label: "On"}}
	state := func(on bool) string {
		if on {
			return "On"
		}
		return "Off"
	}
	langs := make([]DropItem, len(proof.Langs))
	langName := ""
	for i, l := range proof.Langs {
		langs[i].Label = l.Name
		if l.Lang == cur.Lang {
			langName = l.Name
		}
	}
	gap := layout.Spacer{Height: 6}.Layout
	// The grammar rules turned off with "Don't Check This Rule":
	// choosing one turns it on again.
	var off []*grammar.Rule
	for _, r := range slices.Concat(grammar.Rules(), proof.ModelRules()) {
		if proof.RuleOff(r.Name) {
			off = append(off, r)
		}
	}
	offItems := make([]DropItem, len(off))
	for i, r := range off {
		offItems[i].Label = r.Title + ": " + r.About
	}
	offLabel := "None"
	if len(off) > 0 {
		offLabel = strconv.Itoa(len(off)) + " off: choose one to turn it on"
	}
	rulesRow := row("Grammar rules turned off", &b.proofing.rules, 300, offLabel, offItems, func(i int) {
		name := off[i].Name
		proof.SetRuleOff(name, false)
		proof.Async(func() {
			if err := proof.SaveSettings(); err != nil {
				log.Printf("save Proofing settings: %v", err)
			}
		})
	})
	b.proofing.rules.ListWidth = 520
	return []layout.Widget{
		th.Heading("Proofing"),
		row("Check spelling as you type", &b.proofing.spelling, 80, state(cur.Spelling), onOff,
			func(i int) { set(func(s *proof.Settings) { s.Spelling = i == 1 }) }),
		gap,
		row("Dictionary language", &b.proofing.lang, 300, langName, langs,
			func(i int) { set(func(s *proof.Settings) { s.Lang = proof.Langs[i].Lang }) }),
		gap,
		row("Ignore words in UPPERCASE", &b.proofing.upper, 80, state(cur.IgnoreUpper), onOff,
			func(i int) { set(func(s *proof.Settings) { s.IgnoreUpper = i == 1 }) }),
		gap,
		row("Ignore words that contain numbers", &b.proofing.digits, 80, state(cur.IgnoreDigits), onOff,
			func(i int) { set(func(s *proof.Settings) { s.IgnoreDigits = i == 1 }) }),
		gap,
		row("Ignore internet and file addresses", &b.proofing.addresses, 80, state(cur.IgnoreLiterals), onOff,
			func(i int) { set(func(s *proof.Settings) { s.IgnoreLiterals = i == 1 }) }),
		gap,
		row("Check grammar as you type", &b.proofing.grammar, 80, state(cur.Grammar), onOff,
			func(i int) { set(func(s *proof.Settings) { s.Grammar = i == 1 }) }),
		gap,
		rulesRow,
		b.modelRow(th, cur.Grammar),
		gap,
		row("Show text predictions", &b.proofing.predict, 80, state(cur.Predict), onOff,
			func(i int) { set(func(s *proof.Settings) { s.Predict = i == 1 }) }),
		th.Paragraph("Misspelled words get a red wavy underline and grammar mistakes a blue double one; right-click one for corrections. "+
			"Words you add are kept "+proof.DictionaryPlace()+". A prediction shows in grey after the cursor; Tab takes it."+predictionSource(), MutedText),
		// The credit the sources' licences ask for, where the user of
		// the program can read it (the data's README files have the
		// rest).
		th.Paragraph("The dictionary is made from the SCOWL word lists (copyright Kevin Atkinson). Predictions are made from counts of words in "+
			"Wikinews articles (Creative Commons Attribution licence) and in public-domain books from Project Gutenberg; the counts were made for OfficeLite, and no text of either is in the program.", MutedText),
	}
}

// modelRow is the grammar model's part of the Proofing settings: what
// it is and whether it is in use, with a button to download it (and see
// how far that has got, or stop it) or to remove it. Nothing on a system
// it does not run on.
func (b *Backstage) modelRow(th *Theme, grammarOn bool) layout.Widget {
	if proof.ModelDownloadSize() == 0 && !proof.ModelInstalled() {
		return layout.Spacer{}.Layout
	}
	if st, ok := proof.BrowserModel(); ok {
		return b.browserModelRow(th, st, grammarOn)
	}
	m := &b.proofing
	status := proof.ModelStatus()
	if !grammarOn {
		status += " (grammar checking is off)"
	}
	text, label, btn := "", "", (*widget.Clickable)(nil)
	switch {
	case proof.ModelDownloading():
		text, label, btn = "Grammar model: "+status+".", "Stop", &m.modelStop
	case proof.ModelInstalled():
		text, label, btn = "Grammar model (preview): "+status+". Its marks say (model) in the right-click menu.", "Remove", &m.modelRemove
	default:
		text = ModelAbout()
		if status != "not installed" {
			text += " Last time: " + status + "."
		}
		label, btn = fmt.Sprintf("Download (%.0f MB)", float64(proof.ModelDownloadSize())/1e6), &m.modelGet
	}
	return func(gtx layout.Context) layout.Dimensions {
		switch {
		case m.modelGet.Clicked(gtx):
			proof.StartModelDownload()
		case m.modelStop.Clicked(gtx):
			proof.CancelModelDownload()
		case m.modelRemove.Clicked(gtx):
			proof.Async(func() {
				if err := proof.RemoveModel(); err != nil {
					log.Printf("remove the grammar model: %v", err)
				}
				proof.Changed()
			})
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(th.Paragraph(text, MutedText)),
			layout.Rigid(layout.Spacer{Height: 4}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return th.Button(gtx, btn, label) }),
			layout.Rigid(layout.Spacer{Height: 8}.Layout),
		)
	}
}

// browserModelRow is modelRow in the browser: whether this browser can
// run the model, a caution about its speed, and, where it can, the switch
// that turns it on (downloading it first) or off, with a button to delete
// the download.
func (b *Backstage) browserModelRow(th *Theme, st proof.BrowserModelState, grammarOn bool) layout.Widget {
	m := &b.proofing
	support, caution := BrowserModelNotes(st)
	lines := []layout.FlexChild{layout.Rigid(th.Paragraph(support, ChromeText))}
	add := func(w layout.Widget) {
		lines = append(lines, layout.Rigid(layout.Spacer{Height: 4}.Layout), layout.Rigid(w))
	}
	if caution != "" {
		add(th.Paragraph(caution, ChromeText))
	}
	if st.Supported {
		add(th.Paragraph(BrowserModelAbout(), MutedText))
		add(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(th.Label(13, "Run the grammar model in this browser", ChromeText, font.Normal).Layout),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					now := "Off"
					if st.On {
						now = "On"
					}
					if i := m.inBrowser.Layout(gtx, th, 80, now, []DropItem{{Label: "Off"}, {Label: "On"}}); i >= 0 && (i == 1) != st.On {
						proof.SetBrowserModel(i == 1)
					}
					return layout.Dimensions{Size: image.Pt(gtx.Dp(80), gtx.Dp(24))}
				}),
			)
		})
		if st.On {
			status := proof.ModelStatus()
			if !grammarOn {
				status += " (grammar checking is off)"
			}
			add(th.Paragraph("Grammar model (preview): "+status+". Its marks say (model) in the right-click menu.", MutedText))
		}
	}
	if st.Kept && !proof.ModelDownloading() {
		add(func(gtx layout.Context) layout.Dimensions {
			if m.modelRemove.Clicked(gtx) {
				if err := proof.RemoveModel(); err != nil {
					log.Printf("remove the grammar model: %v", err)
				}
			}
			return th.Button(gtx, &m.modelRemove, "Delete the download")
		})
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
		})
	}
}

// BrowserModelNotes says whether a browser can run the grammar model and,
// if it can, how slow it may be there.
func BrowserModelNotes(st proof.BrowserModelState) (support, caution string) {
	if !st.Supported {
		return "Grammar model: not supported in this browser. It " + st.Why + ". The grammar rules above still work.", ""
	}
	support = "Grammar model: supported in this browser."
	caution = "Caution: it can be very slow in a browser, from about a second for each sentence on a fast computer to many seconds on a slow one, and it keeps the processor busy while it reads."
	if st.Threads < limits.ProofBrowserFewThreads {
		caution += fmt.Sprintf(" This computer reports only %d processor threads, so expect it to be slow here.", st.Threads)
	}
	if st.MemoryGB > 0 && st.MemoryGB < limits.ProofBrowserLowMemoryGB {
		caution += fmt.Sprintf(" It also reports only about %d GB of memory, which may not be enough.", st.MemoryGB)
	}
	return support, caution
}

// BrowserModelAbout says what the model is and costs in a browser.
func BrowserModelAbout() string {
	return fmt.Sprintf("It is a small language model that finds mistakes the rules miss. It runs in this browser, so it does not send "+
		"what you write anywhere. Turning it on downloads %.0f MB from Hugging Face, once for this browser, and it uses over 1 GB "+
		"of memory while it runs. The choice applies to this browser only.", float64(proof.ModelDownloadSize())/1e6)
}

// predictionSource says what makes the predictions when it is the
// grammar model (the n-gram otherwise, which needs no mention).
func predictionSource() string {
	if st := proof.PredictionStatus(); st != "" {
		return " Predictions come from " + st + "."
	}
	return ""
}
