//go:build !js

package engine

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hybridgroup/yzma/pkg/llama"
)

// One model file is loaded once, however many contexts use it: the
// grammar checker (LM) and text prediction (Stream) run the same model,
// and its weights (535 MB) should be in memory once. Each user takes a
// reference; the last to close frees it.
var models struct {
	sync.Mutex
	m map[modelKey]*sharedModel
}

type modelKey struct {
	file      string
	gpuLayers int
}

type sharedModel struct {
	model llama.Model
	refs  int
}

// openModel loads modelFile, or takes another reference to it.
func openModel(modelFile string, gpuLayers int) (llama.Model, error) {
	models.Lock()
	defer models.Unlock()
	k := modelKey{modelFile, gpuLayers}
	if s := models.m[k]; s != nil {
		s.refs++
		return s.model, nil
	}
	mp := llama.ModelDefaultParams()
	mp.NGpuLayers = int32(gpuLayers)
	m, err := llama.ModelLoadFromFile(modelFile, mp)
	if err != nil || m == 0 {
		if err == nil {
			err = errors.New("no model")
		}
		return 0, fmt.Errorf("engine: load %s: %w", modelFile, err)
	}
	if models.m == nil {
		models.m = map[modelKey]*sharedModel{}
	}
	models.m[k] = &sharedModel{model: m, refs: 1}
	return m, nil
}

// closeModel gives back a reference taken by openModel.
func closeModel(m llama.Model) {
	models.Lock()
	defer models.Unlock()
	for k, s := range models.m {
		if s.model == m {
			if s.refs--; s.refs == 0 {
				llama.ModelFree(m)
				delete(models.m, k)
			}
			return
		}
	}
	llama.ModelFree(m) // not shared (cannot happen)
}

// The contexts take turns on the CPU: two decoding at once would each
// get half of it, and text prediction, which the user waits for, would
// take twice as long. So every decode holds sched's lock. Prediction
// runs in the foreground: a guess holds the lock from its first decode to
// its last. The grammar checker runs in the background: before each of
// its decodes it waits while a foreground guess wants the lock, so a
// guess waits at most for one grammar decode already running (about 0.1
// s for a sentence's prompt on a slow laptop, less for one token).
var sched struct {
	mu sync.Mutex
	fg atomic.Int32 // foreground callers waiting or running
}

// Foreground runs f, a burst of decoding the user is waiting for, ahead
// of background work.
func Foreground(f func()) {
	sched.fg.Add(1)
	sched.mu.Lock()
	defer func() {
		sched.mu.Unlock()
		sched.fg.Add(-1)
	}()
	f()
}

// background runs one decode of background work, after any foreground
// work waiting.
func background(f func()) {
	for sched.fg.Load() > 0 {
		time.Sleep(time.Millisecond)
	}
	sched.mu.Lock()
	defer sched.mu.Unlock()
	f()
}
