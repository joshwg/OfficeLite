package proof

import (
	"slices"
	"testing"
)

// TestNames: people's names are left alone, from the names list (Damron,
// Peeples, Trantham, Neill) or from the words around them (Konklin after a
// given name or a title); typing mistakes and lower-case names are still
// marked. Jeff's list, 2026-12-24, all of which Word accepts.
func TestNames(t *testing.T) {
	c := checker(t, DefaultOptions(), nil)
	tests := []struct {
		in   string
		want []string
	}{
		{"John Williams, Michelle, Don, Bob, Neill, Jonathan Damron, Kris Konklin, John Shaw, Jack Peeples, Jon Trantham.", nil},
		{"Damron and Peeples met Trantham's team; the Damrons came too.", nil},
		{"Mr. Konklin and Dr Konklin spoke; Professor Konklin did not.", nil},
		{"As B. Murmann and Pelgrom et al. showed, and Murmann, B. agreed.", nil},
		{"Jan van der Tuijl and Hans de Vries wrote it.", nil},
		{"O'Neill and O’Neill came.", nil},
		// Still marked: a surname the list lacks with nothing around it,
		// a name in lower case, and everyday typing mistakes.
		{"Konklin called.", []string{"Konklin"}},
		{"We met damron and peeples.", []string{"damron", "peeples"}},
		{"Teh report was recieved.", []string{"Teh", "recieved"}},
		{"The Board's decison was final.", []string{"decison"}},
	}
	for _, tt := range tests {
		var got []string
		for _, is := range c.Check(tt.in) {
			if is.Kind == Spelling {
				got = append(got, is.Word)
			}
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%q: marked %q, want %q", tt.in, got, tt.want)
		}
	}
}
