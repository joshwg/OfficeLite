package proof

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"officelite/common/autorecover"
	"officelite/common/limits"
)

// fakeRemote is the web server's copy, in memory. gate, when set, holds
// load back until it is closed, as a slow network would.
type fakeRemote struct {
	mu                 sync.Mutex
	data               []byte
	loads, saves       int
	failLoad, failSave error
	gate               chan struct{}
}

func (f *fakeRemote) load() ([]byte, error) {
	if f.gate != nil {
		<-f.gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loads++
	return f.data, f.failLoad
}

func (f *fakeRemote) save(data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failSave != nil {
		return f.failSave
	}
	f.data, f.saves = data, f.saves+1
	return nil
}

// get is what the server holds; put is another page, or another
// computer, storing something there.
func (f *fakeRemote) get() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return string(f.data)
}

func (f *fakeRemote) put(s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data = []byte(s)
}

func (f *fakeRemote) fail(load, save error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failLoad, f.failSave = load, save
}

// words is the server's word list.
func (f *fakeRemote) words(t *testing.T) []string {
	t.Helper()
	var v struct{ Words []string }
	if err := json.Unmarshal([]byte(f.get()), &v); err != nil {
		t.Fatalf("server holds %q: %v", f.get(), err)
	}
	return v.Words
}

// useRemote makes f the store, with no settings file, as in the browser.
func useRemote(t *testing.T, f *fakeRemote) {
	t.Helper()
	oldPath, oldStore, oldRetries := autorecover.SettingsPath, store, firstSyncRetries
	autorecover.SettingsPath = func() string { return "" }
	store, firstSyncRetries = f, nil
	Reload()
	t.Cleanup(func() {
		Wait()
		autorecover.SettingsPath, store, firstSyncRetries = oldPath, oldStore, oldRetries
		Reload()
	})
}

// start opens the page: the first use, and the sync it begins.
func start() {
	CurrentSettings()
	Wait()
}

const storedGB = `{"spelling":false,"language":"en-GB","ignoreUpper":false,"words":["alpha","beta"]}`

// TestRemote checks the plain course: nothing stored gives the defaults,
// changes are stored, and a new page reads them back.
func TestRemote(t *testing.T) {
	f := &fakeRemote{}
	useRemote(t, f)
	start()
	if got := CurrentSettings(); got != DefaultSettings() {
		t.Fatalf("settings = %+v", got)
	}
	if f.saves != 0 {
		t.Errorf("%d saves with nothing changed", f.saves)
	}
	s := DefaultSettings()
	s.Lang, s.IgnoreDigits = EnglishGBOxford, false
	if err := SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := AddToDictionary("frobni"); err != nil {
		t.Fatal(err)
	}
	if err := AddToDictionary("O’Zorb <b>"[:8]); err != nil {
		t.Fatal(err)
	}
	// Only what was changed is written, and not escaped.
	want := `{"ignoreDigits":false,"language":"en-GB-oxendict","words":["O'Zorb","frobni"]}`
	if got := f.get(); got != want {
		t.Errorf("stored %s\n  want %s", got, want)
	}

	gen := func() int { _, g := Shared(); return g }
	Reload()
	before := gen()
	Wait()
	if got := CurrentSettings(); got != s {
		t.Errorf("a new page has %+v, want %+v", got, s)
	}
	c, after := Shared()
	if after == before || len(c.Check("frobni O'Zorb colour organize")) != 0 {
		t.Errorf("after the first sync: generation %d to %d, marks %v", before, after, flagged(c, "frobni O'Zorb colour organize"))
	}
	if err := RemoveFromDictionary("frobni"); err != nil {
		t.Fatal(err)
	}
	if got := f.words(t); !reflect.DeepEqual(got, []string{"O'Zorb"}) {
		t.Errorf("after a removal the server has %v", got)
	}
}

