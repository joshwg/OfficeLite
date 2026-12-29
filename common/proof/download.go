//go:build !js

// The grammar model's pack: where it lives, and fetching it the first
// time the user agrees. What it is made of is package modelpack: a few
// small files that come with the program, and two large ones (the model,
// 533 MB, and the llama.cpp libraries for the machine, 13 to 26 MB)
// downloaded from where their makers publish them, each checked against
// its SHA-256 before it is used.
//
// A download is the only time OfficeLite touches the network for
// proofing, and it happens only when the user says so: the first window
// asks once (gui.ModelPrompt), and the settings page has a button. It resumes
// where it stopped, files go in under temporary names and are renamed
// into place, and a record (installed.json) says which versions are in.
// A program whose modelpack names other versions downloads only those.

package proof

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"officelite/common/autorecover"
	"officelite/common/proof/llm"
	"officelite/common/proof/modelpack"
	"officelite/common/version"
)

// modelHome is the folder the pack folder goes in: per user, for data
// (not settings, which may roam on Windows, nor a cache, which may be
// cleared): ~/.local/share/OfficeLite on Linux, Application Support on a
// Mac, %LocalAppData% on Windows. Tests point it elsewhere.
var modelHome = func() string {
	switch runtime.GOOS {
	case "windows":
		if d, err := os.UserCacheDir(); err == nil { // %LocalAppData%
			return filepath.Join(d, "OfficeLite")
		}
	case "darwin":
		if d, err := os.UserConfigDir(); err == nil { // ~/Library/Application Support
			return filepath.Join(d, "OfficeLite")
		}
	default:
		if d := os.Getenv("XDG_DATA_HOME"); d != "" {
			return filepath.Join(d, "OfficeLite")
		}
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, ".local", "share", "OfficeLite")
		}
	}
	return ""
}

// packDownloads is what this machine needs (modelpack.Downloads). Tests
// replace it.
var packDownloads = modelpack.Downloads

// installedFile records the SHA-256 of each download in the pack folder.
const installedFile = "installed.json"

// packFolder is where the pack is or goes, or "" if nowhere.
func packFolder() string {
	h := modelHome()
	if h == "" {
		return ""
	}
	return filepath.Join(h, "grammar-model")
}

// installedPack returns the pack folder if everything this program needs
// is in it, and writes the small files there (once a process): a new
// threshold or prompt in the program takes effect without a download.
func installedPack() string {
	dir := packFolder()
	list, ok := packDownloads()
	if dir == "" || !ok {
		return ""
	}
	rec := readInstalled(dir)
	for _, d := range list {
		if rec[d.Name] != d.SHA256 {
			return ""
		}
		if _, err := os.Stat(filepath.Join(dir, d.Target)); err != nil {
			return ""
		}
	}
	smallOnce.Do(func() { smallErr = writeSmallFiles(dir) })
	if smallErr != nil {
		return ""
	}
	return dir
}

var (
	smallOnce sync.Once
	smallErr  error
)

func readInstalled(dir string) map[string]string {
	rec := map[string]string{}
	if b, err := os.ReadFile(filepath.Join(dir, installedFile)); err == nil {
		json.Unmarshal(b, &rec)
	}
	return rec
}

// writeSmallFiles writes the pack's small files from the program.
func writeSmallFiles(dir string) error {
	files := map[string][]byte{
		llm.ManifestFile:   modelpack.Manifest(),
		llm.ThresholdsFile: modelpack.Thresholds(),
	}
	err := fs.WalkDir(modelpack.Files, "files", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := modelpack.Files.ReadFile(p)
		files[path.Base(p)] = b
		return err
	})
	if err != nil {
		return err
	}
	for name, b := range files {
		if err := writeIfChanged(filepath.Join(dir, name), b); err != nil {
			return err
		}
	}
	return nil
}

