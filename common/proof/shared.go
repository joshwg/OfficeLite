// The proofing settings and the one Checker that every window of the
// process shares: whether spelling is checked, in which language, what is
// left alone, the user's dictionary and the words ignored for now. The
// settings are kept in settings.json next to AutoRecover's and AutoSave's
// (keys proofSpelling, proofLanguage, proofIgnoreUpper, proofIgnoreDigits,
// proofIgnoreAddresses, proofGrammar, proofRulesOff), and the user's
// dictionary in dictionary.txt in
// the same directory. The browser build has neither file and keeps both
// on the web server (remote.go).

package proof

import (
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"officelite/common/autorecover"
	"officelite/common/proof/grammar"
	"officelite/common/proof/spell"
)

// Settings are the user's proofing settings.
type Settings struct {
	Spelling bool // mark misspelled words as they are typed
	Options       // Grammar, in here, does the same for the grammar rules
	Predict  bool // offer the words likely to come next as they are typed (predict.go)
}

// DefaultSettings are the settings of a new installation.
func DefaultSettings() Settings {
	return Settings{Spelling: true, Options: DefaultOptions(), Predict: true}
}

// UserDictPath is the file of the user's own words: dictionary.txt next
// to settings.json, or "" where there is no settings file (the browser),
// which keeps the words until the page is closed. Tests point it
// elsewhere, through autorecover.SettingsPath.
var UserDictPath = func() string {
	path := autorecover.SettingsPath()
	if path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(path), "dictionary.txt")
}

var shared struct {
	sync.Mutex
	loaded   bool
	settings Settings
	user     *spell.UserDict
	checker  *Checker // nil until wanted, or while spelling is off
	// For Predict: the model's words that are right in the language,
	// and the gen they were worked out at; nil until wanted.
	allowed    []bool
	allowedGen int
	ignored    []string // IgnoreAll words, given to each new Checker
	// With a remote (remote.go): what it had at the last sync, the last
	// sync's error, and a count Reload raises so that a sync begun before
	// it is dropped.
	base      base
	remoteErr error
	epoch     int
	// gen grows whenever what Check would answer may have changed.
	gen int
}

// load reads the settings and the user dictionary once. The caller holds
// the lock.
func load() {
	if shared.loaded {
		return
	}
	shared.loaded = true
	s := DefaultSettings()
	flag := func(key string, to *bool) {
		if v, ok := autorecover.Setting(key).(bool); ok {
			*to = v
		}
	}
	flag("proofSpelling", &s.Spelling)
	flag("proofIgnoreUpper", &s.IgnoreUpper)
	flag("proofIgnoreDigits", &s.IgnoreDigits)
	flag("proofIgnoreAddresses", &s.IgnoreLiterals)
	flag("proofGrammar", &s.Grammar)
	flag("proofPredict", &s.Predict)
	// Someone who turned spelling off before grammar checking existed
	// wanted no underlines: grammar stays off for them until they turn
	// it on.
	if _, chosen := autorecover.Setting("proofGrammar").(bool); !chosen && !s.Spelling {
		s.Grammar = false
	}
	if v, ok := autorecover.Setting("proofRulesOff").(string); ok {
		s.RulesOff = cleanRules(v)
	}
	if v, ok := autorecover.Setting("proofLanguage").(string); ok {
		for _, l := range Langs {
			if string(l.Lang) == v {
				s.Lang = l.Lang
			}
		}
	}
	shared.settings = s
	// A dictionary file that can't be read leaves an empty dictionary
	// that is not saved over it.
	user, err := spell.LoadUserDict(UserDictPath())
	if err != nil {
		user, _ = spell.LoadUserDict("")
	}
	shared.user = user
	if store != nil {
		// They arrive a moment later; until then the defaults apply.
		Async(firstSync)
	}
}

// CurrentSettings returns the settings, read from the settings file once
// per process.
func CurrentSettings() Settings {
	shared.Lock()
	defer shared.Unlock()
	load()
	return shared.settings
}

// SetSettings changes the settings for every window of this process and
// saves them for later ones: ApplySettings, then SaveSettings.
func SetSettings(s Settings) error {
	ApplySettings(s)
	return SaveSettings()
}

// ApplySettings changes the settings for every window of this process,
// at once and without saving them.
func ApplySettings(s Settings) {
	shared.Lock()
	defer shared.Unlock()
	load()
	shared.settings = s
	shared.checker = nil
	shared.allowed = nil
	shared.gen++
}

// saveMu orders the saves: of two at once, the later one writes what is
// in memory then, so the file never ends up behind it.
var saveMu sync.Mutex

