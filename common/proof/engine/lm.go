//go:build !js

package engine

import (
	"errors"
	"fmt"
	"math"

	"github.com/hybridgroup/yzma/pkg/llama"
)

// LM is a loaded generative model (an instruction-tuned LLM) with one
// context, for package llm. A fixed prefix (the instruction part of the
// prompt) is decoded once and kept in the cache; each call decodes only
// what follows it. Not safe for concurrent use.
type LM struct {
	model  llama.Model
	ctx    llama.Context
	vocab  llama.Vocab
	mem    llama.Memory
	nVocab int
	nCtx   int
	batch  llama.Batch
	prefix []llama.Token // decoded and kept at positions 0..len-1
	// A recurrent or hybrid model (Qwen3.5) cannot drop the end of its
	// cache: its state after the prefix is saved and put back instead.
	recurrent bool
	saved     []byte
}

// LMMaxTokens is the context length: prompt, sentence and answer.
const LMMaxTokens = 2048

// ErrNotBuilt is what none.go answers in a build without the engine.
var ErrNotBuilt = errors.New("engine: this build has no llama.cpp engine")

// LoadLM loads the llama.cpp library from libDir and a GGUF model, with
// threads CPU threads and gpuLayers of its layers on a GPU backend found
// in libDir (0 for the CPU only, as the app runs it).
func LoadLM(libDir, modelFile string, threads, gpuLayers int) (*LM, error) {
	if err := loadLibrary(libDir); err != nil {
		return nil, err
	}
	mp := llama.ModelDefaultParams()
	mp.NGpuLayers = int32(gpuLayers)
	m, err := llama.ModelLoadFromFile(modelFile, mp)
	if err != nil || m == 0 {
		if err == nil {
			err = errors.New("no model")
		}
		return nil, fmt.Errorf("engine: load %s: %w", modelFile, err)
	}
	p := llama.ContextDefaultParams()
	p.NCtx, p.NBatch, p.NUbatch = LMMaxTokens, LMMaxTokens, 512
	p.NThreads, p.NThreadsBatch = int32(threads), int32(threads)
	ctx, err := llama.InitFromModel(m, p)
	if err != nil || ctx == 0 {
		llama.ModelFree(m)
		if err == nil {
			err = errors.New("no context")
		}
		return nil, fmt.Errorf("engine: context for %s: %w", modelFile, err)
	}
	mem, err := llama.GetMemory(ctx)
	if err != nil || mem == 0 {
		llama.Free(ctx)
		llama.ModelFree(m)
		return nil, fmt.Errorf("engine: no memory for %s: %v", modelFile, err)
	}
	vocab := llama.ModelGetVocab(m)
	return &LM{model: m, ctx: ctx, vocab: vocab, mem: mem, nVocab: int(llama.VocabNTokens(vocab)), nCtx: LMMaxTokens,
		batch: llama.BatchInit(LMMaxTokens, 0, 1), recurrent: llama.ModelIsRecurrent(m) || llama.ModelIsHybrid(m)}, nil
}

// Close frees the model.
func (l *LM) Close() {
	llama.BatchFree(l.batch)
	llama.Free(l.ctx)
	llama.ModelFree(l.model)
}

// Tokenize gives text's tokens; special lets it contain the chat
// template's markers, bos puts the model's start token first where the
// model wants one.
func (l *LM) Tokenize(text string, bos, special bool) []int32 {
	ts := llama.Tokenize(l.vocab, text, bos, special)
	out := make([]int32, len(ts))
	for i, t := range ts {
		out[i] = int32(t)
	}
	return out
}

// Text gives the text of tokens.
func (l *LM) Text(ids []int32) string {
	ts := make([]llama.Token, len(ids))
	for i, t := range ids {
		ts[i] = llama.Token(t)
	}
	return llama.Detokenize(l.vocab, ts, true, false)
}

// IsEnd reports whether a token ends the model's turn.
func (l *LM) IsEnd(t int32) bool { return llama.VocabIsEOG(l.vocab, llama.Token(t)) }

// EndToken is the token that ends a turn, for scoring an answer that did
// not come from Generate.
func (l *LM) EndToken() int32 {
	if t := llama.VocabEOT(l.vocab); t >= 0 {
		return int32(t)
	}
	return int32(llama.VocabEOS(l.vocab))
}

