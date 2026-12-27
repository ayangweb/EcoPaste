//go:build windows

package desktopapp

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func testFileIconPNG(t *testing.T) []byte {
	t.Helper()
	edge := storage.FileIconMaxEdge
	img := image.NewNRGBA(image.Rect(0, 0, edge, edge))
	img.Set(1, 1, color.NRGBA{R: 0x40, G: 0x90, B: 0xe0, A: 0xff})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestWindowsFileIconCachePersistsAndSurvivesSourceRemoval(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	icons := storage.NewFileIconStore(filepath.Join(root, "resources"))
	cache := newWindowsFileIconCache(db, icons)
	calls := 0
	cache.load = func(string) []byte {
		calls++
		return testFileIconPNG(t)
	}
	ctx := context.Background()
	source := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(source, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	iconPath := cache.Path(ctx, source, false)
	if iconPath == "" {
		t.Fatal("live file returned no icon path")
	}
	if calls != 1 {
		t.Fatalf("icon load calls = %d, want 1", calls)
	}
	if _, err := os.Stat(iconPath); err != nil {
		t.Fatalf("stored icon missing: %v", err)
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}

	reopened := newWindowsFileIconCache(db, storage.NewFileIconStore(filepath.Join(root, "resources")))
	reopened.load = func(string) []byte {
		t.Error("deleted source was extracted again instead of using the cached icon")
		return nil
	}
	if got := reopened.Path(ctx, source, false); got != iconPath {
		t.Fatalf("cached icon path = %q, want %q", got, iconPath)
	}
}

func TestWindowsFileIconCacheMissingFileDoesNotPoisonType(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	icons := storage.NewFileIconStore(filepath.Join(root, "resources"))
	cache := newWindowsFileIconCache(db, icons)
	calls := 0
	cache.load = func(string) []byte {
		calls++
		return testFileIconPNG(t)
	}
	ctx := context.Background()
	missing := filepath.Join(root, "deleted.png")
	if got := cache.Path(ctx, missing, false); got != "" {
		t.Fatalf("missing file returned icon path %q", got)
	}
	live := filepath.Join(root, "live.png")
	if err := os.WriteFile(live, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := cache.Path(ctx, live, false); got == "" {
		t.Fatal("existing file with the same type lost its icon after a missing file")
	}
	if calls != 1 {
		t.Fatalf("icon load calls = %d, want 1", calls)
	}
}

func TestWindowsFileIconCacheSharesDocumentTypeAndSeparatesPerFileIcons(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	icons := storage.NewFileIconStore(filepath.Join(root, "resources"))
	cache := newWindowsFileIconCache(db, icons)
	ctx := context.Background()
	pngs := map[string][]byte{}
	calls := 0
	cache.load = func(path string) []byte {
		calls++
		return pngs[filepath.Base(path)]
	}
	for i, name := range []string{"a.txt", "b.txt", "first.exe", "second.exe"} {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		pixel := color.NRGBA{R: uint8((i + 1) * 40), G: 0x80, B: 0x40, A: 0xff}
		pngs[name] = testFileIconPNGColor(t, pixel)
	}
	textIcon := cache.Path(ctx, filepath.Join(root, "a.txt"), false)
	if textIcon == "" {
		t.Fatal("first text file returned no icon")
	}
	if got := cache.Path(ctx, filepath.Join(root, "b.txt"), false); got != textIcon {
		t.Fatalf("second text file icon = %q, want shared type icon %q", got, textIcon)
	}
	if calls != 1 {
		t.Fatalf("icon load calls after two text files = %d, want 1", calls)
	}
	firstIcon := cache.Path(ctx, filepath.Join(root, "first.exe"), false)
	secondIcon := cache.Path(ctx, filepath.Join(root, "second.exe"), false)
	if firstIcon == "" || secondIcon == "" {
		t.Fatalf("executable icons = %q, %q; want both present", firstIcon, secondIcon)
	}
	if firstIcon == secondIcon {
		t.Fatalf("two executables share icon %q; per-file icons must be cached by path", firstIcon)
	}
	if calls != 3 {
		t.Fatalf("icon load calls after two executables = %d, want 3", calls)
	}
	if key := windowsFileIconCacheKey(filepath.Join(root, "FIRST.EXE"), false); key != "path:"+strings.ToLower(filepath.Join(root, "FIRST.EXE")) {
		t.Fatalf("executable cache key = %q, want a lower-cased path key", key)
	}
	if key := windowsFileIconCacheKey(filepath.Join(root, "a.txt"), false); key != ".txt" {
		t.Fatalf("text cache key = %q, want .txt", key)
	}
}

func TestWindowsFileIconCacheExtractionFailureOnlyCachesPerFileKey(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	icons := storage.NewFileIconStore(filepath.Join(root, "resources"))
	cache := newWindowsFileIconCache(db, icons)
	ctx := context.Background()
	broken := filepath.Join(root, "broken.png")
	live := filepath.Join(root, "live.png")
	brokenExe := filepath.Join(root, "broken.exe")
	liveExe := filepath.Join(root, "live.exe")
	for _, path := range []string{broken, live, brokenExe, liveExe} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	cache.load = func(path string) []byte {
		calls++
		if strings.HasPrefix(filepath.Base(path), "broken") {
			return nil
		}
		return testFileIconPNG(t)
	}
	if got := cache.Path(ctx, broken, false); got != "" {
		t.Fatalf("failed extraction returned icon %q", got)
	}
	if got := cache.Path(ctx, live, false); got == "" {
		t.Fatal("failed extraction of one file poisoned the shared type key")
	}
	if got := cache.Path(ctx, brokenExe, false); got != "" {
		t.Fatalf("failed executable extraction returned icon %q", got)
	}
	if got := cache.Path(ctx, brokenExe, false); got != "" {
		t.Fatalf("cached executable failure returned icon %q", got)
	}
	afterFailureRetry := calls
	if got := cache.Path(ctx, liveExe, false); got == "" {
		t.Fatal("another executable of the same type lost its icon")
	}
	if calls != afterFailureRetry+1 {
		t.Fatalf("live executable load calls = %d, want %d", calls, afterFailureRetry+1)
	}
}

func testFileIconPNGColor(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	edge := storage.FileIconMaxEdge
	img := image.NewNRGBA(image.Rect(0, 0, edge, edge))
	img.Set(1, 1, c)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestWindowsHistoryUsesCachedFileIcons(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	icons := storage.NewFileIconStore(filepath.Join(dir, "resources"))
	cache := newWindowsFileIconCache(db, icons)
	cache.load = func(string) []byte { return testFileIconPNG(t) }
	ctx := context.Background()
	source := filepath.Join(dir, "photo.png")
	writeFilePreviewPNG(t, source, 2, 3)
	types := "f"
	entry := &database.Item{Kind: database.KindFiles, Content: encodeTestFilePaths([]string{source}), FileTypes: &types}
	if _, _, err := db.Upsert(ctx, entry); err != nil {
		t.Fatal(err)
	}
	history := &windowsHistory{db: db, store: store, images: storage.NewImageStore(filepath.Join(dir, "resources")), fileIcons: cache}
	page, err := history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("list = %+v, err=%v", page, err)
	}
	item := page.Items[0]
	if len(item.Files) != 1 || item.Files[0].IconPath == "" {
		t.Fatalf("row files = %+v, want cached icon path", item.Files)
	}
	if _, err := os.Stat(item.Files[0].IconPath); err != nil {
		t.Fatalf("row file icon missing: %v", err)
	}
	preview, err := history.Preview(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if preview.FileList == nil || len(preview.FileList.Files) != 1 ||
		preview.FileList.Files[0].IconPath != item.Files[0].IconPath {
		t.Fatalf("preview file icon = %+v, want %q", preview.FileList, item.Files[0].IconPath)
	}
}

func TestWindowsCapturePrecachesFileIcons(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	images := storage.NewImageStore(filepath.Join(dir, "resources"))
	icons := storage.NewFileIconStore(filepath.Join(dir, "resources"))
	cache := newWindowsFileIconCache(db, icons)
	var mu sync.Mutex
	calls := 0
	cache.load = func(string) []byte {
		mu.Lock()
		calls++
		mu.Unlock()
		return testFileIconPNG(t)
	}
	source := &fakeClipboardSource{}
	source.count.Store(1)
	runtime := newWindowsClipboardRuntime(
		db, images, store, sourceapp.NewPolicy(), source, &fakeClipboardWriter{source: source}, time.Hour, time.Hour, cache, nil, nil,
	)
	defer runtime.stop()
	filePath := filepath.Join(t.TempDir(), "captured.txt")
	if err := os.WriteFile(filePath, []byte("captured"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	source.set(clipboard.Payload{Files: []string{filePath}}, clipboard.SourceApp{ID: `C:\Windows\notepad.exe`, Name: "notepad"})
	if captured, err := runtime.watcher.Poll(ctx); err != nil || !captured {
		t.Fatalf("Poll() = %v, %v; want captured", captured, err)
	}
	mu.Lock()
	loadCalls := calls
	mu.Unlock()
	if loadCalls != 1 {
		t.Fatalf("icon loads at capture = %d, want 1", loadCalls)
	}
	name, ok, err := db.FileIcon(ctx, ".txt")
	if err != nil || !ok || !icons.Exists(name) {
		t.Fatalf("captured file icon = %q, stored=%t, err=%v", name, ok, err)
	}
}
