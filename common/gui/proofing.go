// The Info page's Proofing settings: whether spelling is checked as you
// type, the dictionary language, and what the checker leaves alone. They
// apply to every window at once and are saved for later (proof.SetSettings).

package gui

import (
	"image"
	"log"
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"

	"officelite/common/proof"
	"officelite/common/proof/grammar"
)

// proofingDrops are the Proofing settings' drop-downs, in row order.
type proofingDrops struct {
	spelling, lang, upper, digits, addresses, grammar, rules DropDown
}

// ProofingRows are the Info page's Proofing settings.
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
	for _, r := range grammar.Rules() {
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
		th.Paragraph("Misspelled words get a red wavy underline and grammar mistakes a blue double one; right-click one for corrections. "+
			"Words you add are kept "+proof.DictionaryPlace()+".", MutedText),
	}
}
