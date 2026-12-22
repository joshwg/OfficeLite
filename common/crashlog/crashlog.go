// Package crashlog keeps a short report of a panic that brings down a
// window: the panic, its stack, the version and the time, in a per-user
// Crashes directory. A program started from the Finder or a desktop
// launcher has nowhere to print its stack, so without this a crash leaves
// no trace at all. Only the newest limits.CrashLogKeep reports are kept.
package crashlog

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"officelite/common/limits"
	"officelite/common/version"
)

// Dir is the Crashes directory: ~/Library/Caches/OfficeLite/Crashes on
// macOS, %LOCALAPPDATA%\OfficeLite\Crashes on Windows,
// ~/.cache/OfficeLite/Crashes on Linux. Tests point it elsewhere.
var Dir = func() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "OfficeLite", "Crashes")
}

// Write saves a report of panic val, with stack (debug.Stack() taken in
// the deferred function that recovered it), for app ("WordLite",
// "ExcelLite"), and returns its path. It is called on the way down, so it
// never panics.
func Write(app string, val any, stack []byte) (path string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("crash report: %v", r)
		}
	}()
	dir := Dir()
	if dir == "" {
		return "", fmt.Errorf("crash report: no cache directory")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	t := time.Now()
	// Time to the nanosecond and the pid: two reports never share a name.
	path = filepath.Join(dir, fmt.Sprintf("%s-%s-%d.txt", app, t.Format("20060102-150405.000000000"), os.Getpid()))
	report := fmt.Sprintf("%s crashed\n%s, %s/%s, %s\n\npanic: %v\n\n%s", app, version.String(), runtime.GOOS, runtime.GOARCH,
		t.Format(time.RFC3339), val, stack)
	if err := os.WriteFile(path, []byte(report), 0o600); err != nil {
		return "", err
	}
	prune(dir)
	return path, nil
}

// prune deletes all but the newest limits.CrashLogKeep reports in dir.
// Names sort by time, as they start with the app and a timestamp, so
// each app's reports are counted together.
func prune(dir string) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, de := range des {
		if !de.IsDir() && strings.HasSuffix(de.Name(), ".txt") {
			names = append(names, de.Name())
		}
	}
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(stamp(a), stamp(b)) })
	for len(names) > limits.CrashLogKeep {
		if err := os.Remove(filepath.Join(dir, names[0])); err != nil && !os.IsNotExist(err) {
			log.Printf("remove old crash report: %v", err)
		}
		names = names[1:]
	}
}

// stamp is a report name's timestamp part, for sorting across apps.
func stamp(name string) string {
	if i := strings.IndexByte(name, '-'); i >= 0 {
		return name[i+1:]
	}
	return name
}
