// Where the settings and the user's dictionary are kept when there is no
// settings file: the browser build keeps them on the web server, per
// user (remote_js.go), as one JSON object.

package proof

import (
	"encoding/json"
	"log"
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

// stored is the JSON kept in a remote. Missing keys keep their defaults,
// and unknown ones are dropped.
type stored struct {
	Spelling        *bool    `json:"spelling,omitempty"`
	Language        string   `json:"language,omitempty"`
	IgnoreUpper     *bool    `json:"ignoreUpper,omitempty"`
	IgnoreDigits    *bool    `json:"ignoreDigits,omitempty"`
	IgnoreAddresses *bool    `json:"ignoreAddresses,omitempty"`
	Words           []string `json:"words"`
}

// encodeStored is the JSON for settings and dictionary words.
func encodeStored(s Settings, words []string) []byte {
	if words == nil {
		words = []string{}
	}
	data, _ := json.Marshal(stored{&s.Spelling, string(s.Lang), &s.IgnoreUpper, &s.IgnoreDigits, &s.IgnoreLiterals, words})
	return data
}

// decodeStored reads that JSON over the settings s.
func decodeStored(data []byte, s Settings) (Settings, []string, error) {
	var v stored
	if err := json.Unmarshal(data, &v); err != nil {
		return s, nil, err
	}
	set := func(to *bool, from *bool) {
		if from != nil {
			*to = *from
		}
	}
	set(&s.Spelling, v.Spelling)
	set(&s.IgnoreUpper, v.IgnoreUpper)
	set(&s.IgnoreDigits, v.IgnoreDigits)
	set(&s.IgnoreLiterals, v.IgnoreAddresses)
	for _, l := range Langs {
		if string(l.Lang) == v.Language {
			s.Lang = l.Lang
		}
	}
	return s, v.Words, nil
}

// fetchRemote loads the settings and words from the remote and puts them
// in effect. If the user changed something while they were on their way,
// the user's settings stand and the stored words are added to theirs, so
// that the next save loses none.
func fetchRemote() {
	data, err := store.load()
	if err != nil {
		log.Printf("load the proofing settings: %v", err)
		return
	}
	shared.Lock()
	defer shared.Unlock()
	if data == nil {
		return
	}
	s, words, err := decodeStored(data, shared.settings)
	if err != nil {
		log.Printf("read the proofing settings: %v", err)
		return
	}
	if shared.touched {
		words = append(words, shared.user.Words()...)
	} else {
		shared.settings = s
	}
	shared.user.SetWords(words)
	shared.checker = nil
	shared.gen++
}

// saveRemote stores the settings and words as they are now.
func saveRemote() error {
	shared.Lock()
	data := encodeStored(shared.settings, shared.user.Words())
	shared.Unlock()
	return store.save(data)
}
