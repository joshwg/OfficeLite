// Tests of officeweb's start-up checks (the data folder kept apart from
// the client folder the server sends files from) and of the password
// prompt.

package main

import (
	"errors"
	"io"
	"path/filepath"
	"testing"
)

// TestApart checks that a data folder inside, holding or equal to the
// client folder is refused, and that side-by-side folders (even with
// names sharing a prefix) are fine.
func TestApart(t *testing.T) {
	root := t.TempDir()
	client := filepath.Join(root, "client")
	for _, data := range []string{filepath.Join(root, "data"), filepath.Join(root, "client-data")} {
		if err := apart(data, client); err != nil {
			t.Errorf("apart(%s): %v", data, err)
		}
	}
	for _, data := range []string{client, filepath.Join(client, "data"), root} {
		if apart(data, client) == nil {
			t.Errorf("apart(%s) accepted", data)
		}
	}
}

// TestAskNewPassword checks one round of the password prompt: a short
// password and a mismatch are refused (so the terminal asks again), a good
// pair is returned, and running out of input is a read error, which ends
// the asking.
func TestAskNewPassword(t *testing.T) {
	answers := func(lines ...string) func(string) (string, error) {
		return func(string) (string, error) {
			if len(lines) == 0 {
				return "", io.EOF
			}
			line := lines[0]
			lines = lines[1:]
			return line, nil
		}
	}
	good := "correct horse battery"
	for _, c := range []struct {
		name    string
		lines   []string
		ok, eof bool
	}{
		{"short", []string{"short"}, false, false},
		{"mismatch", []string{good, good + "!"}, false, false},
		{"good", []string{good, good}, true, false},
		{"no input", nil, false, true},
		{"no repeat", []string{good}, false, true},
	} {
		pw, err := askNewPassword(answers(c.lines...))
		if c.ok != (err == nil) || (c.ok && pw != good) {
			t.Errorf("%s: got %q, %v", c.name, pw, err)
		}
		if c.eof != errors.Is(err, errRead) {
			t.Errorf("%s: read error = %v, want %v", c.name, errors.Is(err, errRead), c.eof)
		}
	}
}
