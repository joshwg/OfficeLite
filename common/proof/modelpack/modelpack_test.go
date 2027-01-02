package modelpack

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// TestBrowserChunks checks that the pieces the browser downloads cover the
// model and, when OFFICELITE_GRAMMAR_MODEL names a pack, that their
// checksums are those of its model.
func TestBrowserChunks(t *testing.T) {
	chunks := BrowserChunks()
	if want := int((Model.Size + BrowserChunkBytes - 1) / BrowserChunkBytes); len(chunks) != want {
		t.Fatalf("%d pieces, want %d", len(chunks), want)
	}
	for i, h := range chunks {
		if b, err := hex.DecodeString(h); err != nil || len(b) != sha256.Size {
			t.Errorf("piece %d: %q is no SHA-256", i, h)
		}
	}
	dir := os.Getenv("OFFICELITE_GRAMMAR_MODEL")
	if dir == "" {
		return
	}
	f, err := os.Open(filepath.Join(dir, Model.Target))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for i, want := range chunks {
		h := sha256.New()
		if _, err := io.Copy(h, io.LimitReader(f, BrowserChunkBytes)); err != nil {
			t.Fatal(err)
		}
		if got := hex.EncodeToString(h.Sum(nil)); got != want {
			t.Errorf("piece %d is %s, want %s", i, got, want)
		}
	}
}
