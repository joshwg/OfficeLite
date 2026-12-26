//go:build !js

package proof

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"officelite/common/proof/llm"
	"officelite/common/proof/modelpack"
)

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// testPack serves a fake model and a fake llama.cpp archive (tar.gz with
// a symlink, as Linux and Mac builds have; or zip), and returns the
// downloads for them and a count of the bytes served.
func testPack(t *testing.T, archive string) ([]modelpack.Download, *atomic.Int64, *httptest.Server) {
	t.Helper()
	modelBytes := bytes.Repeat([]byte("GGUF model bytes "), 5000)
	var arch bytes.Buffer
	if archive == "zip" {
		zw := zip.NewWriter(&arch)
		for name, body := range map[string]string{"llama.dll": "dll", "ggml-base.dll": "base", "llama-server.exe": "tool", "LICENSE-LLVM-OpenMP": "lic"} {
			w, _ := zw.Create("build/" + name)
			w.Write([]byte(body))
		}
		zw.Close()
	} else {
		gz := gzip.NewWriter(&arch)
		tw := tar.NewWriter(gz)
		for name, body := range map[string]string{"llama-b1/libllama.so.1.1.1": "lib", "llama-b1/libggml-base.so.1.2.0": "base", "llama-b1/llama-server": "tool", "llama-b1/LICENSE": "mit"} {
			tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
			tw.Write([]byte(body))
		}
		tw.WriteHeader(&tar.Header{Name: "llama-b1/libllama.so", Linkname: "libllama.so.1.1.1", Typeflag: tar.TypeSymlink})
		tw.Close()
		gz.Close()
	}
	var served atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := modelBytes
		if strings.HasSuffix(r.URL.Path, "/libs") {
			body = arch.Bytes()
		}
		if r.URL.Path == "/broken" {
			body = append([]byte("not it"), modelBytes[6:]...)
		}
		rd := bytes.NewReader(body)
		w.Header().Set("Content-Type", "application/octet-stream") // no sniffing read
		// http.ServeContent answers Range requests with 206.
		http.ServeContent(w, r, "f", fakeTime, &countingSeeker{rd, &served})
	}))
	t.Cleanup(srv.Close)
	keep := []string{"libllama.so*", "libggml*.so*", "LICENSE*"}
	if archive == "zip" {
		keep = []string{"llama.dll", "ggml*.dll", "LICENSE*"}
	}
	return []modelpack.Download{
		{Name: "model", URL: srv.URL + "/model", Size: int64(len(modelBytes)), SHA256: sum(modelBytes), Target: llm.ModelFile},
		{Name: "llama.cpp", URL: srv.URL + "/libs", Size: int64(arch.Len()), SHA256: sum(arch.Bytes()), Archive: archive, Target: llm.LibDir, Keep: keep},
	}, &served, srv
}

type countingSeeker struct {
	*bytes.Reader
	n *atomic.Int64
}

func (c *countingSeeker) Read(b []byte) (int, error) {
	n, err := c.Reader.Read(b)
	c.n.Add(int64(n))
	return n, err
}

