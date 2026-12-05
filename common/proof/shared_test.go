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

	// Off: no checker.
	s.Spelling = false
	SetSettings(s)
	if c, _ := Shared(); c != nil {
		t.Error("a checker while spelling is off")
	}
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
