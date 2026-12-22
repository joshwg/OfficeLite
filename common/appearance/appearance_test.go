// Tests of the appearance setting: its names, the night hours and saving
// it in the settings file.

package appearance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"officelite/common/autorecover"
)

// TestNames checks that every mode's stored name parses back to it and
// that anything else doesn't parse.
func TestNames(t *testing.T) {
	for _, m := range Modes {
		if got, ok := Parse(m.String()); !ok || got != m {
			t.Errorf("Parse(%q) = %v, %v; want %v", m.String(), got, ok, m)
		}
	}
	if _, ok := Parse("night"); ok {
		t.Error(`Parse("night") succeeded`)
	}
}

// TestIsDark checks the night hours' edges and the fixed modes.
func TestIsDark(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 17, h, m, 0, 0, time.Local) }
	for _, c := range []struct {
		t    time.Time
		dark bool
	}{
		{at(6, 59), true}, {at(7, 0), false}, {at(12, 0), false},
		{at(18, 59), false}, {at(19, 0), true}, {at(0, 0), true},
	} {
		if got := Auto.IsDark(c.t); got != c.dark {
			t.Errorf("Auto.IsDark(%s) = %v, want %v", c.t.Format("15:04"), got, c.dark)
		}
		if Light.IsDark(c.t) || !Dark.IsDark(c.t) {
			t.Errorf("Light or Dark changed with the time at %s", c.t.Format("15:04"))
		}
	}
}

// TestSetting checks that the mode is Automatic and not chosen until set,
// and that a set mode is saved in the settings file, keeping its other
// keys, and read back by a later process.
func TestSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	old := autorecover.SettingsPath
	autorecover.SettingsPath = func() string { return path }
	t.Cleanup(func() { autorecover.SettingsPath = old; Reload() })
	if err := os.WriteFile(path, []byte(`{"autoRecoverMinutes": 10}`), 0o600); err != nil {
		t.Fatal(err)
	}
	Reload()
	if Current() != Auto || Chosen() {
		t.Fatalf("before setting: %v, chosen %v; want Automatic, not chosen", Current(), Chosen())
	}
	if err := Set(Dark); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(data); !strings.Contains(s, `"appearance": "dark"`) || !strings.Contains(s, "autoRecoverMinutes") {
		t.Errorf("settings file = %s", s)
	}
	Reload() // as a later process would read it
	if Current() != Dark || !Chosen() {
		t.Errorf("after reload: %v, chosen %v; want Dark, chosen", Current(), Chosen())
	}
}

// TestDarkColors checks dark mode's document colors: defaults until set,
// stored upper case with "#", read back by a later process, a bad value
// taken as the default, and ParseColor's rules.
func TestDarkColors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	old := autorecover.SettingsPath
	autorecover.SettingsPath = func() string { return path }
	t.Cleanup(func() { autorecover.SettingsPath = old; Reload() })
	Reload()
	if p, x := DarkColors(); p != "" || x != "" {
		t.Fatalf("before setting: %q, %q; want the defaults", p, x)
	}
	if err := SetDarkColors("#102030", "f0e0d0"); err != nil {
		t.Fatal(err)
	}
	Reload()
	if p, x := DarkColors(); p != "#102030" || x != "#F0E0D0" {
		t.Errorf("after reload: %q, %q", p, x)
	}
	if err := SetDarkColors("navy", ""); err != nil {
		t.Fatal(err)
	}
	if p, x := DarkColors(); p != "" || x != "" {
		t.Errorf("bad page color: %q, %q; want the defaults", p, x)
	}
	for in, ok := range map[string]bool{"": true, "#ABCDEF": true, "abcdef": true, "#FFABCDEF": false, "#ABC": false, "red": false} {
		if _, got := ParseColor(in); got != ok {
			t.Errorf("ParseColor(%q) ok = %v", in, got)
		}
	}
}
