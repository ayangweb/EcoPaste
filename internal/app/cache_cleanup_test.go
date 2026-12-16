package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestCleanCacheKeepsRecentFiles(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	images := storage.NewImageStore(root)
	stored, err := images.StorePNG(testPNGBytes(t, 16, 16, 1))
	if err != nil {
		t.Fatal(err)
	}
	runtime := &clipboardRuntime{
		db: db, images: images,
		appIcons: storage.NewAppIconStore(root), fileIcons: storage.NewFileIconStore(root),
	}
	if files, _, err := runtime.cleanCache(ctx); err != nil || files != 0 {
		t.Fatalf("cleanCache on a recent file = %d, %v; want 0, nil", files, err)
	}
	if _, err := os.Stat(images.OriginPath(stored.FileName)); err != nil {
		t.Fatalf("recent cache file was removed: %v", err)
	}
	old := time.Now().Add(-2 * cacheCleanupGracePeriod)
	for _, path := range []string{images.OriginPath(stored.FileName), images.ThumbPath(stored.FileName)} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if files, _, err := runtime.cleanCache(ctx); err != nil || files != 2 {
		t.Fatalf("cleanCache on an old file = %d, %v; want 2, nil", files, err)
	}
}

func TestCleanCacheKeepsAlternateFormatImage(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	images := storage.NewImageStore(root)
	stored, err := images.StorePNG(testPNGBytes(t, 16, 16, 4))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Upsert(ctx, &database.Item{
		Kind:    database.KindFiles,
		Content: "/tmp/a",
		Formats: []database.ItemFormat{{Kind: database.FormatImage, Content: stored.FileName}},
	}); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * cacheCleanupGracePeriod)
	for _, path := range []string{images.OriginPath(stored.FileName), images.ThumbPath(stored.FileName)} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	runtime := &clipboardRuntime{
		db: db, images: images,
		appIcons: storage.NewAppIconStore(root), fileIcons: storage.NewFileIconStore(root),
	}
	if files, _, err := runtime.cleanCache(ctx); err != nil || files != 0 {
		t.Fatalf("cleanCache on referenced alternate image = %d, %v; want 0, nil", files, err)
	}
	if _, err := os.Stat(images.OriginPath(stored.FileName)); err != nil {
		t.Fatalf("referenced alternate image was removed: %v", err)
	}
}

func TestCacheCleanupLoopRunsAtStartupAndPeriodically(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	images := storage.NewImageStore(root)
	runtime := &clipboardRuntime{
		db: db, images: images,
		appIcons: storage.NewAppIconStore(root), fileIcons: storage.NewFileIconStore(root),
	}

	stored, err := images.StorePNG(testPNGBytes(t, 16, 16, 2))
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * cacheCleanupGracePeriod)
	for _, path := range []string{images.OriginPath(stored.FileName), images.ThumbPath(stored.FileName)} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	done := startCacheCleanupLoop(ctx, runtime, 10*time.Millisecond)
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("cache cleanup loop did not stop")
		}
	})
	waitForCacheFileGone(t, images.OriginPath(stored.FileName), "startup")
	waitForCacheFileGone(t, images.ThumbPath(stored.FileName), "startup")

	next, err := images.StorePNG(testPNGBytes(t, 16, 16, 3))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{images.OriginPath(next.FileName), images.ThumbPath(next.FileName)} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	waitForCacheFileGone(t, images.OriginPath(next.FileName), "periodic")
	waitForCacheFileGone(t, images.ThumbPath(next.FileName), "periodic")

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cache cleanup loop did not stop")
	}
}

func waitForCacheFileGone(t *testing.T, path, label string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("%s cache cleanup did not remove %s", label, path)
}
