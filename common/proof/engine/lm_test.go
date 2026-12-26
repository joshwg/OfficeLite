//go:build !js

package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestLMRepeatable: with the prompt's start cached, the same sentence
// gives the same answer and scores every time, whatever came between
// (a recurrent model restores its saved state, others trim the cache).
//
//	LLM_PACK=spikes/llm/pack/qwen35-08b go test -tags llama ./common/proof/engine -run LM -v
func TestLMRepeatable(t *testing.T) {
	dir := os.Getenv("LLM_PACK")
	if dir == "" {
		t.Skip("LLM_PACK is not set")
	}
	lm, err := LoadLM(filepath.Join(dir, "lib"), filepath.Join(dir, "model.gguf"), 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer lm.Close()
	var p struct {
		Before, After string
		Bos           bool
	}
	b, _ := os.ReadFile(filepath.Join(dir, "prompt.json"))
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	if err := lm.SetPrefix(lm.Tokenize(p.Before, p.Bos, true)); err != nil {
		t.Fatal(err)
	}
	type answer struct {
		out        string
		orig, best float64
	}
	run := func(s string) answer {
		tail := append(lm.Tokenize(" "+s, false, false), lm.Tokenize(p.After, false, true)...)
		out, end, err := lm.Generate(tail, 60)
		if err != nil {
			t.Fatal(err)
		}
		if end < 0 {
			end = lm.EndToken()
		}
		lo, err := lm.LogProb(tail, append(lm.Tokenize(s, false, false), end))
		if err != nil {
			t.Fatal(err)
		}
		lb, err := lm.LogProb(tail, append(out, end))
		if err != nil {
			t.Fatal(err)
		}
		return answer{lm.Text(out), lo, lb}
	}
	first := run("It reliant on a transformer.")
	run("She go to school, and then she come home.")
	again := run("It reliant on a transformer.")
	t.Logf("%+v", first)
	if first != again {
		t.Errorf("first %+v, again %+v", first, again)
	}
	if first.best <= first.orig {
		t.Errorf("the model's own answer should be likelier than the sentence: %+v", first)
	}
}
