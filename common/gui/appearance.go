// Appearance: the settings page's light/dark setting with dark mode's page
// and text colors, and the question the first window asks at the first
// start, before the user has chosen.

package gui

import (
	"image"
	"sync/atomic"

	"gioui.org/font"
	"gioui.org/layout"

	"officelite/common/appearance"
	"officelite/common/colors"
)

// AppearanceRows are the settings page's Appearance setting: Automatic (light
// by day, dark at night), Light or Dark, and the page and text colors of
// documents in dark mode.
func (b *Backstage) AppearanceRows(th *Theme) []layout.Widget {
	items := make([]DropItem, len(appearance.Modes))
	for i, m := range appearance.Modes {
		items[i].Label = m.Label()
	}
	row := func(label string, control layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(appearanceLabelWidth)
					return th.Label(13, label, ChromeText, font.Normal).Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(control),
			)
		}
	}
	return []layout.Widget{
		th.Heading("Appearance"),
		row("Light or dark mode", func(gtx layout.Context) layout.Dimensions {
			if i := b.look.Layout(gtx, th, 120, appearance.Current().Label(), items); i >= 0 {
				go SetAppearance(appearance.Modes[i])
			}
			return layout.Dimensions{Size: image.Pt(gtx.Dp(120), gtx.Dp(24))}
		}),
		layout.Spacer{Height: 6}.Layout,
		row("Dark mode page", func(gtx layout.Context) layout.Dimensions {
			return darkColorCombo(gtx, th, &b.darkPage, true)
		}),
		layout.Spacer{Height: 6}.Layout,
		row("Dark mode text", func(gtx layout.Context) layout.Dimensions {
			return darkColorCombo(gtx, th, &b.darkText, false)
		}),
		th.Paragraph(AutomaticMeans+" In dark mode documents show light text on a dark page, "+
			"their other colors turned to suit it, as in Office; the file keeps its own colors. "+
			"Default is a deep indigo page with white text.", MutedText),
	}
}

// appearanceLabelWidth lines up the Appearance setting's controls.
const appearanceLabelWidth = 130

// darkColorCombo is the combo box of dark mode's page color (page) or
// text color, saving a color picked; its none entry is the default.
func darkColorCombo(gtx layout.Context, th *Theme, p *ColorPicker, page bool) layout.Dimensions {
	pg, tx := appearance.DarkColors()
	mine, def := tx, DarkPalette.DocInk
	if page {
		mine, def = pg, DarkPalette.DocPage
	}
	cur := ColorChoice{None: mine == ""}
	cur.Color = colors.HexOr(mine, def)
	c, ok, dims := p.Combo(gtx, th, 120, cur, "Default")
	if ok {
		v := ""
		if !c.None {
			v = "#" + colors.Hex(c.Color)
		}
		if page {
			pg = v
		} else {
			tx = v
		}
		go SetDarkColors(pg, tx)
	}
	return dims
}

// AutomaticMeans explains the Automatic appearance.
var AutomaticMeans = "Automatic is dark at night (" + appearance.NightHours() + ") and light during the day."

// askAppearance is whether this process asks for an appearance at all
// (OfferAppearance); asked is set once a window has taken the question,
// so that only one window asks.
var askAppearance, asked atomic.Bool

// OfferAppearance has the first window of this process ask the user to
// choose light or dark mode, if they never have. The app calls it at
// startup; tests and previews don't, so their windows never ask.
func OfferAppearance() { askAppearance.Store(true) }

// AppearancePrompt is a window's first-start question: Automatic, Light
// or Dark? At most one window of the process shows it.
type AppearancePrompt struct {
	dlg  Dialog
	done bool // this window won't ask (again)
}

// Layout shows the question over the window, if this window is the one to
// ask, and saves the answer. Lay it out after everything else in the
// window.
func (p *AppearancePrompt) Layout(gtx layout.Context, th *Theme) {
	if p.done {
		return
	}
	if !p.dlg.Visible {
		if !askAppearance.Load() || appearance.Chosen() || !asked.CompareAndSwap(false, true) {
			p.done = true
			return
		}
		labels := make([]string, len(appearance.Modes))
		for i, m := range appearance.Modes {
			labels[i] = m.Label()
		}
		p.dlg.Show("Light or dark?", "Choose how OfficeLite looks. "+AutomaticMeans+
			" You can change it later in "+SettingsPlace()+".", labels...)
	}
	if i := p.dlg.Clicked(gtx); i >= 0 {
		p.done = true
		go SetAppearance(appearance.Modes[i])
		return
	}
	p.dlg.Layout(gtx, th)
}
