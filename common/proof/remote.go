// Where the settings and the user's dictionary are kept when there is no
// settings file: the browser build keeps them on the web server, per
// user (remote_js.go), as one JSON object.
//
// Several pages may be open for one user, and the network may fail, so a
// page never writes what it has over what the server has. Every exchange
// is a sync: read the server's copy, merge into it what was changed here
// since the last sync (the settings changed, the words added and the
// words removed), write the result back if it differs, and take it as
// this page's own. A sync that cannot read writes nothing, and what was
// changed here waits for the next one. Keys of the object this version
// does not know are kept as they are.

package proof

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"officelite/common/limits"
)

// remote is a place for the settings and dictionary words that is slow
// to reach. Its calls wait on the network, so they are made on goroutines
// of their own and the windows never wait.
type remote interface {
	load() ([]byte, error) // nil when nothing is stored yet
	save([]byte) error
}

// store is the remote in use, or nil: set once at start by the browser
// build, and by tests.
var store = defaultRemote()

// firstSyncRetries are the waits before the first sync is tried again
// when it fails (the page opened while the network was away). Tests
// shorten them.
var firstSyncRetries = []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second}

// The object's keys.
const (
	keySpelling  = "spelling"
	keyLanguage  = "language"
	keyUpper     = "ignoreUpper"
	keyDigits    = "ignoreDigits"
	keyAddresses = "ignoreAddresses"
	keyGrammar   = "grammar"
	keyRulesOff  = "rulesOff"
	keyPredict   = "predict"
	keyWords     = "words"
)

// base is what the server had at the last sync: the starting point for
// telling what was changed here since.
type base struct {
	settings Settings
	words    map[string]struct{}
}

// decodeStored reads the object's settings over s (a missing key, or a
// language this version lacks, leaves s's) and its words.
func decodeStored(obj map[string]json.RawMessage, s Settings) (Settings, []string) {
	flag := func(key string, to *bool) {
		var v bool
		if json.Unmarshal(obj[key], &v) == nil && obj[key] != nil {
			*to = v
		}
	}
	flag(keySpelling, &s.Spelling)
	flag(keyUpper, &s.IgnoreUpper)
	flag(keyDigits, &s.IgnoreDigits)
	flag(keyAddresses, &s.IgnoreLiterals)
	flag(keyGrammar, &s.Grammar)
	if obj[keyGrammar] == nil && !s.Spelling {
		s.Grammar = false // spelling was turned off before grammar existed: see load
	}
	flag(keyPredict, &s.Predict)
	var off string
	if json.Unmarshal(obj[keyRulesOff], &off) == nil && obj[keyRulesOff] != nil {
		s.RulesOff = cleanRules(off)
	}
	var lang string
	if json.Unmarshal(obj[keyLanguage], &lang) == nil {
		for _, l := range Langs {
			if string(l.Lang) == lang {
				s.Lang = l.Lang
			}
		}
	}
	var words []string
	json.Unmarshal(obj[keyWords], &words) // a damaged list is no words
	return s, words
}

// encode is v as JSON without the escaping of <, > and &, which a word
// list has no use for.
func encode(v any) json.RawMessage {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(v)
	return bytes.TrimRight(b.Bytes(), "\n")
}

