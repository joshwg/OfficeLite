//go:build js

package engine

import "errors"

// ErrNotBuilt is LoadLM's answer in a build without the engine.
var ErrNotBuilt = errors.New("engine: this build has no llama.cpp engine (build with -tags llama)")

// LM is a loaded language model; in this build there is none.
type LM struct{}

// LoadLM says that this build has no engine.
func LoadLM(libDir, modelFile string, threads, gpuLayers int) (*LM, error) { return nil, ErrNotBuilt }

func (l *LM) Close()                                                 {}
func (l *LM) Tokenize(text string, bos, special bool) []int32        { return nil }
func (l *LM) Text(ids []int32) string                                { return "" }
func (l *LM) SetPrefix(toks []int32) error                           { return ErrNotBuilt }
func (l *LM) Generate(tail []int32, max int) ([]int32, int32, error) { return nil, -1, ErrNotBuilt }
func (l *LM) LogProb(tail, answer []int32) (float64, error)          { return 0, ErrNotBuilt }
func (l *LM) EndToken() int32                                        { return -1 }
