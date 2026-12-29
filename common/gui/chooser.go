// The start window: a big WordLite icon and a big ExcelLite icon to choose
// from, shown when OfficeLite is started without a file.

package gui

import (
	"bytes"
	_ "embed" // the icons
	"image"
	"image/png"
	"log"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"officelite/common/colors"
	"officelite/common/doctype"
)

// The apps' icons, drawn by cmd/mkicon (go generate ./cmd/officelite).
var (
	//go:embed wordlite.png
	wordIcon []byte
	//go:embed excellite.png
	excelIcon []byte
)

// ChooserWidth and ChooserHeight are the start window's size.
const (
	ChooserWidth  unit.Dp = 480
	ChooserHeight unit.Dp = 300
)

// Sizes of the start window's cards.
const (
	chooserCardWidth  unit.Dp = 196
	chooserCardHeight unit.Dp = 212
	chooserIconSize   unit.Dp = 124
	chooserGap        unit.Dp = 20
)

// Chooser is the start window: WordLite or ExcelLite? Click an icon, or
// press W or E, or move with Tab or the arrow keys and press Enter. Esc
// closes the window. Resting the pointer on an icon shows its key.
type Chooser struct {
	th     *Theme
	cards  []chooserCard
	tips   tipper // the cards' tooltips
	choose func(doctype.Kind)
	cancel func()
	ready  bool // the first card has been given the keyboard focus
	done   bool // chosen or canceled; the window is closing
}

// chooserCard is one app to choose.
type chooserCard struct {
	kind       doctype.Kind
	name, desc string
	key        key.Name
	icon       paint.ImageOp
	accent     *Theme // for the app's own accent color
	btn        widget.Clickable
}

// NewChooser makes the start window's state. choose is called, once, with
// the app chosen; cancel when the user presses Esc instead.
func NewChooser(fonts *FontLibrary, choose func(doctype.Kind), cancel func()) *Chooser {
	word := NewTheme(fonts, WordAccent, WordAccent)
	excel := NewTheme(fonts, ExcelAccent, ExcelAccent)
	c := &Chooser{
		th: word,
		cards: []chooserCard{
			{kind: doctype.Document, name: "WordLite", desc: "Blank document", key: "W", icon: pngImage(wordIcon), accent: word},
			{kind: doctype.Spreadsheet, name: "ExcelLite", desc: "Blank workbook", key: "E", icon: pngImage(excelIcon), accent: excel},
		},
		choose: choose,
		cancel: cancel,
	}
	for i := range c.cards {
		card := &c.cards[i]
		SetTip(&card.btn, card.name, string(card.key), "Press "+string(card.key)+" to start a "+lower(card.desc)+".")
	}
	return c
}

// pngImage decodes an embedded PNG for drawing.
func pngImage(data []byte) paint.ImageOp {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		log.Printf("start window icon: %v", err)
		return paint.ImageOp{}
	}
	return paint.NewImageOp(img)
}

// Frame starts a frame in the light or dark palette (Theme.Frame); call
// the returned release once Layout is done.
func (c *Chooser) Frame() (release func()) {
	release = c.th.Frame()
	for i := range c.cards {
		if t := c.cards[i].accent; t.gen != palGen {
			t.refresh()
		}
	}
	return release
}

// pick chooses card i, unless the window is closing already.
func (c *Chooser) pick(i int) {
	if !c.done {
		c.done = true
		c.choose(c.cards[i].kind)
	}
}

// update handles the clicks and keys since the last frame.
func (c *Chooser) update(gtx layout.Context) {
	if !c.ready {
		c.ready = true
		gtx.Execute(key.FocusCmd{Tag: &c.cards[0].btn})
	}
	for i := range c.cards {
		for c.cards[i].btn.Clicked(gtx) {
			c.pick(i)
		}
	}
	filters := []key.Filter{{Name: key.NameEscape}, {Name: key.NameLeftArrow}, {Name: key.NameRightArrow}}
	for _, card := range c.cards {
		filters = append(filters, key.Filter{Name: card.key})
	}
	for _, f := range filters {
		for {
			ev, ok := gtx.Event(f)
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				c.press(gtx, e.Name)
			}
		}
	}
}

// press handles one key press.
func (c *Chooser) press(gtx layout.Context, name key.Name) {
	switch name {
	case key.NameEscape:
		if !c.done {
			c.done = true
			c.cancel()
		}
	case key.NameLeftArrow:
		gtx.Execute(key.FocusCmd{Tag: &c.cards[0].btn})
	case key.NameRightArrow:
		gtx.Execute(key.FocusCmd{Tag: &c.cards[len(c.cards)-1].btn})
	default:
		for i := range c.cards {
			if c.cards[i].key == name {
				c.pick(i)
			}
		}
	}
}

// Layout draws the window.
func (c *Chooser) Layout(gtx layout.Context) layout.Dimensions {
	c.update(gtx)
	size := gtx.Constraints.Max
	FillRect(gtx.Ops, image.Rectangle{Max: size}, ChromeBG)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	c.tips.track(gtx)
	layout.Center.Layout(withTipper(gtx, &c.tips), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(c.th.Label(18, "What would you like to create?", ChromeText, font.Normal).Layout),
			layout.Rigid(layout.Spacer{Height: 16}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.card(gtx, &c.cards[0]) }),
					layout.Rigid(layout.Spacer{Width: chooserGap}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.card(gtx, &c.cards[1]) }),
				)
			}),
		)
	})
	c.tips.layout(gtx, c.th, image.Rectangle{Max: size}, false)
	area.Pop()
	return layout.Dimensions{Size: size}
}

// card draws one app: its icon with its name and what it starts below, in
// a border that thickens to the app's accent under the pointer or with the
// keyboard focus.
func (c *Chooser) card(gtx layout.Context, card *chooserCard) layout.Dimensions {
	size := image.Pt(gtx.Dp(chooserCardWidth), gtx.Dp(chooserCardHeight))
	gtx.Constraints = layout.Exact(size)
	return Hoverable(gtx, &card.btn, colors.Transparent, colors.Transparent, func(gtx layout.Context) layout.Dimensions {
		tipButton(gtx, &card.btn, card.btn.Hovered(), size) // inside the button, or it would take its clicks
		border, bw := ChromeLine, gtx.Dp(1)
		if card.btn.Hovered() || gtx.Focused(&card.btn) {
			border, bw = card.accent.AccentText, gtx.Dp(2)
		}
		radius := gtx.Dp(8)
		outer := image.Rectangle{Max: size}
		paint.FillShape(gtx.Ops, border, clip.UniformRRect(outer, radius).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, Surface, clip.UniformRRect(outer.Inset(bw), radius-bw).Op(gtx.Ops))
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(chooserIconSize), gtx.Dp(chooserIconSize)))
					return widget.Image{Src: card.icon, Fit: widget.Contain}.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: 8}.Layout),
				layout.Rigid(card.accent.Label(18, card.name, card.accent.AccentText, font.SemiBold).Layout),
				layout.Rigid(layout.Spacer{Height: 2}.Layout),
				layout.Rigid(card.accent.Label(12, card.desc, MutedText, font.Normal).Layout),
			)
		})
	})
}