// syncRemote does one sync (see the top of the file). It reports an
// error when the server could not be read or written, or when the
// dictionary has grown past what it takes; what was changed here is then
// still in effect for this page and goes out with the next sync.
func syncRemote() error {
	saveMu.Lock() // one sync at a time
	defer saveMu.Unlock()
	shared.Lock()
	epoch := shared.epoch
	shared.Unlock()

	data, err := store.load()
	if err != nil {
		return remoteFailed(err)
	}
	obj := map[string]json.RawMessage{}
	if len(data) > 0 && json.Unmarshal(data, &obj) != nil {
		// Not an object: nothing in it to keep.
		obj = map[string]json.RawMessage{}
	}

	shared.Lock()
	if shared.epoch != epoch || shared.user == nil {
		shared.Unlock()
		return nil // Reload came between: this sync is no one's
	}
	old := shared.base
	if old.words == nil {
		old = base{settings: DefaultSettings(), words: map[string]struct{}{}}
	}
	local, localWords := shared.settings, shared.user.Words()
	server, serverWords := decodeStored(obj, DefaultSettings())

	// The settings changed here go over the server's; the rest are the
	// server's, in the object as they were.
	merged, dirty := server, false
	set := func(key string, changed bool, to func(), v any) {
		if changed {
			to()
			obj[key] = encode(v)
			dirty = true
		}
	}
	set(keySpelling, local.Spelling != old.settings.Spelling, func() { merged.Spelling = local.Spelling }, local.Spelling)
	set(keyLanguage, local.Lang != old.settings.Lang, func() { merged.Lang = local.Lang }, string(local.Lang))
	set(keyUpper, local.IgnoreUpper != old.settings.IgnoreUpper, func() { merged.IgnoreUpper = local.IgnoreUpper }, local.IgnoreUpper)
	set(keyDigits, local.IgnoreDigits != old.settings.IgnoreDigits, func() { merged.IgnoreDigits = local.IgnoreDigits }, local.IgnoreDigits)
	set(keyAddresses, local.IgnoreLiterals != old.settings.IgnoreLiterals, func() { merged.IgnoreLiterals = local.IgnoreLiterals }, local.IgnoreLiterals)
	set(keyGrammar, local.Grammar != old.settings.Grammar, func() { merged.Grammar = local.Grammar }, local.Grammar)
	set(keyPredict, local.Predict != old.settings.Predict, func() { merged.Predict = local.Predict }, local.Predict)
	// The rules turned off are a set, like the words: the server's, plus
	// those turned off here, less those turned on here.
	if off := mergeRules(server.RulesOff, old.settings.RulesOff, local.RulesOff); off != server.RulesOff {
		merged.RulesOff = off
		obj[keyRulesOff] = encode(off)
		dirty = true
	}

	// The words: the server's, plus those added here, less those removed
	// here.
	words := mergeWords(serverWords, old.words, localWords)
	if !slices.Equal(words, sortedCopy(serverWords)) {
		obj[keyWords] = encode(words)
		dirty = true
	}
	shared.Unlock()

	if dirty {
		out, _ := json.Marshal(obj)
		if len(out) > limits.ProofRemoteMaxBytes {
			return remoteFailed(errors.New("the dictionary is too long to keep on the server"))
		}
		if err := store.save(out); err != nil {
			return remoteFailed(err)
		}
	}

	// Take the result as this page's own, keeping anything changed here
	// while the server was being talked to: that goes out next time.
	shared.Lock()
	defer shared.Unlock()
	if shared.epoch != epoch || shared.user == nil {
		return nil
	}
	now := shared.settings
	keep := func(changed bool, to func()) {
		if changed {
			to()
		}
	}
	final := merged
	keep(now.Spelling != local.Spelling, func() { final.Spelling = now.Spelling })
	keep(now.Lang != local.Lang, func() { final.Lang = now.Lang })
	keep(now.IgnoreUpper != local.IgnoreUpper, func() { final.IgnoreUpper = now.IgnoreUpper })
	keep(now.IgnoreDigits != local.IgnoreDigits, func() { final.IgnoreDigits = now.IgnoreDigits })
	keep(now.IgnoreLiterals != local.IgnoreLiterals, func() { final.IgnoreLiterals = now.IgnoreLiterals })
	keep(now.Grammar != local.Grammar, func() { final.Grammar = now.Grammar })
	keep(now.Predict != local.Predict, func() { final.Predict = now.Predict })
	keep(now.RulesOff != local.RulesOff, func() { final.RulesOff = mergeRules(merged.RulesOff, local.RulesOff, now.RulesOff) })
	was := map[string]struct{}{}
	for _, w := range localWords {
		was[w] = struct{}{}
	}
	nowWords := shared.user.Words()
	// The base is the server's words as this dictionary takes them (it
	// passes over any it could not hold, which stay on the server).
	shared.user.SetWords(words)
	taken := shared.user.Words()
	shared.base = base{settings: merged, words: map[string]struct{}{}}
	for _, w := range taken {
		shared.base.words[w] = struct{}{}
	}
	shared.user.SetWords(mergeWords(taken, was, nowWords))
	shared.settings = final
	shared.checker = nil
	shared.allowed = nil
	shared.remoteErr = nil
	shared.gen++
	return nil
}

// remoteFailed notes a sync's error, for DictionaryPlace to show, and
// returns it.
func remoteFailed(err error) error {
	shared.Lock()
	shared.remoteErr = err
	shared.Unlock()
	return err
}

// mergeWords returns theirs, plus the words of mine that were not in
// was, less the words of was that mine no longer has: sorted, and without
// repeats.
func mergeWords(theirs []string, was map[string]struct{}, mine []string) []string {
	set := map[string]struct{}{}
	for _, w := range theirs {
		set[w] = struct{}{}
	}
	have := map[string]struct{}{}
	for _, w := range mine {
		have[w] = struct{}{}
		if _, ok := was[w]; !ok {
			set[w] = struct{}{}
		}
	}
	for w := range was {
		if _, ok := have[w]; !ok {
			delete(set, w)
		}
	}
	out := make([]string, 0, len(set))
	for w := range set {
		out = append(out, w)
	}
	slices.Sort(out)
	return out
}

// mergeRules is mergeWords for lists of rule names with commas between.
func mergeRules(theirs, was, mine string) string {
	split := func(s string) []string {
		if s == "" {
			return nil
		}
		return strings.Split(s, ",")
	}
	base := map[string]struct{}{}
	for _, n := range split(was) {
		base[n] = struct{}{}
	}
	return cleanRules(strings.Join(mergeWords(split(theirs), base, split(mine)), ","))
}

func sortedCopy(words []string) []string {
	out := slices.Clone(words)
	slices.Sort(out)
	return slices.Compact(out)
}

// firstSync is the sync a page starts with, tried again a few times if
// the server can't be reached.
func firstSync() {
	for _, wait := range append([]time.Duration{0}, firstSyncRetries...) {
		time.Sleep(wait)
		err := syncRemote()
		if err == nil {
			return
		}
		log.Printf("proofing settings: %v", err)
	}
}
