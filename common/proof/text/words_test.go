package text

import (
	"reflect"
	"testing"
)

func TestWords(t *testing.T) {
	type w struct {
		text       string
		start, end int
		flags      string // d = HasDigit, u = Upper, l = Literal, s = Special
	}
	tests := []struct {
		in   string
		want []w
	}{
		{"", nil},
		{"   \t\n", nil},
		{"Hello, world!", []w{{"Hello", 0, 5, ""}, {"world", 7, 12, ""}}},
		{"don't o'clock rock 'n' roll", []w{{"don't", 0, 5, ""}, {"o'clock", 6, 13, ""},
			{"rock", 14, 18, ""}, {"n", 20, 21, ""}, {"roll", 23, 27, ""}}},
		{"can’t", []w{{"can’t", 0, 5, ""}}},
		{"the dogs' bowls", []w{{"the", 0, 3, ""}, {"dogs'", 4, 9, ""}, {"bowls", 10, 15, ""}}},
		// A closing quotation mark is not a possessive.
		{"'dogs' and 'cats'", []w{{"dogs", 1, 5, ""}, {"and", 7, 10, ""}, {"cats", 12, 16, ""}}},
		// Also when the quotation is several words long, or curly.
		{"called 'my dogs' and ‘his cats’ twice; the dogs' bowls", []w{{"called", 0, 6, ""}, {"my", 8, 10, ""},
			{"dogs", 11, 15, ""}, {"and", 17, 20, ""}, {"his", 22, 25, ""}, {"cats", 26, 30, ""}, {"twice", 32, 37, ""},
			{"the", 39, 42, ""}, {"dogs'", 43, 48, ""}, {"bowls", 49, 54, ""}}},
		// Combining marks alone are not a word (a keycap emoji is # + two marks).
		{"#\ufe0f\u20e3 e\u0301t\u0301", []w{{"e\u0301t\u0301", 4, 8, ""}}},
		{"well-known", []w{{"well", 0, 4, ""}, {"known", 5, 10, ""}}},
		{"and/or", []w{{"and", 0, 3, ""}, {"or", 4, 6, ""}}},
		{"NASA and mp3, 21st B2B", []w{{"NASA", 0, 4, "u"}, {"and", 5, 8, ""}, {"mp3", 9, 12, "d"},
			{"21st", 14, 18, "d"}, {"B2B", 19, 22, "du"}}},
		{"I A", []w{{"I", 0, 1, ""}, {"A", 2, 3, ""}}},
		// Positions count characters, not bytes.
		{"naïve café wörd", []w{{"naïve", 0, 5, ""}, {"café", 6, 10, ""}, {"wörd", 11, 15, ""}}},
		{"x \ufffc y", []w{{"x", 0, 1, ""}, {"y", 4, 5, ""}}},
		// Literals.
		{"see https://example.com/a-b now", []w{{"see", 0, 3, ""}, {"https", 4, 9, "l"}, {"example", 12, 19, "l"},
			{"com", 20, 23, "l"}, {"a", 24, 25, "l"}, {"b", 26, 27, "l"}, {"now", 28, 31, ""}}},
		{"jo@example.org", []w{{"jo", 0, 2, "l"}, {"example", 3, 10, "l"}, {"org", 11, 14, "l"}}},
		{"report.docx.", []w{{"report", 0, 6, "l"}, {"docx", 7, 11, "l"}}},
		{"end. Start", []w{{"end", 0, 3, ""}, {"Start", 5, 10, ""}}},
		{"max_len", []w{{"max", 0, 3, "ls"}, {"len", 4, 7, "ls"}}},
		{`C:\Users\jo`, []w{{"C", 0, 1, "l"}, {"Users", 3, 8, "ls"}, {"jo", 9, 11, "ls"}}},
		{"/usr/lib usr/lib/x", []w{{"usr", 1, 4, "l"}, {"lib", 5, 8, "l"}, {"usr", 9, 12, "l"}, {"lib", 13, 16, "l"}, {"x", 17, 18, "l"}}},
		{"www.example.com", []w{{"www", 0, 3, "l"}, {"example", 4, 11, "l"}, {"com", 12, 15, "l"}}},
		// Notation: a symbol, a glued bracket or a slash with a digit
		// against a word makes it Special.
		{"y=mx+b", []w{{"y", 0, 1, "s"}, {"mx", 2, 4, "s"}, {"b", 5, 6, "s"}}},
		{"f(x) H(s) a[i] vs (see)", []w{{"f", 0, 1, "s"}, {"x", 2, 3, "s"}, {"H", 5, 6, "s"}, {"s", 7, 8, "s"},
			{"a", 10, 11, "s"}, {"i", 12, 13, "s"}, {"vs", 15, 17, ""}, {"see", 19, 22, ""}}},
		{"R&D Qx# $x fs/2 1/f and/or", []w{{"R", 0, 1, "s"}, {"D", 2, 3, "s"}, {"Qx", 4, 6, "s"}, {"x", 9, 10, "s"},
			{"fs", 11, 13, "s"}, {"2", 14, 15, "d"}, {"1", 16, 17, "d"}, {"f", 18, 19, "s"}, {"and", 20, 23, ""}, {"or", 24, 26, ""}}},
		{"Vgs≈Vth x^ab ±vdd €uro", []w{{"Vgs", 0, 3, "s"}, {"Vth", 4, 7, "s"}, {"x", 8, 9, "s"}, {"ab", 10, 12, "s"},
			{"vdd", 14, 17, "s"}, {"uro", 19, 22, "s"}}},
		// An object or symbol-font text inside a word (U+FFFC), a kept
		// Symbol-font character (U+F06D).
		{"C￼￼ mA", []w{{"C", 0, 1, "s"}, {"m", 4, 5, "s"}, {"A", 6, 7, "s"}}},
		// Marks after a word leave it a word: a footnote star, ®, ™, °,
		// a dagger, a plural (s) or (es), a closing bracket.
		{"note* Wordz® Acme™ 90° ref† word(s) box(es) (aside)", []w{{"note", 0, 4, ""}, {"Wordz", 6, 11, ""},
			{"Acme", 13, 17, ""}, {"90", 19, 21, "d"}, {"ref", 23, 26, ""}, {"word", 28, 32, ""}, {"s", 33, 34, "s"},
			{"box", 36, 39, ""}, {"es", 40, 42, "s"}, {"aside", 45, 50, ""}}},
		// Prose punctuation is not notation.
		{`(well-known), "quoted"; end: 'yes'!`, []w{{"well", 1, 5, ""}, {"known", 6, 11, ""}, {"quoted", 15, 21, ""},
			{"end", 24, 27, ""}, {"yes", 30, 33, ""}}},
	}
	for _, tc := range tests {
		var got []w
		for _, x := range Words(tc.in) {
			flags := ""
			if x.HasDigit {
				flags += "d"
			}
			if x.Upper {
				flags += "u"
			}
			if x.Literal {
				flags += "l"
			}
			if x.Special {
				flags += "s"
			}
			got = append(got, w{x.Text, x.Start, x.End, flags})
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Words(%q)\n got %v\nwant %v", tc.in, got, tc.want)
		}
	}
}

// Every word's range must give back its text.
func TestWordRanges(t *testing.T) {
	const s = "“Naïve” café-goers don’t pay £3.50 at www.example.com, the dogs' owners said."
	runes := []rune(s)
	for _, w := range Words(s) {
		if got := string(runes[w.Start:w.End]); got != w.Text {
			t.Errorf("range [%d,%d) is %q, word is %q", w.Start, w.End, got, w.Text)
		}
	}
}
