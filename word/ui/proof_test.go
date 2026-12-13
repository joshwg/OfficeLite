package ui

import (
	"path/filepath"
	"reflect"
	"testing"

	"gioui.org/io/key"

	"officelite/common/autorecover"
	"officelite/common/proof"
	"officelite/word/model"
)

// spellHarness is a harness whose proofing settings and user dictionary
// are in a temporary directory, with the defaults.
func spellHarness(t *testing.T) *harness {
	t.Helper()
	settings := filepath.Join(t.TempDir(), "settings.json")
	old := autorecover.SettingsPath
	autorecover.SettingsPath = func() string { return settings }
	proof.Reload()
	// No save may still be running when the settings file moves back.
	t.Cleanup(func() { proof.Wait(); autorecover.SettingsPath = old; proof.Reload() })
	return newHarness(t)
}

// saved waits for the saves a command started and runs what they posted
// back to the window.
func (h *harness) saved() {
	proof.Wait()
	h.d.calls.Run()
	h.frame()
}

// shown lists the underlined words of paragraph i.
func shown(d *window, i int) []string {
	var words []string
	for _, is := range d.spellShown(i) {
		words = append(words, is.word)
	}
	return words
}

// TestSpellingAsYouType checks that misspelled words are found as they
// are typed, that the word at the caret is not marked until the caret
// leaves it, and that an edit rechecks only what it must.
func TestSpellingAsYouType(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	h.typeText("Teh quick brwon")
	if got, want := shown(d, 0), []string{"Teh"}; !reflect.DeepEqual(got, want) {
		t.Errorf("while typing brwon: %v, want %v", got, want)
	}
	h.typeText(" fox")
	if got, want := shown(d, 0), []string{"Teh", "brwon"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after the space: %v, want %v", got, want)
	}
	// Moving the caret away from an unfinished word marks it; coming
	// back by a click or an arrow does not unmark it.
	h.typeText(" jumpd")
	h.press(key.NameHome, 0)
	if got := shown(d, 0); len(got) != 3 {
		t.Errorf("after Home: %v", got)
	}
	h.press(key.NameEnd, 0)
	if got := shown(d, 0); len(got) != 3 {
		t.Errorf("back at the end: %v", got)
	}

	// Backspace in the word at the caret keeps it unmarked, as typing
	// does; so does typing on.
	h.typeText(" wrold")
	h.press(key.NameDeleteBackward, 0)
	if got := shown(d, 0); len(got) != 3 {
		t.Errorf("after Backspace in the word being typed: %v", got)
	}
	h.typeText("d")
	if got := shown(d, 0); len(got) != 3 {
		t.Errorf("typing on after Backspace: %v", got)
	}
	for range 6 {
		h.press(key.NameDeleteBackward, 0)
	}

	// The ranges are caret offsets of the paragraph.
	text := []rune(d.ed.Para(0).Text())
	for _, is := range d.spellIssues(d.ed.Para(0)) {
		if got := string(text[is.a:is.b]); got != is.word {
			t.Errorf("range [%d,%d) is %q, word %q", is.a, is.b, got, is.word)
		}
	}

	// A second paragraph: the first one's result is kept as it is.
	first := d.spell.paras[d.ed.Para(0)]
	h.press(key.NameReturn, 0)
	h.typeText("Anohter line ")
	if got, want := shown(d, 1), []string{"Anohter"}; !reflect.DeepEqual(got, want) {
		t.Errorf("second paragraph: %v, want %v", got, want)
	}
	d.spellIssues(d.ed.Para(0))
	if d.spell.paras[d.ed.Para(0)] != first {
		t.Error("an edit elsewhere rechecked the first paragraph")
	}
	// Undo puts copies of the paragraphs back; they are checked again.
	d.ed.Undo()
	h.frame()
	if got := shown(d, 0); len(got) != 3 {
		t.Errorf("after undo: %v", got)
	}
}