// SaveSettings writes the settings to the settings file, keeping its
// other keys. A window calls it through Async after ApplySettings, so
// that it never waits for the disk.
func SaveSettings() error {
	if store != nil {
		return syncRemote()
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	s := CurrentSettings()
	return autorecover.SaveSettings(map[string]any{
		"proofSpelling":        s.Spelling,
		"proofLanguage":        string(s.Lang),
		"proofIgnoreUpper":     s.IgnoreUpper,
		"proofIgnoreDigits":    s.IgnoreDigits,
		"proofIgnoreAddresses": s.IgnoreLiterals,
		"proofGrammar":         s.Grammar,
		"proofRulesOff":        s.RulesOff,
		"proofPredict":         s.Predict,
	})
}

// cleanRules is a list of rule names with commas between, as stored in
// Options.RulesOff: each name once, the rules in their order and then,
// in the order of the alphabet, any name that is no rule here. Those are
// kept because another version of OfficeLite may know them, and would
// find its rule turned on again if this one dropped the name.
func cleanRules(list string) string {
	given := strings.Split(list, ",")
	var names []string
	for _, r := range grammar.Rules() {
		if slices.Contains(given, r.Name) {
			names = append(names, r.Name)
		}
	}
	var unknown []string
	for _, n := range given {
		if n = strings.TrimSpace(n); n != "" && !slices.Contains(names, n) && !slices.Contains(unknown, n) {
			unknown = append(unknown, n)
		}
	}
	slices.Sort(unknown)
	return strings.Join(append(names, unknown...), ",")
}

// RuleOff reports whether the grammar rule named name is turned off.
func RuleOff(name string) bool {
	return name != "" && slices.Contains(strings.Split(CurrentSettings().RulesOff, ","), name)
}

// SetRuleOff turns one grammar rule off or on for every window, without
// saving (see ApplySettings).
func SetRuleOff(name string, off bool) {
	s := CurrentSettings()
	names := strings.Split(s.RulesOff, ",")
	names = slices.DeleteFunc(names, func(n string) bool { return n == name })
	if off {
		names = append(names, name)
	}
	s.RulesOff = cleanRules(strings.Join(names, ","))
	ApplySettings(s)
}

// background counts the goroutines started by Async.
var background sync.WaitGroup

// Async runs f, which saves something (SaveSettings, AddToDictionary), on
// a goroutine of its own. Wait waits for them.
func Async(f func()) {
	background.Add(1)
	go func() {
		defer background.Done()
		f()
	}()
}

// Wait returns when everything started with Async has finished: for
// tests, which must not leave a save running when they move the settings
// file back.
func Wait() { background.Wait() }

// Shared returns the Checker for the current settings, or nil while
// spelling and grammar are both off, and a number that changes whenever earlier answers
// may be out of date (a setting, the user dictionary or the ignored
// words changed): a window keeps what Check returned until then.
func Shared() (c *Checker, gen int) {
	shared.Lock()
	defer shared.Unlock()
	load()
	if !shared.settings.Spelling && !shared.settings.Grammar {
		return nil, shared.gen
	}
	if shared.checker == nil {
		opts := shared.settings.Options
		opts.NoSpelling = !shared.settings.Spelling
		c, err := NewChecker(opts, shared.user)
		if err != nil {
			return nil, shared.gen
		}
		for _, w := range shared.ignored {
			c.IgnoreAll(w)
		}
		shared.checker = c
	}
	return shared.checker, shared.gen
}

// IgnoreAllShared makes the shared Checker pass a word, in every window,
// until the program exits.
func IgnoreAllShared(word string) {
	shared.Lock()
	defer shared.Unlock()
	shared.ignored = append(shared.ignored, word)
	if shared.checker != nil {
		shared.checker.IgnoreAll(word)
	}
	shared.gen++
}

// AddToDictionary adds a word to the user's dictionary and saves it. The
// word is correct, in every window, from the moment it returns; it writes
// the dictionary file, so a window calls it through Async.
func AddToDictionary(word string) error {
	err := UserDictionary().Add(word) // in memory even if the save fails
	Changed()
	if err == nil && store != nil {
		return syncRemote()
	}
	return err
}

// RemoveFromDictionary removes a word from the user's dictionary and
// saves it; like AddToDictionary, call it through Async.
func RemoveFromDictionary(word string) error {
	err := UserDictionary().Remove(word)
	Changed()
	if err == nil && store != nil {
		return syncRemote()
	}
	return err
}

// UserDictionary returns the user's dictionary. After changing it
// directly, call Changed.
func UserDictionary() *spell.UserDict {
	shared.Lock()
	defer shared.Unlock()
	load()
	return shared.user
}

// DictionaryPlace says where added words are kept, to finish the sentence
// "Words you add are kept ...".
func DictionaryPlace() string {
	shared.Lock()
	failed := shared.remoteErr
	shared.Unlock()
	switch path := UserDictPath(); {
	case store != nil && failed != nil:
		return "on the server, for your account; the last save did not get through and will be tried again (" + failed.Error() + ")"
	case store != nil:
		return "on the server, for your account"
	case path != "":
		return "in " + path
	}
	return "until OfficeLite is closed"
}

// Changed tells the windows that the user's dictionary was changed.
func Changed() {
	shared.Lock()
	shared.gen++
	shared.Unlock()
}

// Reload forgets the settings, the user dictionary and the ignored words,
// so that they are read again: for tests that point the settings file
// elsewhere.
func Reload() {
	shared.Lock()
	defer shared.Unlock()
	shared.loaded, shared.checker, shared.allowed, shared.user, shared.ignored = false, nil, nil, nil, nil
	shared.base, shared.remoteErr = base{}, nil
	shared.epoch++
	shared.gen++
}
