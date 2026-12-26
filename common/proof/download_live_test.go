//go:build !js

package proof

import (
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"officelite/common/proof/modelpack"
)

// TestLiveDownload is the first run on a real machine: the real download
// (from Hugging Face and llama.cpp's release) into an empty folder, then
// the model loaded by the engine and asked about a few sentences. It
// needs the network and about 600 MB of disk, so it runs only when asked:
//
//	OFFICELITE_LIVE=1 go test ./common/proof -run Live -v -timeout 30m
//
// OFFICELITE_LIVE_HOME keeps the pack in that folder (and a second run
// then downloads nothing); otherwise a temporary folder is used.
func TestLiveDownload(t *testing.T) {
	if os.Getenv("OFFICELITE_LIVE") != "1" {
		t.Skip("set OFFICELITE_LIVE=1 to download the model and run it")
	}
	home := os.Getenv("OFFICELITE_LIVE_HOME")
	if home == "" {
		// Not t.TempDir: Windows cannot delete the llama.cpp DLLs while
		// this process has them loaded, and t.TempDir fails the test then.
		var err error
		if home, err = os.MkdirTemp("", "officelite-live-"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.RemoveAll(home); err != nil {
				t.Logf("left %s: %v", home, err)
			}
		})
	}
	old := modelHome
	modelHome = func() string { return home }
	t.Cleanup(func() { modelHome = old })
	list, ok := modelpack.Downloads()
	if !ok {
		t.Skipf("no llama.cpp build for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	dir := packFolder()
	t0 := time.Now()
	var got int64
	last := time.Now()
	err := fetchPack(context.Background(), dir, list, func(n int64) {
		got += n
		if time.Since(last) > 5*time.Second {
			last = time.Now()
			t.Logf("  %.0f of %.0f MB", float64(got)/1e6, float64(modelpack.TotalSize(list))/1e6)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("pack in %s after %v (%s/%s)", dir, time.Since(t0).Round(time.Second), runtime.GOOS, runtime.GOARCH)
	if installedPack() != dir {
		t.Fatal("the pack does not count as installed")
	}
	t1 := time.Now()
	m, err := loadModel(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	t.Logf("model loaded in %v", time.Since(t1).Round(time.Millisecond))
	found := false
	for _, s := range []string{
		"It reliant on a transformer (the T in GPT) with an attention mechanism.",
		"Our new tool make the reports faster, and these report are easier to read.",
		"Rabbitbrush: Plant ID brings the ML story very near to there present day.",
		"The council approved the budget on Tuesday.",
	} {
		t2 := time.Now()
		es, err := m.CheckSentence(s)
		if err != nil {
			t.Fatal(err)
		}
		var shown []string
		for _, e := range es {
			if m.Shown(e) {
				shown = append(shown, string([]rune(s)[e.Start:e.End])+" -> "+e.Suggestion)
				found = found || e.Suggestion == "relies"
			}
		}
		t.Logf("%v  %q: %s", time.Since(t2).Round(time.Millisecond), s, strings.Join(shown, "; "))
	}
	if !found {
		t.Error(`"reliant" was not corrected to "relies"`)
	}
}
