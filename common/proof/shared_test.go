package proof

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"officelite/common/autorecover"
)

// tempSettings points the settings file into a temporary directory.
func tempSettings(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.json")
	old := autorecover.SettingsPath
	autorecover.SettingsPath = func() string { return path }
	Reload()
	t.Cleanup(func() { Wait(); autorecover.SettingsPath = old; Reload() })
	return path
}

func TestSharedSettings(t *testing.T) {
	path := tempSettings(t)
	if got := CurrentSettings(); got != DefaultSettings() {
		t.Fatalf("settings without a file = %+v", got)
	}
	c, gen := Shared()
	if c == nil || len(c.Check("colour teh")) != 2 {
		t.Fatal("no checker, or not American by default")
	}

	s := DefaultSettings()
	s.Lang, s.IgnoreUpper = EnglishGB, false
	if err := SetSettings(s); err != nil {
		t.Fatal(err)
	}
	c2, gen2 := Shared()
	if gen2 == gen || c2 == c {
		t.Error("a new setting did not change the generation and the checker")
	}
	if got := flagged(c2, "colour color XYZZY"); len(got) != 2 {
		t.Errorf("British, capitals checked: %v", got)
	}
	// Saved, next to other keys, and read back by a new process.
	if err := autorecover.SaveSetting("autoSaveDefault", true); err != nil {
		t.Fatal(err)
	}
	Reload()
	if got := CurrentSettings(); got != s {
		t.Errorf("read back %+v, want %+v", got, s)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), `"proofLanguage": "en-GB"`) || !strings.Contains(string(data), "autoSaveDefault") {
		t.Errorf("settings file: %s", data)
	}

	// Spelling off: nothing misspelled is reported. Grammar off too: no
	// checker at all.
	s.Spelling = false
	SetSettings(s)
	if c, _ := Shared(); c == nil || len(flagged(c, "teh colour")) != 0 {
		t.Error("spelling reported while it is off")
	}
	s.Grammar = false
	SetSettings(s)
	if c, _ := Shared(); c != nil {
		t.Error("a checker while spelling and grammar are off")
	}
	s.Grammar = true
	// A language the file names but we lack keeps the default.
	autorecover.SaveSetting("proofLanguage", "tlh")
	autorecover.SaveSetting("proofSpelling", "yes") // not a bool
	Reload()
	if got := CurrentSettings(); got.Lang != EnglishUS || !got.Spelling {
		t.Errorf("bad values in the file gave %+v", got)
	}
}

func TestSharedIgnoreAndDictionary(t *testing.T) {
	path := tempSettings(t)
	c, gen := Shared()
	const s = "zorblax frobni"
	if len(c.Check(s)) != 2 {
		t.Fatal("test words are in the dictionary")
	}
	IgnoreAllShared("zorblax")
	if err := AddToDictionary("frobni"); err != nil {
		t.Fatal(err)
	}
	c, gen2 := Shared()
	if gen2 == gen || len(c.Check(s)) != 0 {
		t.Errorf("after Ignore All and Add: %v", flagged(c, s))
	}
	// The ignored word survives a change of settings; the added word is
	// in dictionary.txt next to the settings.
	set := DefaultSettings()
	set.Lang = EnglishGB
	SetSettings(set)
	if c, _ := Shared(); len(c.Check(s)) != 0 {
		t.Errorf("after a settings change: %v", flagged(c, s))
	}
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "dictionary.txt")); err != nil || string(data) != "frobni\n" {
		t.Errorf("dictionary.txt: %q, %v", data, err)
	}
	// A new process keeps the dictionary and forgets the ignored word.
	Reload()
	if c, _ := Shared(); len(c.Check(s)) != 1 {
		t.Errorf("after a restart: %v", flagged(c, s))
	}
	if UserDictionary().Remove("frobni") != nil {
		t.Fatal("Remove failed")
	}
	Changed()
	if c, _ := Shared(); len(c.Check(s)) != 2 {
		t.Error("removed word still correct")
	}
}

// No settings file (the browser): defaults, nothing saved, no error.
func TestSharedNoFile(t *testing.T) {
	old := autorecover.SettingsPath
	autorecover.SettingsPath = func() string { return "" }
	Reload()
	t.Cleanup(func() { autorecover.SettingsPath = old; Reload() })
	if UserDictPath() != "" {
		t.Error("a dictionary path without a settings path")
	}
	if err := SetSettings(DefaultSettings()); err != nil {
		t.Error(err)
	}
	if err := AddToDictionary("frobni"); err != nil {
		t.Error(err)
	}
	if c, _ := Shared(); c == nil || len(c.Check("frobni")) != 0 {
		t.Error("the word was not kept in memory")
	}
}

// Saves started together leave the file with the last settings applied,
// and Wait waits for them.
func TestSharedSaveOrder(t *testing.T) {
	path := tempSettings(t)
	s := DefaultSettings()
	for i := range 20 {
		s.Spelling = i%2 == 0
		s.IgnoreUpper = i%3 == 0
		ApplySettings(s)
		Async(func() { SaveSettings() })
	}
	Wait()
	want := CurrentSettings()
	Reload()
	if got := CurrentSettings(); got != want {
		t.Errorf("file has %+v, memory had %+v", got, want)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "proofIgnoreAddresses") {
		t.Errorf("settings file: %s", data)
	}
}

