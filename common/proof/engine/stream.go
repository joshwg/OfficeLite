//go:build !js

package engine

import (
	"errors"
	"fmt"

	"github.com/hybridgroup/yzma/pkg/llama"
)

// Stream runs a model as a plain language model over a growing text, for
// text prediction (package lmpredict): the text so far is decoded once,
// in sequence 0, and kept; a guess at what follows is tried in sequence
// 1, a copy of sequence 0 that is thrown away after, so trying never
// costs decoding the text again. Not safe for concurrent use. Where the
// model is shared with the grammar checker, call Feed, Try and Done
// inside Foreground (share.go), one guess per call.
type Stream struct {
	model  llama.Model
	ctx    llama.Context
	vocab  llama.Vocab
	mem    llama.Memory
	nVocab int
	batch  llama.Batch
	fed    []int32   // tokens in sequence 0, at positions 0..len-1
	last   []float32 // the logits after fed's last token
	pieces []string  // each token's text, by id
	// Tried says whether sequence 1 holds anything to drop.
	tried  bool
	tryPos int // the next position in the guess
	// UseState makes Try save and restore sequence 0's state in place of
	// copying it to sequence 1 (to check one against the other).
	UseState bool
	saved    []byte
}

// StreamMaxTokens is the longest text a Stream holds.
const StreamMaxTokens = 1024

// LoadStream loads the llama.cpp library from libDir and a GGUF model
// for a Stream, with threads CPU threads and gpuLayers layers on a GPU.
func LoadStream(libDir, modelFile string, threads, gpuLayers int) (*Stream, error) {
	if err := loadLibrary(libDir); err != nil {
		return nil, err
	}
	m, err := openModel(modelFile, gpuLayers) // shared with the grammar checker (share.go)
	if err != nil {
		return nil, err
	}
	p := llama.ContextDefaultParams()
	p.NCtx, p.NBatch, p.NUbatch = 2*StreamMaxTokens, StreamMaxTokens, 512
	p.NSeqMax = 2
	p.NThreads, p.NThreadsBatch = int32(threads), int32(threads)
	ctx, err := llama.InitFromModel(m, p)
	if err != nil || ctx == 0 {
		closeModel(m)
		if err == nil {
			err = errors.New("no context")
		}
		return nil, fmt.Errorf("engine: context for %s: %w", modelFile, err)
	}
	mem, err := llama.GetMemory(ctx)
	if err != nil || mem == 0 {
		llama.Free(ctx)
		closeModel(m)
		return nil, fmt.Errorf("engine: no memory for %s: %v", modelFile, err)
	}
	vocab := llama.ModelGetVocab(m)
	s := &Stream{model: m, ctx: ctx, vocab: vocab, mem: mem, nVocab: int(llama.VocabNTokens(vocab)),
		batch: llama.BatchInit(StreamMaxTokens, 0, 2)}
	s.pieces = make([]string, s.nVocab)
	for i := range s.pieces {
		if llama.VocabIsControl(vocab, llama.Token(i)) || llama.VocabIsEOG(vocab, llama.Token(i)) {
			continue // never offered: left ""
		}
		s.pieces[i] = llama.Detokenize(vocab, []llama.Token{llama.Token(i)}, false, false)
	}
	return s, nil
}

// Close frees the model.
func (s *Stream) Close() {
	llama.BatchFree(s.batch)
	llama.Free(s.ctx)
	closeModel(s.model)
}

// MaxTokens is the longest text Feed takes.
func (s *Stream) MaxTokens() int { return StreamMaxTokens }

// Pieces gives each token's text, by id ("" for one never to offer).
func (s *Stream) Pieces() []string { return s.pieces }

// Tokenize gives text's tokens (no start token, no special markers).
func (s *Stream) Tokenize(text string) []int32 {
	ts := llama.Tokenize(s.vocab, text, false, false)
	out := make([]int32, len(ts))
	for i, t := range ts {
		out[i] = int32(t)
	}
	return out
}

func (s *Stream) decode(seq llama.SeqId, toks []int32, pos int) ([]float32, error) {
	s.batch.Clear()
	for i, t := range toks {
		if err := s.batch.Add(llama.Token(t), llama.Pos(pos+i), []llama.SeqId{seq}, i == len(toks)-1); err != nil {
			return nil, err
		}
	}
	if r, err := llama.Decode(s.ctx, s.batch); err != nil || r != 0 {
		return nil, fmt.Errorf("engine: decode: %d %v", r, err)
	}
	l, err := llama.GetLogitsIth(s.ctx, int32(len(toks)-1), s.nVocab)
	if err != nil {
		return nil, err
	}
	return append([]float32(nil), l...), nil
}

// Feed makes toks the text in sequence 0 and returns the logits after its
// last token. When toks only adds to what is there, only the new tokens
// are decoded; otherwise the text is decoded again from the start.
func (s *Stream) Feed(toks []int32) ([]float32, error) {
	if len(toks) == 0 {
		return nil, errors.New("engine: nothing to feed")
	}
	if len(toks) > StreamMaxTokens {
		return nil, fmt.Errorf("engine: %d tokens, more than %d", len(toks), StreamMaxTokens)
	}
	s.drop()
	same := 0
	for same < len(s.fed) && same < len(toks) && s.fed[same] == toks[same] {
		same++
	}
	if same == len(toks) && same == len(s.fed) && s.last != nil {
		return s.last, nil
	}
	if same < len(s.fed) || same == len(toks) {
		// Not an extension (a recurrent model cannot step back): again.
		llama.MemoryClear(s.mem, true)
		s.fed, same = nil, 0
	}
	for same < len(toks) { // in batches the size of the batch
		end := min(len(toks), same+StreamMaxTokens)
		l, err := s.decode(0, toks[same:end], same)
		if err != nil {
			llama.MemoryClear(s.mem, true)
			s.fed, s.last = nil, nil
			return nil, err
		}
		s.last, same = l, end
	}
	s.fed = append(s.fed[:0], toks...)
	s.saved = nil
	return s.last, nil
}

// Try decodes toks after the fed text without keeping them, one call per
// token chosen, and returns the logits after them. The first Try after a
// Feed starts from the fed text; each later one goes on from the last.
func (s *Stream) Try(toks []int32) ([]float32, error) {
	if len(s.fed) == 0 {
		return nil, errors.New("engine: nothing fed")
	}
	if !s.tried {
		if s.UseState {
			if s.saved == nil {
				s.saved = make([]byte, llama.StateSeqGetSize(s.ctx, 0))
				if llama.StateSeqGetData(s.ctx, s.saved, 0) == 0 {
					return nil, errors.New("engine: could not save the state")
				}
			}
		} else if err := llama.MemorySeqCp(s.mem, 0, 1, -1, -1); err != nil {
			return nil, err
		}
		s.tried = true
		s.tryPos = len(s.fed)
	}
	seq := llama.SeqId(1)
	if s.UseState {
		seq = 0
	}
	l, err := s.decode(seq, toks, s.tryPos)
	if err != nil {
		return nil, err
	}
	s.tryPos += len(toks)
	return l, nil
}

// drop throws away what Try decoded.
func (s *Stream) drop() {
	if !s.tried {
		return
	}
	s.tried = false
	if s.UseState {
		llama.MemoryClear(s.mem, true)
		llama.StateSeqSetData(s.ctx, s.saved, 0)
		return
	}
	llama.MemorySeqRm(s.mem, 1, -1, -1)
}

// Done ends a guess: what Try decoded is thrown away.
func (s *Stream) Done() { s.drop() }