// decode runs toks at positions from pos on, with logits for the indices
// in want (positions within toks).
func (l *LM) decode(toks []int32, pos int, want func(i int) bool) error {
	if pos+len(toks) > l.nCtx {
		return fmt.Errorf("engine: %d tokens past the context of %d", pos+len(toks), l.nCtx)
	}
	l.batch.Clear()
	for i, t := range toks {
		if err := l.batch.Add(llama.Token(t), llama.Pos(pos+i), []llama.SeqId{0}, want(i)); err != nil {
			return err
		}
	}
	if r, err := llama.Decode(l.ctx, l.batch); err != nil || r != 0 {
		return fmt.Errorf("engine: decode: %d %v", r, err)
	}
	return nil
}

// SetPrefix decodes the fixed start of every prompt and keeps it.
func (l *LM) SetPrefix(toks []int32) error {
	llama.MemoryClear(l.mem, true)
	l.prefix = nil
	if len(toks) == 0 {
		return nil
	}
	if err := l.decode(toks, 0, func(int) bool { return false }); err != nil {
		return err
	}
	l.prefix = make([]llama.Token, len(toks))
	for i, t := range toks {
		l.prefix[i] = llama.Token(t)
	}
	l.saved = nil
	if l.recurrent {
		l.saved = make([]byte, llama.StateSeqGetSize(l.ctx, 0))
		if n := llama.StateSeqGetData(l.ctx, l.saved, 0); n == 0 {
			return errors.New("engine: could not save the prompt's state")
		}
	}
	return nil
}

// trim drops everything after the prefix from the cache.
func (l *LM) trim() error {
	if l.recurrent {
		llama.MemoryClear(l.mem, true)
		if len(l.saved) > 0 && llama.StateSeqSetData(l.ctx, l.saved, 0) == 0 {
			return errors.New("engine: could not restore the prompt's state")
		}
		return nil
	}
	ok, err := llama.MemorySeqRm(l.mem, 0, llama.Pos(len(l.prefix)), -1)
	if err == nil && !ok {
		err = errors.New("engine: the cache cannot drop the end of a sequence")
	}
	return err
}

// Generate continues prefix + tail greedily for at most max tokens and
// returns what it wrote and the token that ended it (-1 if it hit max).
func (l *LM) Generate(tail []int32, max int) (out []int32, end int32, err error) {
	if len(tail) == 0 {
		return nil, -1, errors.New("engine: empty prompt")
	}
	if err := l.trim(); err != nil {
		return nil, -1, err
	}
	pos := len(l.prefix)
	if err := l.decode(tail, pos, func(i int) bool { return i == len(tail)-1 }); err != nil {
		return nil, -1, err
	}
	pos += len(tail)
	idx := int32(len(tail) - 1)
	for len(out) < max {
		logits, err := llama.GetLogitsIth(l.ctx, idx, l.nVocab)
		if err != nil {
			return nil, -1, err
		}
		best := 0
		for i := range logits {
			if logits[i] > logits[best] {
				best = i
			}
		}
		if l.IsEnd(int32(best)) {
			return out, int32(best), nil
		}
		out = append(out, int32(best))
		if err := l.decode([]int32{int32(best)}, pos, func(int) bool { return true }); err != nil {
			return nil, -1, err
		}
		pos++
		idx = 0
	}
	return out, -1, nil
}

// LogProb returns log P(answer | prefix + tail), the sum over the
// answer's tokens (end token included if the caller put it there).
func (l *LM) LogProb(tail, answer []int32) (float64, error) {
	if len(tail) == 0 || len(answer) == 0 {
		return 0, errors.New("engine: empty prompt or answer")
	}
	if err := l.trim(); err != nil {
		return 0, err
	}
	seq := append(append([]int32{}, tail...), answer...)
	first := len(tail) - 1 // the token whose output predicts answer[0]
	if err := l.decode(seq, len(l.prefix), func(i int) bool { return i >= first && i < len(seq)-1 }); err != nil {
		return 0, err
	}
	var sum float64
	for k, t := range answer {
		logits, err := llama.GetLogitsIth(l.ctx, int32(first+k), l.nVocab)
		if err != nil {
			return 0, err
		}
		mx := float64(logits[0])
		for _, v := range logits {
			mx = math.Max(mx, float64(v))
		}
		var z float64
		for _, v := range logits {
			z += math.Exp(float64(v) - mx)
		}
		sum += float64(logits[t]) - mx - math.Log(z)
	}
	return sum, nil
}
