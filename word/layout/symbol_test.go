package layout

import (
	"testing"

	"officelite/word/model"
)

// TestSymbolText checks that Symbol-font text is put into Unicode, by
// either of the ways Word stores it, and that other text is left alone
// but for the bullets.
func TestSymbolText(t *testing.T) {
	for _, tc := range []struct{ in, font, want string }{
		{"", "Symbol", "μ"}, {"m", "Symbol", "μ"}, {"", "Symbol", "Ω"}, {"abgdW", "symbol", "αβγδΩ"},
		{"", "Symbol", "±≤≥×∞"}, {"2  3", "Symbol", "2 ÷ 3"},
		{"m", "Times New Roman", "m"}, {"m", "", "m"}, {"", "Wingdings", "•"}, {"", "Symbol", "•"},
		{"ж 你", "Symbol", "ж 你"}, {"\u00E5", "Symbol", "∑"}, {"", "Symbol", ""},
	} {
		if got := symbolText(tc.in, tc.font); got != tc.want {
			t.Errorf("symbolText(%q, %q) = %q, want %q", tc.in, tc.font, got, tc.want)
		}
	}
	if len(symbolLow) != 0x7F-0x20 || len(symbolHigh) != 0xFF-0xA0 {
		t.Fatalf("the tables have %d and %d characters", len(symbolLow), len(symbolHigh))
	}
	// A symbol character is laid out as text, one caret position wide,
	// not as an object with a box.
	p := &model.Paragraph{Runs: []model.Run{
		{Text: "0.18 "},
		{Kind: model.RunOpaque, Text: "", Props: model.RunProps{Font: "Symbol"}, Opaque: &model.Opaque{Symbol: true}},
		{Text: "m"},
	}}
	e := layoutDoc(docOf(p))
	var texts []string
	for _, l := range e.cache[p].Lines {
		for _, it := range l.Items {
			if it.Kind != ItemText || it.Obj != nil {
				t.Errorf("item %q is not plain text: kind %v", it.Text, it.Kind)
			}
			texts = append(texts, it.Text)
		}
	}
	if len(texts) != 3 || texts[1] != "μ" {
		t.Errorf("items %q", texts)
	}
}

// TestShowMarkup checks the two ways tracked changes show: marked, or as
// if accepted, with deleted text taking no room and no change bar.
func TestShowMarkup(t *testing.T) {
	rev := func(k model.RevKind) *model.Revision { return &model.Revision{Kind: k, Author: "A"} }
	p := &model.Paragraph{Runs: []model.Run{
		{Text: "kept "}, {Text: "removed ", Rev: rev(model.RevDelete)}, {Text: "added", Rev: rev(model.RevInsert)},
	}}
	plain := &model.Paragraph{Runs: []model.Run{{Text: "kept added"}}}
	d := docOf(p, plain)
	e := layoutDoc(d)
	width := func(q *model.Paragraph) float64 { return e.cache[q].Lines[0].Width }
	underlined := func() bool {
		for _, it := range e.cache[p].Lines[0].Items {
			if it.St != nil && (it.St.Underline || it.St.Strike) {
				return true
			}
		}
		return false
	}
	if !e.ShowMarkup() || !underlined() || len(e.Pages[0].Rules) == 0 || width(p) <= width(plain) {
		t.Errorf("marked: underline %v, %d bars, widths %v and %v", underlined(), len(e.Pages[0].Rules), width(p), width(plain))
	}
	e.SetShowMarkup(false)
	e.Layout()
	if e.ShowMarkup() || underlined() || len(e.Pages[0].Rules) != 0 || width(p) != width(plain) {
		t.Errorf("not marked: underline %v, %d bars, widths %v and %v", underlined(), len(e.Pages[0].Rules), width(p), width(plain))
	}
	// Showing hidden text does not bring the deleted text back.
	e.SetShowHidden(true)
	e.Layout()
	if width(p) != width(plain) {
		t.Errorf("with hidden text shown the deleted text takes room: %v, %v", width(p), width(plain))
	}
	e.SetShowHidden(false)
	e.SetShowMarkup(true)
	e.Layout()
	if !underlined() || len(e.Pages[0].Rules) == 0 {
		t.Error("turning markup back on does not mark the changes again")
	}
}
