package proof

import (
	"errors"
	"reflect"
	"sync"
	"testing"

	"officelite/common/autorecover"
)

// fakeRemote is a remote in memory. gate, when set, holds load back until
// it is closed, as a slow network would.
type fakeRemote struct {
	mu    sync.Mutex
	data  []byte
	saves int
	fail  error
	gate  chan struct{}
}

func (f *fakeRemote) load() ([]byte, error) {
	if f.gate != nil {
		<-f.gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.data, f.fail
}

func (f *fakeRemote) save(data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.data, f.saves = data, f.saves+1
	return nil
}

func (f *fakeRemote) get() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return string(f.data)
}

// useRemote makes f the store, with no settings file, as in the browser.
func useRemote(t *testing.T, f *fakeRemote) {
	t.Helper()
	oldPath, oldStore := autorecover.SettingsPath, store
	autorecover.SettingsPath = func() string { return "" }
	store = f
	Reload()
	t.Cleanup(func() { Wait(); autorecover.SettingsPath, store = oldPath, oldStore; Reload() })
}

// TestRemote checks that with a remote the settings and words are
// fetched after the first use, saved to it whole, and read back by a new
// page.
func TestRemote(t *testing.T) {
	f := &fakeRemote{}
	useRemote(t, f)
	// Nothing stored yet: the defaults.
	if got := CurrentSettings(); got != DefaultSettings() {
		t.Fatalf("settings = %+v", got)
	}
	Wait()
	s := DefaultSettings()
	s.Lang, s.IgnoreDigits = EnglishGBOxford, false
	if err := SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := AddToDictionary("frobni"); err != nil {
		t.Fatal(err)
	}
	if err := AddToDictionary("O’Zorb"); err != nil {
		t.Fatal(err)
	}
	want := `{"spelling":true,"language":"en-GB-oxendict","ignoreUpper":true,"ignoreDigits":false,"ignoreAddresses":true,"words":["O'Zorb","frobni"]}`
	if got := f.get(); got != want {
		t.Errorf("stored %s\n  want %s", got, want)
	}

	// A new page: defaults at first, then what was stored.
	gen := func() int { _, g := Shared(); return g }
	Reload()
	before := gen()
	Wait()
	if got := CurrentSettings(); got != s {
		t.Errorf("fetched %+v, want %+v", got, s)
	}
	c, after := Shared()
	if after == before || len(c.Check("frobni O'Zorb colour organize")) != 0 {
		t.Errorf("after the fetch: generation %d to %d, marks %v", before, after, flagged(c, "frobni O'Zorb colour organize"))
	}
}

// What the remote holds is read forgivingly: unknown keys, a language we
// lack and bad words are passed over, and damaged JSON leaves the
// defaults.
func TestRemoteOddData(t *testing.T) {
	f := &fakeRemote{data: []byte(`{"spelling":false,"language":"tlh","future":1,"words":["ok","two words","",null,"fine"]}`)}
	useRemote(t, f)
	CurrentSettings()
	Wait()
	want := DefaultSettings()
	want.Spelling = false
	if got := CurrentSettings(); got != want {
		t.Errorf("settings %+v, want %+v", got, want)
	}
	if got := UserDictionary().Words(); !reflect.DeepEqual(got, []string{"fine", "ok"}) {
		t.Errorf("words %v", got)
	}

	for _, bad := range []string{`[1,2]`, `{"words":"x"}`, `not json`, ``} {
		f.mu.Lock()
		f.data = []byte(bad)
		f.mu.Unlock()
		Reload()
		CurrentSettings()
		Wait()
		if got := CurrentSettings(); got != DefaultSettings() {
			t.Errorf("after %q: %+v", bad, got)
		}
	}
}

// A change made before the stored settings arrive is kept, and the
// stored words join the ones just added: the next save loses neither.
func TestRemoteLateFetch(t *testing.T) {
	f := &fakeRemote{data: []byte(`{"spelling":true,"language":"en-GB","words":["stored"]}`), gate: make(chan struct{})}
	useRemote(t, f)
	CurrentSettings() // starts the fetch, which waits
	s := DefaultSettings()
	s.IgnoreUpper = false
	ApplySettings(s)
	UserDictionary().Add("typed")
	Changed()
	close(f.gate)
	Wait()
	if got := CurrentSettings(); got != s {
		t.Errorf("the fetch replaced the user's change: %+v", got)
	}
	if got := UserDictionary().Words(); !reflect.DeepEqual(got, []string{"stored", "typed"}) {
		t.Errorf("words %v", got)
	}
	if err := SaveSettings(); err != nil {
		t.Fatal(err)
	}
	want := `{"spelling":true,"language":"en-US","ignoreUpper":false,"ignoreDigits":true,"ignoreAddresses":true,"words":["stored","typed"]}`
	if got := f.get(); got != want {
		t.Errorf("stored %s\n  want %s", got, want)
	}
}

// A remote that can't be reached: the defaults, the word kept for the
// page, and the error reported.
func TestRemoteDown(t *testing.T) {
	f := &fakeRemote{fail: errors.New("offline")}
	useRemote(t, f)
	CurrentSettings()
	Wait()
	if got := CurrentSettings(); got != DefaultSettings() {
		t.Errorf("settings %+v", got)
	}
	if err := AddToDictionary("frobni"); err == nil {
		t.Error("no error from a save that failed")
	}
	if c, _ := Shared(); len(c.Check("frobni")) != 0 {
		t.Error("the word was not kept for the page")
	}
	if err := SetSettings(DefaultSettings()); err == nil {
		t.Error("no error from a save that failed")
	}
}
