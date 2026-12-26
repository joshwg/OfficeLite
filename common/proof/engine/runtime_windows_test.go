package engine

import "testing"

// TestCheckRuntime reads this machine's runtime: an error here is either
// a runtime too old for llama.cpp (the message says so) or a broken read.
func TestCheckRuntime(t *testing.T) {
	if err := checkRuntime(); err != nil {
		t.Fatal(err)
	}
}