// A page that could not read the server never writes over it: what was
// changed waits, and goes out merged once the server answers.
func TestRemoteLoadFails(t *testing.T) {
	f := &fakeRemote{data: []byte(storedGB), failLoad: errors.New("offline")}
	useRemote(t, f)
	start()
	if err := AddToDictionary("gamma"); err == nil {
		t.Error("no error from a sync that could not read")
	}
	s := CurrentSettings()
	s.IgnoreDigits = false
	if err := SetSettings(s); err == nil {
		t.Error("no error from a sync that could not read")
	}
	if got := f.get(); got != storedGB || f.saves != 0 {
		t.Fatalf("the server was written: %s", got)
	}
	if !strings.Contains(DictionaryPlace(), "offline") {
		t.Errorf("the failure is not shown: %q", DictionaryPlace())
	}
	if c, _ := Shared(); len(c.Check("gamma")) != 0 {
		t.Error("the word was not kept for the page")
	}

	// The network is back: the next change takes the waiting ones along.
	f.fail(nil, nil)
	if err := AddToDictionary("delta"); err != nil {
		t.Fatal(err)
	}
	// Spelling was off on the server and grammar never chosen: off too.
	want := Settings{Spelling: false, Options: Options{Lang: EnglishGB, IgnoreUpper: false, IgnoreDigits: false, IgnoreLiterals: true}, Predict: true}
	if got := CurrentSettings(); got != want {
		t.Errorf("settings %+v, want %+v", got, want)
	}
	if got := f.words(t); !reflect.DeepEqual(got, []string{"alpha", "beta", "delta", "gamma"}) {
		t.Errorf("server words %v", got)
	}
	if !strings.Contains(f.get(), `"spelling":false`) || !strings.Contains(f.get(), `"language":"en-GB"`) || !strings.Contains(f.get(), `"ignoreDigits":false`) {
		t.Errorf("server settings: %s", f.get())
	}
	if strings.Contains(DictionaryPlace(), "offline") {
		t.Errorf("the failure is still shown: %q", DictionaryPlace())
	}
}

// A save that fails changes nothing on the server and is tried again
// with the next change.
func TestRemoteSaveFails(t *testing.T) {
	f := &fakeRemote{data: []byte(storedGB)}
	useRemote(t, f)
	start()
	f.fail(nil, errors.New("401 logged out"))
	if err := AddToDictionary("gamma"); err == nil {
		t.Error("no error from a save that failed")
	}
	if got := f.get(); got != storedGB {
		t.Fatalf("server: %s", got)
	}
	f.fail(nil, nil)
	if err := AddToDictionary("delta"); err != nil {
		t.Fatal(err)
	}
	if got := f.words(t); !reflect.DeepEqual(got, []string{"alpha", "beta", "delta", "gamma"}) {
		t.Errorf("server words %v", got)
	}
}

// Changes made before the first sync has come back (a slow network) are
// merged with what the server has: the one setting changed goes over the
// server's, its other settings and its words stay.
func TestRemoteChangeBeforeFirstSync(t *testing.T) {
	for name, change := range map[string]func(){
		"setting": func() {
			s := CurrentSettings() // the defaults: the server's are not here yet
			s.IgnoreDigits = false
			ApplySettings(s)
			Async(func() { SaveSettings() })
		},
		"word": func() { Async(func() { AddToDictionary("gamma") }) },
	} {
		f := &fakeRemote{data: []byte(storedGB), gate: make(chan struct{})}
		useRemote(t, f)
		CurrentSettings() // starts the first sync, which waits
		change()
		close(f.gate)
		Wait()
		got := CurrentSettings()
		if got.Spelling || got.Lang != EnglishGB || got.IgnoreUpper {
			t.Errorf("%s: the server's settings were lost: %+v", name, got)
		}
		words := f.words(t)
		if !strings.Contains(strings.Join(words, " "), "alpha beta") || !strings.Contains(f.get(), `"language":"en-GB"`) || !strings.Contains(f.get(), `"spelling":false`) {
			t.Errorf("%s: server holds %s", name, f.get())
		}
		switch name {
		case "setting":
			if got.IgnoreDigits || !strings.Contains(f.get(), `"ignoreDigits":false`) {
				t.Errorf("setting: the change was lost: %+v, %s", got, f.get())
			}
		case "word":
			if !reflect.DeepEqual(words, []string{"alpha", "beta", "gamma"}) || !UserDictionary().Has("alpha") {
				t.Errorf("word: server %v, here %v", words, UserDictionary().Words())
			}
		}
	}
}

