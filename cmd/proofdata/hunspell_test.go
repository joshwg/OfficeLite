package main

import (
	"slices"
	"sort"
	"testing"

	"officelite/common/proof/spell"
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
	// What each word can be.
	forms := map[string]spell.Forms{}
	for _, w := range words {
		forms[w.text] |= w.forms
	}
	for w, want := range map[string]spell.Forms{
		"bake": spell.FormVerb, "baked": spell.FormEd, "bakes": spell.FormS | spell.FormVerbS,
		"pay": 0, "pays": spell.FormS, "kind": spell.FormAdj, "kindest": spell.FormDegree,
		"untied": spell.FormEd, "unties": spell.FormS | spell.FormVerbS, "untie": spell.FormVerb, "don't": 0,
	} {
		if forms[w] != want {
			t.Errorf("forms of %q = %08b, want %08b", w, forms[w], want)
		}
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

// TestForms checks what the affix rules are taken to say of a word: a
// form made by doubling a consonant is found by its base, -er is a
// comparative only beside -est, and a word that comes from a stem of
// one or two letters is not taken for a form of that stem.
func TestForms(t *testing.T) {
	const aff = `SFX S Y 1
SFX S   0     s          .

SFX D Y 1
SFX D   0     ed         .

SFX G Y 1
SFX G   0     ing        .

SFX R Y 1
SFX R   0     er         .

SFX T Y 1
SFX T   0     est        .

SFX Y Y 1
SFX Y   0     ly         .
`
	const dic = `20
stop/S
stopped
stopping
big
bigger
biggest
run/S
runner
running
walk/SDGR
quick/RTY
hi/SD
i/S
on/Y
re/D
red/RT
his
do/G
k/G
king/S
`
	words, err := expand([]byte(aff), []byte(dic))
	if err != nil {
		t.Fatal(err)
	}
	forms := map[string]spell.Forms{}
	for _, w := range words {
		forms[w.text] |= w.forms
	}
	for w, want := range map[string]spell.Forms{
		// Doubled consonants.
		"stop": spell.FormVerb, "stops": spell.FormS | spell.FormVerbS, "stopped": spell.FormEd, "stopping": spell.FormIng,
		"big": spell.FormAdj, "bigger": spell.FormDegree, "biggest": spell.FormDegree,
		"run": spell.FormVerb, "runs": spell.FormS | spell.FormVerbS, "running": spell.FormIng, "runner": 0,
		// A doer, not a comparative; a comparative.
		"walk": spell.FormVerb, "walker": 0, "quick": spell.FormAdj, "quicker": spell.FormDegree, "quickly": spell.FormLy,
		// Not forms of the short stems that happen to make them.
		"his": 0, "is": 0, "only": 0, "red": spell.FormAdj, "king": 0, "kings": spell.FormS,
		// do, go and be are real.
		"doing": spell.FormIng,
	} {
		if got, ok := forms[w]; !ok || got != want {
			t.Errorf("forms of %q = %08b (found %v), want %08b", w, got, ok, want)
		}
	}
}
