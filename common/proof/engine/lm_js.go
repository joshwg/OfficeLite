//go:build js

// The engine in the browser: llama.cpp built for WebAssembly, driven by
// web/server/static/grammar.js (globalThis.officewebGrammar.engine).
// Every call waits for a promise, so none may be made on a goroutine that
// JavaScript called into. LM has the methods of the desktop's (lm.go).

package engine

import (
	"errors"
	"syscall/js"
)

// LM is the browser's language model, shared by its tabs.
type LM struct {
	engine js.Value
	prefix js.Value // the prompt's fixed start: an array of tokens
	end    int32
}

// LoadLM loads the model that grammar.js was configured with; the
// arguments are the desktop's.
func LoadLM(string, string, int, int) (*LM, error) {
	g := js.Global().Get("officewebGrammar")
	if !g.Truthy() {
		return nil, errors.New("engine: this page cannot run a model")
	}
	l := &LM{engine: g.Get("engine"), prefix: toJS(nil)}
	end, err := l.ask("load")
	if err != nil {
		return nil, err
	}
	l.end = int32(end.Int())
	return l, nil
}

// Tokenize gives text's tokens (see the desktop's LM); nil if the engine
// has failed, which the call that uses them then reports.
func (l *LM) Tokenize(text string, bos, special bool) []int32 {
	v, err := l.ask("tokenize", text, bos, special)
	if err != nil {
		return nil
	}
	return fromJS(v)
}

// Text gives the text of tokens.
func (l *LM) Text(ids []int32) string {
	v, err := l.ask("text", toJS(ids))
	if err != nil {
		return ""
	}
	return v.String()
}

// SetPrefix reads the fixed start of every prompt and keeps the state.
func (l *LM) SetPrefix(toks []int32) error {
	if len(toks) == 0 {
		return errors.New("engine: empty prompt")
	}
	l.prefix = toJS(toks)
	_, err := l.ask("prepare", l.prefix)
	return err
}

// Generate continues prefix + tail greedily for at most max tokens and
// returns what it wrote and the token that ended it (-1 if it hit max).
func (l *LM) Generate(tail []int32, max int) (out []int32, end int32, err error) {
	if len(tail) == 0 {
		return nil, -1, errors.New("engine: empty prompt")
	}
	v, err := l.ask("generate", l.prefix, toJS(tail), max)
	if err != nil {
		return nil, -1, stopIfBroken(err)
	}
	return fromJS(v.Get("out")), int32(v.Get("end").Int()), nil
}

// LogProb returns log P(answer | prefix + tail), the sum over the
// answer's tokens, the last of which ends the turn.
func (l *LM) LogProb(tail, answer []int32) (float64, error) {
	if len(tail) == 0 || len(answer) == 0 {
		return 0, errors.New("engine: empty prompt or answer")
	}
	v, err := l.ask("logProb", l.prefix, toJS(tail), toJS(answer))
	if err != nil {
		return 0, stopIfBroken(err)
	}
	return v.Float(), nil
}

// EndToken is the token that ends a turn.
func (l *LM) EndToken() int32 { return l.end }

// brokenError is an error after which the engine cannot go on.
type brokenError struct{ error }

// stopIfBroken panics if the engine cannot go on, as a fault in the
// desktop's native code does: package proof then stops the model and says
// why, instead of failing on every sentence.
func stopIfBroken(err error) error {
	if b, ok := err.(brokenError); ok {
		panic(b.Error())
	}
	return err
}

// ask calls one of the engine's methods and waits for its promise.
func (l *LM) ask(method string, args ...any) (js.Value, error) {
	type result struct {
		v   js.Value
		err error
	}
	ch := make(chan result, 1)
	then := js.FuncOf(func(_ js.Value, a []js.Value) any {
		ch <- result{v: a[0]}
		return nil
	})
	defer then.Release()
	catch := js.FuncOf(func(_ js.Value, a []js.Value) any {
		// The reason may be anything, null and undefined included.
		err := errors.New(js.Global().Call("String", a[0]).String())
		if a[0].Type() == js.TypeObject && a[0].Get("broken").Truthy() {
			err = brokenError{err}
		}
		ch <- result{err: err}
		return nil
	})
	defer catch.Release()
	l.engine.Call(method, args...).Call("then", then, catch)
	r := <-ch
	return r.v, r.err
}

// toJS makes tokens a JavaScript array.
func toJS(ids []int32) js.Value {
	a := make([]any, len(ids))
	for i, t := range ids {
		a[i] = t
	}
	return js.ValueOf(a)
}

// fromJS reads a JavaScript array of tokens.
func fromJS(v js.Value) []int32 {
	out := make([]int32, v.Length())
	for i := range out {
		out[i] = int32(v.Index(i).Int())
	}
	return out
}
