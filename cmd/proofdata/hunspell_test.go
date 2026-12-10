package main

import (
	"slices"
	"sort"
	"testing"
)

func TestExpand(t *testing.T) {
	const aff = `SET UTF-8
NOSUGGEST !
ONLYINCOMPOUND c
PFX U Y 1
PFX U   0     un         .

PFX A N 1
PFX A   0     re         .

SFX D Y 4
SFX D   0     d          e
SFX D   y     ied        [^aeiou]y
SFX D   0     ed         [^ey]
SFX D   0     ed         [aeiou]y

SFX S Y 4
SFX S   y     ies        [^aeiou]y
SFX S   0     s          [aeiou]y
SFX S   0     es         [sxzh]
SFX S   0     s          [^sxzhy]

SFX M Y 1
SFX M   0     's         .

SFX T N 1
SFX T   0     est        .
`
	const dic = `9
bake/DS
carry/DS
play/DS
do/UA
pay/AS
kind/UT
tie/UDS
rude/!
1st/c
1/n
don’t
`
	words, err := expand([]byte(aff), []byte(dic))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	taboo := map[string]bool{}
	for _, w := range words {
		got = append(got, w.text)
		taboo[w.text] = w.noSuggest
	}
	sort.Strings(got)
	got = slices.Compact(got)
	want := []string{
		"bake", "baked", "bakes",
		"carried", "carries", "carry",
		"do", "don't", "play", "played", "plays", "redo", "rude",
		"tie", "tied", "ties", "undo",
		// U (Y) combines with the suffixes marked Y.
		"untie", "untied", "unties",
		// A (N) does not: repay but no repays. Nor does T (N): unkind
		// and kindest but no unkindest.
		"pay", "pays", "repay", "kind", "kindest", "unkind",
	}
	sort.Strings(want)
	if !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if !taboo["rude"] || taboo["bake"] {
		t.Errorf("NOSUGGEST: rude %v, bake %v", taboo["rude"], taboo["bake"])
	}
}

func TestExpandErrors(t *testing.T) {
	if _, err := expand([]byte("SFX D Y 1\nSFX D 0 ed/S .\n"), []byte("1\nx/D\n")); err == nil {
		t.Error("an affix with flags was accepted")
	}
	if _, err := expand([]byte("SFX D Y 1\nSFX D 0 ed [\n"), []byte("1\nx/D\n")); err == nil {
		t.Error("a bad condition was accepted")
	}
}

func TestRank(t *testing.T) {
	if rank(0) != 0 || rank(1) != 1 || rank(1e30) != 31 {
		t.Errorf("rank(0), rank(1), rank(1e30) = %d, %d, %d", rank(0), rank(1), rank(1e30))
	}
	if !(rank(1e6) < rank(1e9)) {
		t.Error("rank does not grow with the count")
	}
}