// Two pages: what another page stored since this one's last sync is kept
// when this one saves, and this page takes it up.
func TestRemoteTwoPages(t *testing.T) {
	f := &fakeRemote{data: []byte(storedGB)}
	useRemote(t, f)
	start()
	// The other page adds a word, removes one, and changes a setting.
	f.put(`{"spelling":true,"language":"en-GB","ignoreUpper":false,"words":["alpha","frobni"]}`)
	s := CurrentSettings()
	s.IgnoreDigits = false
	if err := SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := AddToDictionary("mine"); err != nil {
		t.Fatal(err)
	}
	if got := f.words(t); !reflect.DeepEqual(got, []string{"alpha", "frobni", "mine"}) {
		t.Errorf("server words %v", got)
	}
	got := CurrentSettings()
	if !got.Spelling || got.IgnoreDigits || got.Lang != EnglishGB {
		t.Errorf("settings %+v", got)
	}
	if got := UserDictionary().Words(); !reflect.DeepEqual(got, []string{"alpha", "frobni", "mine"}) {
		t.Errorf("words here %v", got)
	}
}

// What a newer version stored and this one does not know stays on the
// server: other keys, a language it lacks, words it could not hold.
func TestRemoteKeepsUnknown(t *testing.T) {
	f := &fakeRemote{data: []byte(`{"spelling":false,"language":"tlh","future":{"a":1},"words":["ok","two words","fine"]}`)}
	useRemote(t, f)
	start()
	want := DefaultSettings()
	want.Spelling, want.Grammar = false, false
	if got := CurrentSettings(); got != want {
		t.Errorf("settings %+v, want %+v", got, want)
	}
	if got := UserDictionary().Words(); !reflect.DeepEqual(got, []string{"fine", "ok"}) {
		t.Errorf("words %v", got)
	}
	if err := AddToDictionary("more"); err != nil {
		t.Fatal(err)
	}
	if err := RemoveFromDictionary("ok"); err != nil {
		t.Fatal(err)
	}
	got := f.get()
	for _, part := range []string{`"future":{"a":1}`, `"language":"tlh"`, `"spelling":false`} {
		if !strings.Contains(got, part) {
			t.Errorf("server lost %s: %s", part, got)
		}
	}
	if words := f.words(t); !reflect.DeepEqual(words, []string{"fine", "more", "two words"}) {
		t.Errorf("server words %v", words)
	}

	// Damaged data is no data, and is replaced by the first change.
	for _, bad := range []string{`[1,2]`, `{"words":"x"}`, `not json`, ``} {
		f.put(bad)
		Reload()
		start()
		if got := CurrentSettings(); got != DefaultSettings() {
			t.Errorf("after %q: %+v", bad, got)
		}
	}
}

// A dictionary too long for the server is refused here, with an error,
// and nothing is sent.
func TestRemoteTooLong(t *testing.T) {
	f := &fakeRemote{}
	useRemote(t, f)
	start()
	long := make([]string, 0, limits.ProofUserDictMaxWords)
	for i := 0; i < limits.ProofUserDictMaxWords-1; i++ {
		long = append(long, strings.Repeat("w", 36)+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676%26))+string(rune('a'+i/17576%26)))
	}
	UserDictionary().SetWords(long)
	if err := AddToDictionary("one-more"); err == nil || f.saves != 0 {
		t.Errorf("a dictionary of %d long words: error %v, %d saves", len(long)+1, err, f.saves)
	}
}