// Grammar is on by default, can be had without spelling, is saved with
// the rules turned off, and a rule turned off stops being reported.
func TestSharedGrammar(t *testing.T) {
	path := tempSettings(t)
	const text = "Their is a apple and a teh."
	kinds := func() (spelling, grammar int) {
		c, _ := Shared()
		if c == nil {
			return 0, 0
		}
		for _, is := range c.Check(text) {
			if is.Kind == Grammar {
				grammar++
			} else {
				spelling++
			}
		}
		return
	}
	if s, g := kinds(); s != 1 || g != 2 {
		t.Fatalf("defaults: %d spelling, %d grammar", s, g)
	}
	_, gen := Shared()
	SetRuleOff("a-an", true)
	SetRuleOff("no-such-rule", true)
	if _, gen2 := Shared(); gen2 == gen {
		t.Error("turning a rule off did not change the generation")
	}
	if s, g := kinds(); s != 1 || g != 1 {
		t.Errorf("a-an off: %d spelling, %d grammar", s, g)
	}
	set := CurrentSettings()
	set.Spelling = false
	if err := SetSettings(set); err != nil {
		t.Fatal(err)
	}
	if s, g := kinds(); s != 0 || g != 1 {
		t.Errorf("spelling off: %d spelling, %d grammar", s, g)
	}
	Reload()
	if got := CurrentSettings(); got.Spelling || !got.Grammar || got.RulesOff != "a-an,no-such-rule" {
		t.Errorf("read back %+v", got)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), `"proofRulesOff": "a-an,no-such-rule"`) {
		t.Errorf("settings file: %s", data)
	}
	set.Grammar = false
	SetSettings(set)
	if c, _ := Shared(); c != nil {
		t.Error("a checker with spelling and grammar both off")
	}
}

// A settings file from before grammar checking, with spelling turned off:
// grammar stays off too. With spelling on, or grammar chosen, it does not.
func TestSharedSpellingOffBeforeGrammar(t *testing.T) {
	tempSettings(t)
	autorecover.SaveSetting("proofSpelling", false)
	Reload()
	if got := CurrentSettings(); got.Spelling || got.Grammar {
		t.Errorf("spelling off, no grammar key: %+v", got)
	}
	autorecover.SaveSetting("proofGrammar", true)
	Reload()
	if got := CurrentSettings(); got.Spelling || !got.Grammar {
		t.Errorf("spelling off, grammar chosen: %+v", got)
	}
	// Names that are no rules are kept, empty ones dropped.
	autorecover.SaveSetting("proofRulesOff", "zzz-later-rule,,a-an, ,a-an")
	Reload()
	if got := CurrentSettings().RulesOff; got != "a-an,zzz-later-rule" {
		t.Errorf("rules off = %q", got)
	}
	if RuleOff("") || !RuleOff("a-an") {
		t.Error("RuleOff of no name, or of a-an")
	}
}

// TestPredict checks that predictions follow their setting and the
// language chosen for spelling, and that the setting is saved.
func TestPredict(t *testing.T) {
	path := tempSettings(t)
	const before = "the World Health Organi"
	for lang, want := range map[Lang]string{EnglishUS: "zation", EnglishGB: "sation", EnglishGBOxford: "zation"} {
		s := DefaultSettings()
		s.Lang = lang
		ApplySettings(s)
		if got := Predict(before); got != want {
			t.Errorf("%s: Predict(%q) = %q, want %q", lang, before, got, want)
		}
	}
	// The user's own words count as right: with the British spelling
	// added to an American dictionary, the word could be either, and the
	// filter worked out before the word was added is not used again.
	us := DefaultSettings()
	ApplySettings(us)
	const km = "It is ten kilomet"
	if got := Predict(km); got != "ers" {
		t.Fatalf("American: Predict(%q) = %q", km, got)
	}
	if err := AddToDictionary("kilometres"); err != nil {
		t.Fatal(err)
	}
	if got := Predict(km); got == "ers" {
		t.Errorf("after adding kilometres to the dictionary: still %q", got)
	}
	if err := RemoveFromDictionary("kilometres"); err != nil {
		t.Fatal(err)
	}
	if got := Predict(km); got != "ers" {
		t.Errorf("after removing it again: %q", got)
	}
	if got := Predict("the quick brown "); got != "" {
		t.Errorf("a prediction where nothing is likely: %q", got)
	}
	s := DefaultSettings()
	if !s.Predict {
		t.Fatal("predictions are off by default")
	}
	s.Predict = false
	if err := SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if got := Predict(before); got != "" {
		t.Errorf("with predictions off: %q", got)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), `"proofPredict": false`) {
		t.Errorf("settings file: %s", data)
	}
	if Reload(); CurrentSettings().Predict || Predict(before) != "" {
		t.Error("the setting was not read back")
	}
	// A window's test may stand in for the model, while predictions are on.
	Predictor = func(string) string { return "x" }
	defer func() { Predictor = nil }()
	if got := Predict(before); got != "" {
		t.Errorf("the stand-in spoke with predictions off: %q", got)
	}
	s.Predict = true
	ApplySettings(s)
	if got := Predict(before); got != "x" {
		t.Errorf("the stand-in: %q", got)
	}
}