// writeIfChanged writes a file through a temporary name, unless it
// already holds b.
func writeIfChanged(file string, b []byte) error {
	if old, err := os.ReadFile(file); err == nil && string(old) == string(b) {
		return nil
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// The settings key that records the user's answer to the download
// question: "no" once declined (the settings page can still download).
const modelDownloadKey = "proofModelDownload"

// download is the state of a download in progress or ended.
var download struct {
	sync.Mutex
	running  bool
	cancel   context.CancelFunc
	done     int64 // bytes so far, of total
	total    int64
	err      error
	finished bool // it ended with the pack installed
	lastWake time.Time
	declined bool // answered "no" in this process (the setting may not be saved yet)
}

// ModelDownloadOffered reports whether the first window should ask to
// download the grammar model: grammar checking is on, this machine has a
// llama.cpp build, no pack is installed, nothing is downloading, and the
// user has not said no.
func ModelDownloadOffered() bool {
	if os.Getenv("OFFICELITE_GRAMMAR_MODEL") != "" || packFolder() == "" {
		return false
	}
	if _, ok := packDownloads(); !ok {
		return false
	}
	download.Lock()
	busy, declined := download.running || download.finished, download.declined
	download.Unlock()
	if busy || declined || !CurrentSettings().Grammar {
		return false
	}
	if v, _ := autorecover.Setting(modelDownloadKey).(string); v == "no" {
		return false
	}
	return installedPack() == ""
}

// ModelDownloadSize is the bytes a download would fetch.
func ModelDownloadSize() int64 {
	list, _ := packDownloads()
	return modelpack.TotalSize(list)
}

// DeclineModelDownload records that the user does not want the model:
// the first window stops asking. Saving runs through Async.
func DeclineModelDownload() {
	download.Lock()
	download.declined = true
	download.Unlock()
	Async(func() { autorecover.SaveSettings(map[string]any{modelDownloadKey: "no"}) })
}

// StartModelDownload begins fetching the grammar model in the
// background, unless it is already under way. OnModelResults is called
// as it goes (so that the settings page's progress is drawn) and when it
// ends; once installed, the model is used without a restart.
func StartModelDownload() {
	download.Lock()
	defer download.Unlock()
	if download.running {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	download.running, download.cancel, download.err, download.done, download.finished = true, cancel, nil, 0, false
	list, _ := packDownloads()
	download.total = modelpack.TotalSize(list)
	Async(func() { autorecover.SaveSettings(map[string]any{modelDownloadKey: "yes"}) })
	go func() {
		err := fetchPack(ctx, packFolder(), list, addProgress)
		download.Lock()
		download.running, download.cancel = false, nil
		switch {
		case errors.Is(err, context.Canceled):
			download.err = errors.New("cancelled")
		case err != nil:
			download.err = err
		default:
			download.finished = true
		}
		download.Unlock()
		if err == nil {
			model.Lock()
			model.looked = time.Time{} // look for the pack again now
			model.Unlock()
			Changed()
		}
		if f := OnModelResults; f != nil {
			f()
		}
	}()
}

// CancelModelDownload stops a download; what has arrived is kept, and
// the next download goes on from there.
func CancelModelDownload() {
	download.Lock()
	if download.cancel != nil {
		download.cancel()
	}
	download.Unlock()
}

// RemoveModel deletes the installed pack and records "no" for the
// question. The model, if loaded, is used until OfficeLite is closed.
func RemoveModel() error {
	CancelModelDownload()
	dir := packFolder()
	if dir == "" {
		return nil
	}
	DeclineModelDownload()
	download.Lock()
	download.finished = false
	download.Unlock()
	return os.RemoveAll(dir)
}

// addProgress counts n more bytes and, at most a few times a second,
// asks for a redraw.
func addProgress(n int64) {
	download.Lock()
	download.done += n
	wake := time.Since(download.lastWake) > 250*time.Millisecond
	if wake {
		download.lastWake = time.Now()
	}
	download.Unlock()
	if f := OnModelResults; wake && f != nil {
		f()
	}
}

// modelDownloadStatus is the download's part of ModelStatus, or "".
func modelDownloadStatus() string {
	download.Lock()
	defer download.Unlock()
	mb := func(n int64) string { return fmt.Sprintf("%.0f MB", float64(n)/1e6) }
	switch {
	case download.running:
		return fmt.Sprintf("downloading, %s of %s", mb(download.done), mb(download.total))
	case download.err != nil:
		return "the download stopped: " + download.err.Error()
	}
	return ""
}

// ModelDownloading reports whether a download is under way.
func ModelDownloading() bool {
	download.Lock()
	defer download.Unlock()
	return download.running
}

// httpClient fetches the pack; no overall time limit (533 MB), but a
// stalled connection fails.
var httpClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	ResponseHeaderTimeout: 60 * time.Second,
	IdleConnTimeout:       60 * time.Second,
	TLSHandshakeTimeout:   30 * time.Second,
}}

// fetchPack downloads and installs into dir every file of list whose
// version is not there yet, then the small files and the record.
func fetchPack(ctx context.Context, dir string, list []modelpack.Download, progress func(int64)) error {
	if dir == "" {
		return errors.New("no folder for the model")
	}
	tmp := filepath.Join(dir, ".download")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	rec := readInstalled(dir)
	for _, d := range list {
		if rec[d.Name] == d.SHA256 {
			if _, err := os.Stat(filepath.Join(dir, d.Target)); err == nil {
				progress(d.Size)
				continue
			}
		}
		part := filepath.Join(tmp, d.Name+".part")
		if err := fetchFile(ctx, d, part, progress); err != nil {
			return fmt.Errorf("%s: %w", d.Name, err)
		}
		if err := installFile(d, part, dir); err != nil {
			return fmt.Errorf("%s: %w", d.Name, err)
		}
		os.Remove(part)
		rec[d.Name] = d.SHA256
		b, _ := json.MarshalIndent(rec, "", " ")
		if err := writeIfChanged(filepath.Join(dir, installedFile), b); err != nil {
			return err
		}
	}
	os.RemoveAll(tmp)
	return writeSmallFiles(dir)
}

// fetchFile downloads d into part, going on from what part holds, and
// checks its size and SHA-256; a file that fails the check is deleted.
func fetchFile(ctx context.Context, d modelpack.Download, part string, progress func(int64)) error {
	have := int64(0)
	if fi, err := os.Stat(part); err == nil {
		have = fi.Size()
	}
	if have > d.Size {
		os.Remove(part)
		have = 0
	}
	if have > 0 {
		progress(have)
	}
	if have < d.Size {
		req, err := http.NewRequestWithContext(ctx, "GET", d.URL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "OfficeLite/"+version.Version)
		if have > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
		switch resp.StatusCode {
		case http.StatusPartialContent:
		case http.StatusOK: // the server sends it all again
			progress(-have)
			have = 0
			flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		default:
			return fmt.Errorf("%s from %s", resp.Status, hostOf(d.URL))
		}
		f, err := os.OpenFile(part, flags, 0o644)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, &progressReader{r: io.LimitReader(resp.Body, d.Size-have+1), add: progress})
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	f, err := os.Open(part)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	if n != d.Size || hex.EncodeToString(h.Sum(nil)) != d.SHA256 {
		f.Close()
		os.Remove(part)
		return fmt.Errorf("the file from %s is not the expected one (%d bytes); it was deleted", hostOf(d.URL), n)
	}
	return nil
}

func hostOf(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	if i := strings.IndexByte(u, '/'); i >= 0 {
		u = u[:i]
	}
	return u
}

type progressReader struct {
	r   io.Reader
	add func(int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.add(int64(n))
	}
	return n, err
}

// installFile puts a checked download in place: a file renamed to its
// target, an archive's kept files into a new folder renamed over the old.
func installFile(d modelpack.Download, part, dir string) error {
	target := filepath.Join(dir, d.Target)
	if d.Archive == "" {
		return os.Rename(part, target)
	}
	staging := target + ".new"
	os.RemoveAll(staging)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return err
	}
	var err error
	if d.Archive == "zip" {
		err = unzipKept(part, staging, d.Keep)
	} else {
		err = untarKept(part, staging, d.Keep)
	}
	if err != nil {
		os.RemoveAll(staging)
		return err
	}
	os.RemoveAll(target)
	return os.Rename(staging, target)
}

