// The user's own dictionary: words added with "Add to Dictionary", kept
// in a text file with one word per line.
package spell

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"officelite/common/atomicfile"
	"officelite/common/limits"
)

// UserDict is a set of words backed by a file. Its methods are safe for
// concurrent use by several windows.
type UserDict struct {
	mu    sync.RWMutex
	path  string // "" keeps the words in memory only
	words map[string]struct{}
	// saveMu orders the writes of the file, which are made without mu
	// so that checking never waits for the disk.
	saveMu sync.Mutex
}

// LoadUserDict reads the user dictionary at path. A missing file is an
// empty dictionary; an empty path gives one that is never saved (the
// browser build, which has no config directory, and tests).
func LoadUserDict(path string) (*UserDict, error) {
	u := &UserDict{path: path, words: map[string]struct{}{}}
	if path == "" {
		return u, nil
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return u, nil
	}
	if err != nil {
		return u, err
	}
	if info.Size() > limits.ProofUserDictMaxBytes {
		return u, errors.New("spell: user dictionary is too large")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return u, err
	}
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		if w := normalUserWord(line); validUserWord(w) {
			u.words[w] = struct{}{}
		}
	}
	return u, nil
}

// normalUserWord is how a word is stored: without the space around it,
// and with a plain apostrophe, as Speller.Correct looks words up.
func normalUserWord(w string) string {
	return strings.ReplaceAll(strings.TrimSpace(w), "’", "'")
}

// validUserWord reports whether w may be stored: one word, valid UTF-8,
// of a sensible length.
func validUserWord(w string) bool {
	return w != "" && utf8.ValidString(w) && !strings.ContainsAny(w, " \t\r\n") &&
		utf8.RuneCountInString(w) <= limits.ProofMaxWordLen
}

// Has reports whether w, spelled exactly so, is in the dictionary.
func (u *UserDict) Has(w string) bool {
	w = strings.ReplaceAll(w, "’", "'")
	u.mu.RLock()
	defer u.mu.RUnlock()
	_, ok := u.words[w]
	return ok
}

// Words returns the words in order.
func (u *UserDict) Words() []string {
	u.mu.RLock()
	defer u.mu.RUnlock()
	list := make([]string, 0, len(u.words))
	for w := range u.words {
		list = append(list, w)
	}
	slices.Sort(list)
	return list
}

// Add adds a word and saves the file. A word added in lower case is then
// correct with any capitals; one added with capitals (a name) only as
// written or in all capitals, as for the built-in dictionary.
func (u *UserDict) Add(w string) error {
	w = normalUserWord(w)
	if !validUserWord(w) {
		return errors.New("spell: not a word that can be added")
	}
	u.mu.Lock()
	if _, ok := u.words[w]; ok {
		u.mu.Unlock()
		return nil
	}
	if len(u.words) >= limits.ProofUserDictMaxWords {
		u.mu.Unlock()
		return errors.New("spell: the user dictionary is full")
	}
	u.words[w] = struct{}{}
	u.mu.Unlock()
	return u.save()
}

// SetWords replaces the words by a list read from elsewhere (the web
// server, in the browser), leaving out any that could not be added. It
// does not save.
func (u *UserDict) SetWords(words []string) {
	set := make(map[string]struct{}, len(words))
	for _, w := range words {
		if w = normalUserWord(w); validUserWord(w) && len(set) < limits.ProofUserDictMaxWords {
			set[w] = struct{}{}
		}
	}
	u.mu.Lock()
	u.words = set
	u.mu.Unlock()
}

// Remove removes a word and saves the file.
func (u *UserDict) Remove(w string) error {
	w = normalUserWord(w)
	u.mu.Lock()
	if _, ok := u.words[w]; !ok {
		u.mu.Unlock()
		return nil
	}
	delete(u.words, w)
	u.mu.Unlock()
	return u.save()
}

// save writes the file whole, with the words as they are when its turn
// comes: of two saves at once, the later one writes both changes.
func (u *UserDict) save() error {
	if u.path == "" {
		return nil
	}
	u.saveMu.Lock()
	defer u.saveMu.Unlock()
	return atomicfile.WriteFile(u.path, []byte(strings.Join(u.Words(), "\n")+"\n"), 0o600)
}