// TestSpellingMenu checks the right-click commands of a misspelled word:
// the suggestions replace it as one undoable step, Ignore All and Add to
// Dictionary unmark it, and other words get no such commands.
func TestSpellingMenu(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	h.typeText("I recieve zorblax and frobni daily ")
	h.frame()

	// On a correct word the menu starts with Cut, as before.
	d.ed.SetCaret(model.Pos{Off: 26}, false) // in "daily"... after frobni
	d.ed.SetCaret(model.Pos{Off: 31}, false)
	d.openContextMenu(h.at(d.ed.Sel.Caret).Round())
	if d.v.m.items[0].Label != "Cut" {
		t.Errorf("menu on a correct word starts with %q", d.v.m.items[0].Label)
	}

	// On recieve: suggestions first, then the two commands.
	d.ed.SetCaret(model.Pos{Off: 4}, false)
	d.openContextMenu(h.at(d.ed.Sel.Caret).Round())
	labels := menuLabels(d)
	if d.v.m.items[0].Label != "receive" || labels["Ignore All"] == 0 || labels["Add to Dictionary"] == 0 || labels["Cut"] < labels["Add to Dictionary"] {
		t.Fatalf("menu on recieve: %v", d.v.m.items)
	}
	if n := labels["Ignore All"]; n > 6 {
		t.Errorf("%d items before Ignore All: more than five suggestions", n)
	}
	d.v.m.acts[0]()
	d.edited()
	if got := d.ed.Para(0).Text(); got != "I receive zorblax and frobni daily " {
		t.Errorf("after the suggestion: %q", got)
	}
	if c := d.ed.Sel; !c.Empty() || c.Caret.Off != 9 {
		t.Errorf("caret after the suggestion: %+v", c)
	}
	if got := d.ed.UndoLabels()[0]; got != "Spelling" {
		t.Errorf("undo label %q", got)
	}
	d.ed.Undo()
	d.edited()
	if got := d.ed.Para(0).Text(); got != "I recieve zorblax and frobni daily " {
		t.Errorf("after undo: %q", got)
	}

	// Ignore All and Add to Dictionary, with the word selected (a
	// double-click then a right-click).
	d.ed.Select(model.Pos{Off: 10}, model.Pos{Off: 17})
	d.openContextMenu(h.at(model.Pos{Off: 12}).Round())
	d.v.m.acts[menuLabels(d)["Ignore All"]]()
	d.edited()
	d.ed.SetCaret(model.Pos{Off: 24}, false)
	d.openContextMenu(h.at(d.ed.Sel.Caret).Round())
	d.v.m.acts[menuLabels(d)["Add to Dictionary"]]()
	d.edited()
	h.saved()
	if got, want := shown(d, 0), []string{"recieve"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after Ignore All and Add: %v, want %v", got, want)
	}
	if !proof.UserDictionary().Has("frobni") || proof.UserDictionary().Has("zorblax") {
		t.Errorf("user dictionary: %v", proof.UserDictionary().Words())
	}

	// The menu does not take the keyboard: a suggestion chosen after the
	// text changed under it does nothing.
	d.ed.SetCaret(model.Pos{Off: 4}, false)
	d.openContextMenu(h.at(d.ed.Sel.Caret).Round())
	stale := d.v.m.acts[0]
	d.ed.SetCaret(model.Pos{}, false)
	h.typeText("Hello ")
	stale()
	d.edited()
	if got := d.ed.Para(0).Text(); got != "Hello I recieve zorblax and frobni daily " {
		t.Errorf("a stale suggestion changed the text: %q", got)
	}
	for range 6 {
		h.press(key.NameDeleteBackward, 0)
	}

	// A word with no near spelling says so.
	d.ed.SetCaret(model.Pos{Off: 35}, false)
	h.typeText("qqxzvkj ")
	d.ed.SetCaret(model.Pos{Off: 37}, false)
	d.openContextMenu(h.at(d.ed.Sel.Caret).Round())
	if it := d.v.m.items[0]; it.Label != "(No Spelling Suggestions)" || !it.Disabled {
		t.Errorf("menu on qqxzvkj starts with %+v", it)
	}
}

// TestSpellingSettings checks that the Review menu's switch and the
// shared settings turn the underlines off and on and change what is
// marked, in a window that is already open.
func TestSpellingSettings(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	h.typeText("The colour of NASSA teh ")
	h.frame()
	if got, want := shown(d, 0), []string{"colour", "teh"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("defaults: %v, want %v", got, want)
	}
	if !d.reviewMenu().Items[revSpelling].Checked {
		t.Error("Check Spelling as You Type is not checked")
	}
	s := proof.CurrentSettings()
	s.Lang, s.IgnoreUpper = proof.EnglishGB, false
	proof.SetSettings(s)
	if got, want := shown(d, 0), []string{"NASSA", "teh"}; !reflect.DeepEqual(got, want) {
		t.Errorf("British, capitals checked: %v, want %v", got, want)
	}

	d.reviewChosen(revSpelling)
	h.saved()
	if proof.Reload(); proof.CurrentSettings().Spelling {
		t.Error("turning spelling off was not saved")
	}
	if got := shown(d, 0); got != nil || d.reviewMenu().Items[revSpelling].Checked {
		t.Errorf("after turning spelling off: %v", got)
	}
	d.ed.SetCaret(model.Pos{Off: 21}, false)
	d.openContextMenu(h.at(d.ed.Sel.Caret).Round())
	if d.v.m.items[0].Label != "Cut" {
		t.Errorf("menu with spelling off starts with %q", d.v.m.items[0].Label)
	}
	h.frame() // drawing with spelling off
	d.reviewChosen(revSpelling)
	if got := shown(d, 0); len(got) != 2 {
		t.Errorf("after turning it on again: %v", got)
	}
}