// Reload while a sync is on its way (tests do this) drops the sync.
func TestRemoteReloadDuringSync(t *testing.T) {
	f := &fakeRemote{data: []byte(storedGB), gate: make(chan struct{})}
	useRemote(t, f)
	CurrentSettings()
	Reload()
	close(f.gate)
	Wait()
	time.Sleep(time.Millisecond)
	f.gate = nil
	start()
	if got := CurrentSettings(); got.Lang != EnglishGB {
		t.Errorf("after Reload: %+v", got)
	}
}

// The grammar switch and the rules turned off are settings like the
// others: stored when changed, read back, and merged by field.
func TestRemoteGrammar(t *testing.T) {
	f := &fakeRemote{data: []byte(`{"grammar":false,"rulesOff":"a-an,no-such-rule,then-than"}`)}
	useRemote(t, f)
	start()
	// A name that is no rule here is kept: another version may know it.
	if got := CurrentSettings(); got.Grammar || got.RulesOff != "then-than,a-an,no-such-rule" {
		t.Fatalf("read %+v", got)
	}
	SetRuleOff("a-an", false)
	SetRuleOff("its-its", true)
	if !RuleOff("its-its") || RuleOff("a-an") || !RuleOff("then-than") {
		t.Errorf("rules off: %q", CurrentSettings().RulesOff)
	}
	if err := SaveSettings(); err != nil {
		t.Fatal(err)
	}
	if got := f.get(); got != `{"grammar":false,"rulesOff":"its-its,then-than,no-such-rule"}` {
		t.Errorf("stored %s", got)
	}
	s := CurrentSettings()
	s.Grammar = true
	if err := SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if got := f.get(); got != `{"grammar":true,"rulesOff":"its-its,then-than,no-such-rule"}` {
		t.Errorf("stored %s", got)
	}

	// Two pages: the rule another page turned off since this one's last
	// sync stays off when this one turns another off, and a rule the
	// other page turned back on stays on.
	f.put(`{"grammar":true,"rulesOff":"a-an,then-than"}`) // the other page: a-an off, its-its and no-such-rule on again
	SetRuleOff("to-too", true)
	if err := SaveSettings(); err != nil {
		t.Fatal(err)
	}
	if got := f.get(); got != `{"grammar":true,"rulesOff":"then-than,to-too,a-an"}` {
		t.Errorf("after both pages: %s", got)
	}
	if !RuleOff("a-an") || !RuleOff("to-too") || RuleOff("its-its") || RuleOff("") {
		t.Errorf("rules off here: %q", CurrentSettings().RulesOff)
	}
}

// Whoever turned spelling off before grammar checking existed gets no
// grammar marks either, until they turn grammar on.
func TestRemoteSpellingOffBeforeGrammar(t *testing.T) {
	f := &fakeRemote{data: []byte(`{"spelling":false}`)}
	useRemote(t, f)
	start()
	if got := CurrentSettings(); got.Spelling || got.Grammar {
		t.Errorf("settings %+v", got)
	}
	if c, _ := Shared(); c != nil {
		t.Error("a checker for someone who turned checking off")
	}
}

// The predictions switch is a setting like the others: read from the
// server, written when changed here, and left alone when not.
func TestRemotePredict(t *testing.T) {
	f := &fakeRemote{data: []byte(`{"predict":false,"words":["alpha"]}`)}
	useRemote(t, f)
	CurrentSettings()
	Wait()
	if CurrentSettings().Predict {
		t.Fatal("the server's predict:false was not taken")
	}
	// Another setting changed here leaves the server's switch as it is.
	s := CurrentSettings()
	s.IgnoreUpper = !s.IgnoreUpper
	if err := SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if got := f.get(); !strings.Contains(got, `"predict":false`) {
		t.Errorf("after another change the server has %s", got)
	}
	s.Predict = true
	if err := SetSettings(s); err != nil {
		t.Fatal(err)
	}
	if got := f.get(); !strings.Contains(got, `"predict":true`) {
		t.Errorf("after turning predictions on the server has %s", got)
	}
}
