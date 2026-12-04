package text

import (
	"reflect"
	"testing"
)

func TestWords(t *testing.T) {
	type w struct {
		text       string
		start, end int
		flags      string // d = HasDigit, u = Upper, l = Literal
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
		{"max_len", []w{{"max", 0, 3, "l"}, {"len", 4, 7, "l"}}},
		{`C:\Users\jo`, []w{{"C", 0, 1, "l"}, {"Users", 3, 8, "l"}, {"jo", 9, 11, "l"}}},
		{"/usr/lib usr/lib/x", []w{{"usr", 1, 4, "l"}, {"lib", 5, 8, "l"}, {"usr", 9, 12, "l"}, {"lib", 13, 16, "l"}, {"x", 17, 18, "l"}}},
		{"www.example.com", []w{{"www", 0, 3, "l"}, {"example", 4, 11, "l"}, {"com", 12, 15, "l"}}},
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
