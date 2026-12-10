package main

import (
	"reflect"
	"testing"

	"officelite/common/proof/spell"
)

// Our word lists: plain words go to every variant; an American and a
// British spelling split the variants, the -ize one taking the American
// spelling when only -ize/-ise differs; comments and notes are skipped.
func TestParseOurWords(t *testing.T) {
	all := spell.US | spell.GBIse | spell.GBIze
	got, err := parseOurWords("# a comment\n\ncomparator\nLaplacian  # note\ntokenizer\ttokeniser\nanalog\tanalogue\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []ourWord{{"comparator", all}, {"Laplacian", all},
		{"tokenizer", spell.US | spell.GBIze}, {"tokeniser", spell.GBIse},
		{"analog", spell.US}, {"analogue", spell.GBIse | spell.GBIze}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	for _, bad := range []string{"a b c", "same\tsame"} {
		if _, err := parseOurWords(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	// The lists themselves parse.
	for _, l := range []string{extraWords, technicalWords} {
		if _, err := parseOurWords(l); err != nil {
			t.Error(err)
		}
	}
}
