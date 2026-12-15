package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/boundedcache"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestFileIconCacheReusesType(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	firstPath := filepath.Join(dir, "report.PDF")
	secondPath := filepath.Join(dir, "notes.pdf")
	for _, path := range []string{firstPath, secondPath} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store := storage.NewFileIconStore(filepath.Join(dir, "resources"))
	cache := newFileIconCache(db, store)
	calls := 0
	cache.load = func(string) []byte {
		calls++
		return testPNG(t)
	}

	first := cache.Path(ctx, firstPath, false)
	second := cache.Path(ctx, secondPath, false)
	if calls != 1 {
		t.Errorf("load called %d times, want 1", calls)
	}
	if first == "" || first != second {
		t.Errorf("icon paths = %q, %q", first, second)
	}
	if _, err := os.Stat(first); err != nil {
		t.Errorf("cached icon missing: %v", err)
	}
	iconFile, ok, err := db.FileIcon(ctx, ".pdf")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || iconFile != filepath.Base(first) {
		t.Errorf("database icon = %q, ok = %v", iconFile, ok)
	}
}

func TestFileIconCacheHandlesDirectoriesAndMissingFiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	store := storage.NewFileIconStore(filepath.Join(dir, "resources"))
	cache := newFileIconCache(db, store)
	calls := 0
	cache.load = func(string) []byte {
		calls++
		return testPNG(t)
	}
	subdirs := []string{filepath.Join(dir, "folder"), filepath.Join(dir, "other")}
	for _, subdir := range subdirs {
		if err := os.Mkdir(subdir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	first := cache.Path(ctx, subdirs[0], true)
	second := cache.Path(ctx, subdirs[1], true)
	if first == "" || first != second {
		t.Errorf("directory icon paths = %q, %q", first, second)
	}
	if calls != 1 {
		t.Errorf("load calls = %d, want 1", calls)
	}
	if got := cache.Path(ctx, filepath.Join(dir, "missing.pdf"), false); got != "" {
		t.Errorf("missing file icon = %q", got)
	}
	if calls != 1 {
		t.Errorf("missing path should not load an icon")
	}
}

func TestFileIconCachePreservesIconAfterSourceDisappears(t *testing.T) {
	for _, directory := range []bool{false, true} {
		name := "file"
		if directory {
			name = "directory"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			db, err := database.Open(filepath.Join(root, "clipboard.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			path := filepath.Join(root, "report.pdf")
			if directory {
				err = os.Mkdir(path, 0o755)
			} else {
				err = os.WriteFile(path, []byte("x"), 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
			store := storage.NewFileIconStore(filepath.Join(root, "resources"))
			cache := newFileIconCache(db, store)
			calls := 0
			load := func(string) []byte {
				calls++
				return testPNG(t)
			}
			cache.load = load
			first := cache.Path(ctx, path, directory)
			if first == "" {
				t.Fatal("initial file icon was not stored")
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if got := cache.Path(ctx, path, directory); got != first {
				t.Errorf("in-memory missing source icon = %q, want %q", got, first)
			}
			reopened := newFileIconCache(db, store)
			reopened.load = load
			if got := reopened.Path(ctx, path, directory); got != first {
				t.Errorf("persisted missing source icon = %q, want %q", got, first)
			}
			if calls != 1 {
				t.Errorf("load calls = %d, want 1", calls)
			}
		})
	}
}

func TestFileIconCacheMissingSourceDoesNotCacheGenericIcon(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := storage.NewFileIconStore(filepath.Join(root, "resources"))
	cache := newFileIconCache(db, store)
	calls := 0
	cache.load = func(string) []byte {
		calls++
		return testPNG(t)
	}
	path := filepath.Join(root, "report.pdf")
	if got := cache.Path(ctx, path, false); got != "" {
		t.Errorf("uncached missing source icon = %q", got)
	}
	if calls != 0 {
		t.Fatalf("missing source loaded %d icons", calls)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	first := cache.Path(ctx, path, false)
	if first == "" || calls != 1 {
		t.Fatalf("restored source icon = %q, load calls = %d", first, calls)
	}
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got := cache.Path(ctx, path, false); got != "" {
		t.Errorf("missing source and cache icon = %q", got)
	}
	if calls != 1 {
		t.Fatalf("missing source loaded replacement icon; load calls = %d", calls)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := cache.Path(ctx, path, false); got == "" || calls != 2 {
		t.Errorf("restored source and cache icon = %q, load calls = %d", got, calls)
	}
}

func TestFileIconCacheKey(t *testing.T) {
	cases := []struct {
		path string
		dir  bool
		want string
	}{
		{"/tmp/Report.PDF", false, ".pdf"},
		{"/tmp/Makefile", false, "Makefile"},
		{"/tmp/folder", true, "<dir>"},
	}
	for _, tc := range cases {
		if got := fileIconCacheKey(tc.path, tc.dir); got != tc.want {
			t.Errorf("key(%q, %v) = %q, want %q", tc.path, tc.dir, got, tc.want)
		}
	}
}

func TestFileIconCacheEvictsOldestResult(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := storage.NewFileIconStore(filepath.Join(dir, "resources"))
	cache := newFileIconCache(db, store)
	cache.files = boundedcache.New[string, string](2, nil)
	calls := 0
	cache.load = func(string) []byte {
		calls++
		return nil
	}
	paths := []string{filepath.Join(dir, "Makefile"), filepath.Join(dir, "LICENSE"), filepath.Join(dir, "README")}
	for _, path := range paths {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		cache.Path(ctx, path, false)
	}
	if got := cache.files.Len(); got != 2 {
		t.Fatalf("cache holds %d results, want 2", got)
	}
	// Makefile was evicted, so asking for it again must not reuse a stale
	// in-memory answer.
	cache.Path(ctx, paths[0], false)
	if calls != 4 {
		t.Errorf("load calls = %d, want 4", calls)
	}
}

// A capture and a history page resolve icons from different goroutines. One
// slow AppKit extraction must not delay an unrelated file type, which is why
// the cache lock only covers the map and never the load.
func TestFileIconCacheResolvesOtherKeysWhileLoading(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := storage.NewFileIconStore(filepath.Join(dir, "resources"))
	cache := newFileIconCache(db, store)

	slow := filepath.Join(dir, "slow.pdf")
	fast := filepath.Join(dir, "fast.md")
	for _, path := range []string{slow, fast} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	started := make(chan struct{})
	release := make(chan struct{})
	cache.load = func(path string) []byte {
		if path == slow {
			close(started)
			<-release
		}
		return testPNG(t)
	}

	slowDone := make(chan struct{})
	go func() {
		defer close(slowDone)
		cache.Path(ctx, slow, false)
	}()
	<-started

	fastDone := make(chan struct{})
	go func() {
		defer close(fastDone)
		cache.Path(ctx, fast, false)
	}()
	select {
	case <-fastDone:
	case <-time.After(5 * time.Second):
		close(release)
		<-slowDone
		t.Fatal("second file type waited for the first file type's icon")
	}
	close(release)
	<-slowDone
}