// kept reports whether an archive member is wanted, by its base name.
func kept(name string, keep []string) bool {
	base := path.Base(strings.ReplaceAll(name, "\\", "/"))
	for _, k := range keep {
		if ok, _ := path.Match(k, base); ok {
			return true
		}
	}
	return false
}

func untarKept(file, dir string, keep []string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	n := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if !kept(h.Name, keep) {
			continue
		}
		out := filepath.Join(dir, path.Base(h.Name))
		switch h.Typeflag {
		case tar.TypeReg:
			if err := writeFrom(out, tr, 0o755); err != nil {
				return err
			}
			n++
		case tar.TypeSymlink: // libllama.so -> libllama.so.1: the name loaded is a link
			if err := os.Symlink(path.Base(h.Linkname), out); err != nil {
				return err
			}
		}
	}
	if n == 0 {
		return errors.New("no libraries in the archive")
	}
	return nil
}

func unzipKept(file, dir string, keep []string) error {
	zr, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer zr.Close()
	n := 0
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() || !kept(zf.Name, keep) {
			continue
		}
		r, err := zf.Open()
		if err != nil {
			return err
		}
		err = writeFrom(filepath.Join(dir, path.Base(strings.ReplaceAll(zf.Name, "\\", "/"))), r, 0o755)
		r.Close()
		if err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return errors.New("no libraries in the archive")
	}
	return nil
}

func writeFrom(file string, r io.Reader, mode os.FileMode) error {
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(r, 1<<30))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