// TestSpellingTrackedDeletion checks that a word with a tracked deletion
// inside it is not marked (replacing it would settle the change), and
// that with Track Changes on a suggestion is itself a tracked change.
func TestSpellingTrackedDeletion(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	h.typeText("I reciieve mail and recieve more ")
	d.toggleTrackChanges()
	d.ed.Select(model.Pos{Off: 6}, model.Pos{Off: 7}) // the second i of reciieve
	d.ed.Backspace()
	d.edited()
	if !d.ed.HasRevisions() {
		t.Fatal("the deletion was not tracked")
	}
	if got, want := shown(d, 0), []string{"recieve"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("marked: %v, want only the second %v", got, want)
	}
	is := d.spellIssues(d.ed.Para(0))[0]
	d.ed.SetCaret(model.Pos{Off: is.a + 1}, false)
	d.openContextMenu(h.at(d.ed.Sel.Caret).Round())
	d.v.m.acts[0]()
	d.edited()
	// The old spelling stays, marked deleted, beside the new one.
	runes, _ := model.ProofText(d.ed.Para(0))
	if got := string(runes); got != "I recieve mail and receive more " {
		t.Errorf("text as read: %q", got)
	}
	if got := d.ed.UndoLabels()[0]; got != "Spelling" {
		t.Errorf("undo label %q", got)
	}
	if got := shown(d, 0); len(got) != 0 {
		t.Errorf("still marked: %v", got)
	}
}

// TestSpellingSpecialText checks that a word with part of it in
// subscript, superscript or a symbol font (C with Hold below it, Symbol
// "m" for µ) is not marked, whole or in part, while the words around it
// are checked as usual, and so is a word with a superscript or a
// footnote reference after it.
func TestSpellingSpecialText(t *testing.T) {
	h := spellHarness(t)
	p := &model.Paragraph{Runs: []model.Run{
		{Text: "Teh capacitor C"},
		{Text: "Hold", Props: model.RunProps{Vert: model.VertSub}},
		{Text: " and Vinqx"},
		{Text: "zz", Props: model.RunProps{Vert: model.VertSub}},
		{Text: " carry 5 "},
		{Text: "m", Props: model.RunProps{Font: "Symbol"}},
		{Text: "Aqz, but wrold is marked, and so are recieved"},
		{Text: "12", Props: model.RunProps{Vert: model.VertSuper}},
		{Text: " and notd"},
		{Kind: model.RunOpaque, Text: "\uFFFC"}, // a footnote reference
		{Text: ", while x"},
		{Text: "2", Props: model.RunProps{Vert: model.VertSuper}},
		{Text: "qy is notation."},
	}}
	var got []string
	for _, is := range h.d.spellIssues(p) {
		got = append(got, is.word)
	}
	if want := []string{"Teh", "wrold", "recieved", "notd"}; !reflect.DeepEqual(got, want) {
		t.Errorf("marked %v, want %v", got, want)
	}
}