func TestFetchPack(t *testing.T) {
	for _, archive := range []string{"tar.gz", "zip"} {
		t.Run(archive, func(t *testing.T) {
			if archive == "tar.gz" && runtime.GOOS == "windows" {
				t.Skip("symlinks")
			}
			list, served, _ := testPack(t, archive)
			dir := filepath.Join(t.TempDir(), "grammar-model")
			var got int64
			if err := fetchPack(context.Background(), dir, list, func(n int64) { got += n }); err != nil {
				t.Fatal(err)
			}
			if total := modelpack.TotalSize(list); got != total {
				t.Errorf("progress %d, want %d", got, total)
			}
			want := []string{llm.ModelFile, llm.PromptFile, llm.ThresholdsFile, llm.ManifestFile, "LICENSE-Qwen3.5", "LICENSE-llama.cpp", installedFile}
			if archive == "zip" {
				want = append(want, "lib/llama.dll", "lib/ggml-base.dll", "lib/LICENSE-LLVM-OpenMP")
			} else {
				want = append(want, "lib/libllama.so.1.1.1", "lib/libllama.so", "lib/libggml-base.so.1.2.0", "lib/LICENSE")
			}
			for _, f := range want {
				if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
					t.Errorf("%s missing", f)
				}
			}
			for _, f := range []string{"lib/llama-server", "lib/llama-server.exe", ".download"} {
				if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
					t.Errorf("%s should not be there", f)
				}
			}
			if archive != "zip" {
				if b, err := os.ReadFile(filepath.Join(dir, "lib/libllama.so")); err != nil || string(b) != "lib" {
					t.Errorf("libllama.so through its link: %q %v", b, err)
				}
			}
			// A second run fetches nothing.
			before := served.Load()
			if err := fetchPack(context.Background(), dir, list, func(int64) {}); err != nil {
				t.Fatal(err)
			}
			if served.Load() != before {
				t.Errorf("a second run downloaded %d bytes", served.Load()-before)
			}
		})
	}
}

// TestFetchResume: a download that stopped halfway goes on from there.
func TestFetchResume(t *testing.T) {
	list, served, _ := testPack(t, "zip")
	dir := filepath.Join(t.TempDir(), "grammar-model")
	part := filepath.Join(dir, ".download", "model.part")
	os.MkdirAll(filepath.Dir(part), 0o755)
	full, _ := http.Get(list[0].URL)
	b := make([]byte, list[0].Size)
	n, _ := io.ReadFull(full.Body, b)
	full.Body.Close()
	half := n / 2
	os.WriteFile(part, b[:half], 0o644)
	served.Store(0)
	if err := fetchPack(context.Background(), dir, list[:1], func(int64) {}); err != nil {
		t.Fatal(err)
	}
	if got := served.Load(); got != int64(n-half) {
		t.Errorf("served %d bytes, want the missing %d", got, n-half)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, llm.ModelFile)); sum(got) != list[0].SHA256 {
		t.Error("the resumed model is not the model")
	}
}

// TestFetchBadFile: a file that is not the expected one is deleted, and
// nothing is installed.
func TestFetchBadFile(t *testing.T) {
	list, _, srv := testPack(t, "zip")
	list[0].URL = srv.URL + "/broken"
	dir := filepath.Join(t.TempDir(), "grammar-model")
	err := fetchPack(context.Background(), dir, list, func(int64) {})
	if err == nil || !strings.Contains(err.Error(), "not the expected one") {
		t.Fatalf("err %v", err)
	}
	for _, f := range []string{llm.ModelFile, ".download/model.part", installedFile} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("%s is there", f)
		}
	}
}

// TestInstalledPack: ModelDir's test of a complete pack, and the small
// files rewritten from the program.
func TestInstalledPack(t *testing.T) {
	list, _, _ := testPack(t, "zip")
	home := t.TempDir()
	oldHome, oldList := modelHome, packDownloads
	modelHome = func() string { return home }
	packDownloads = func() ([]modelpack.Download, bool) { return list, true }
	t.Cleanup(func() { modelHome, packDownloads = oldHome, oldList })
	if d := installedPack(); d != "" {
		t.Fatalf("installed before the download: %q", d)
	}
	dir := packFolder()
	if err := fetchPack(context.Background(), dir, list, func(int64) {}); err != nil {
		t.Fatal(err)
	}
	if d := installedPack(); d != dir {
		t.Fatalf("installedPack %q, want %q", d, dir)
	}
	// A program with another model version wants a download again.
	list[0].SHA256 = strings.Repeat("0", 64)
	if d := installedPack(); d != "" {
		t.Errorf("a changed version still counts as installed")
	}
}

var fakeTime time.Time