// TestGrammarAsYouType checks grammar mistakes in the page: they are
// found beside the misspelled words, their menu has the rule's title, the
// correction and Don't Check This Rule, the correction is one undoable
// step, and the Review menu's switch turns them off alone.
func TestGrammarAsYouType(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	h.typeText("Their is a apple and teh pear here ")
	h.frame()
	var kinds []string
	for _, is := range d.spellShown(0) {
		if is.kind == proof.Grammar {
			kinds = append(kinds, is.rule+":"+is.word)
		} else {
			kinds = append(kinds, "spelling:"+is.word)
		}
	}
	if want := []string{"their-there:Their", "a-an:a", "spelling:teh"}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("found %v, want %v", kinds, want)
	}

	// The menu on "a": title, correction, the rule's switch, then Cut.
	d.ed.SetCaret(model.Pos{Off: 10}, false)
	d.openContextMenu(h.at(d.ed.Sel.Caret).Round())
	items := d.v.m.items
	labels := menuLabels(d)
	if items[0].Label != "A or an" || !items[0].Disabled || items[0].Tip == "" || items[1].Label != "an" ||
		labels["Don't Check This Rule"] != 3 || labels["Ignore All"] != 0 || labels["Cut"] < 4 {
		t.Fatalf("menu on a grammar mistake: %+v", items[:min(len(items), 6)])
	}
	d.v.m.acts[1]()
	d.edited()
	if got := d.ed.Para(0).Text(); got != "Their is an apple and teh pear here " {
		t.Errorf("after the correction: %q", got)
	}
	if got := d.ed.UndoLabels()[0]; got != "Grammar" {
		t.Errorf("undo label %q", got)
	}
	d.ed.Undo()
	d.edited()

	// Don't Check This Rule: that rule's marks go, in this and every
	// window, and the setting is saved.
	d.ed.SetCaret(model.Pos{Off: 2}, false)
	d.openContextMenu(h.at(d.ed.Sel.Caret).Round())
	if d.v.m.items[1].Label != "There" {
		t.Fatalf("menu on Their: %+v", d.v.m.items[:3])
	}
	d.v.m.acts[menuLabels(d)["Don't Check This Rule"]]()
	d.edited()
	h.saved()
	if !proof.RuleOff("their-there") || len(d.spellShown(0)) != 2 {
		t.Errorf("after Don't Check This Rule: off %v, %d marks", proof.RuleOff("their-there"), len(d.spellShown(0)))
	}
	if proof.Reload(); !proof.RuleOff("their-there") {
		t.Error("the rule's switch was not saved")
	}

	// Grammar off: only spelling is left; spelling off too: nothing.
	if !d.reviewMenu().Items[revGrammar].Checked {
		t.Error("Check Grammar as You Type is not checked")
	}
	d.reviewChosen(revGrammar)
	h.saved()
	if got := d.spellShown(0); len(got) != 1 || got[0].kind != proof.Spelling {
		t.Errorf("with grammar off: %+v", got)
	}
	d.reviewChosen(revSpelling)
	h.saved()
	if got := d.spellShown(0); got != nil {
		t.Errorf("with both off: %+v", got)
	}
	d.reviewChosen(revGrammar)
	h.saved()
	if got := d.spellShown(0); len(got) != 1 || got[0].kind != proof.Grammar {
		t.Errorf("grammar alone: %+v", got)
	}
}

// TestGrammarWhileTyping checks that a grammar mistake that may hang on
// the word being typed is not shown until that word is done: "an ho" on
// the way to "an hour" is never marked, "an dog" is once the word ends.
func TestGrammarWhileTyping(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	h.typeText("It took an ")
	for _, c := range "hour" {
		h.typeText(string(c))
		if got := d.spellShown(0); len(got) != 0 {
			t.Errorf("while typing hour, at %q: %+v", d.ed.Para(0).Text(), got)
		}
	}
	h.typeText(" to see an dog")
	if got := d.spellShown(0); len(got) != 0 {
		t.Errorf("while typing dog: %+v", got)
	}
	h.typeText(" ")
	if got := d.spellShown(0); len(got) != 1 || got[0].rule != "a-an" || got[0].word != "an" {
		t.Errorf("after the word: %+v", got)
	}
}

// TestGrammarLeavesObjectsAlone checks that a grammar range holding
// anything the checker did not see as text (a picture, hidden text) is
// not marked: its correction would delete it.
func TestGrammarLeavesObjectsAlone(t *testing.T) {
	h := spellHarness(t)
	d := h.d
	h.typeText("We saw the the cat today ")
	h.frame()
	if got := d.spellIssues(d.ed.Para(0)); len(got) != 1 || got[0].rule != "repeated-word" {
		t.Fatalf("plain text: %+v", got)
	}
	for name, between := range map[string]model.Run{
		"a picture":   {Kind: model.RunOpaque, Text: "\ufffc"},
		"hidden text": {Text: "secret ", Props: model.RunProps{Hidden: model.On}},
	} {
		p := &model.Paragraph{Runs: []model.Run{{Text: "We saw the "}, between, {Text: "the cat today "}}}
		d.spell = spellState{} // a paragraph the cache has not seen
		if got := d.spellIssues(p); len(got) != 0 {
			t.Errorf("with %s between the words: %+v", name, got)
		}
	}
	// A caret at the end of the word before a stray space is not on the
	// space's mark; one inside the mark is.
	d.ed.Select(model.Pos{}, model.Pos{Off: d.ed.Para(0).Len()})
	h.typeText("Hello there , world ")
	h.frame()
	d.ed.SetCaret(model.Pos{Off: 11}, false)
	if _, is, ok := d.spellIssueAt(); ok {
		t.Errorf("caret at the end of there is on %+v", is)
	}
	d.ed.SetCaret(model.Pos{Off: 12}, false)
	if _, is, ok := d.spellIssueAt(); !ok || is.rule != "space-before-mark" {
		t.Errorf("caret before the comma: %+v, %v", is, ok)
	}
}
