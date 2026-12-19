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
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/cachecleanup"
	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func testCachePNG(t *testing.T, shade byte) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: shade, G: 0x66, B: 0xcc, A: 0xff})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func ageCacheFiles(t *testing.T, paths ...string) {
	t.Helper()
	old := time.Now().Add(-2 * cachecleanup.GracePeriod)
	for _, path := range paths {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWindowsCleanCacheRemovesUnreferencedFiles(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	images := storage.NewImageStore(root)
	appIcons := storage.NewAppIconStore(root)
	fileIcons := storage.NewFileIconStore(root)

	keptImage, err := images.StorePNG(testCachePNG(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindImage, Content: keptImage.FileName}); err != nil {
		t.Fatal(err)
	}
	orphanImage, err := images.StorePNG(testCachePNG(t, 2))
	if err != nil {
		t.Fatal(err)
	}
	recentImage, err := images.StorePNG(testCachePNG(t, 3))
	if err != nil {
		t.Fatal(err)
	}

	keptAppIcon, err := appIcons.StorePNG(testCachePNG(t, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureApp(ctx, `C:\Apps\Keep.exe`, "Keep", &keptAppIcon); err != nil {
		t.Fatal(err)
	}
	orphanAppIcon, err := appIcons.StorePNG(testCachePNG(t, 5))
	if err != nil {
		t.Fatal(err)
	}

	keptFileIcon, err := fileIcons.StorePNG(testCachePNG(t, 6))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertFileIcon(ctx, ".keep", keptFileIcon); err != nil {
		t.Fatal(err)
	}
	orphanFileIcon, err := fileIcons.StorePNG(testCachePNG(t, 7))
	if err != nil {
		t.Fatal(err)
	}

	ageCacheFiles(t,
		images.OriginPath(keptImage.FileName), images.ThumbPath(keptImage.FileName),
		images.OriginPath(orphanImage.FileName), images.ThumbPath(orphanImage.FileName),
		appIcons.Path(keptAppIcon), appIcons.Path(orphanAppIcon),
		fileIcons.Path(keptFileIcon), fileIcons.Path(orphanFileIcon),
	)

	runtime := &windowsClipboardRuntime{
		service:  &clipboard.Service{DB: db, Images: images},
		appIcons: appIcons, fileIcons: fileIcons, cacheNow: time.Now,
	}
	files, freed, err := runtime.cleanCache(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if files != 4 || freed <= 0 {
		t.Fatalf("cleanCache removed %d files (%d bytes), want 4 files", files, freed)
	}
	for _, path := range []string{
		images.OriginPath(keptImage.FileName), images.ThumbPath(keptImage.FileName),
		images.OriginPath(recentImage.FileName), images.ThumbPath(recentImage.FileName),
		appIcons.Path(keptAppIcon), fileIcons.Path(keptFileIcon),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("referenced or recent cache file was removed: %s: %v", path, err)
		}
	}
	for _, path := range []string{
		images.OriginPath(orphanImage.FileName), images.ThumbPath(orphanImage.FileName),
		appIcons.Path(orphanAppIcon), fileIcons.Path(orphanFileIcon),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unreferenced cache file still exists: %s: %v", path, err)
		}
	}

	runtime.cacheNow = func() time.Time { return time.Now().Add(2 * cachecleanup.GracePeriod) }
	if files, _, err := runtime.cleanCache(ctx); err != nil || files != 2 {
		t.Fatalf("cleanCache after grace period = %d, %v; want 2, nil", files, err)
	}
}

func TestWindowsCacheCleanupLoopRunsAtStartupPeriodicallyAndGuarded(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	images := storage.NewImageStore(root)
	runtime := &windowsClipboardRuntime{
		service:  &clipboard.Service{DB: db, Images: images},
		cacheNow: time.Now,
	}

	startup, err := images.StorePNG(testCachePNG(t, 8))
	if err != nil {
		t.Fatal(err)
	}
	ageCacheFiles(t, images.OriginPath(startup.FileName), images.ThumbPath(startup.FileName))
	done := startWindowsCacheCleanupLoop(ctx, runtime, 10*time.Millisecond)
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("cache cleanup loop did not stop")
		}
	})
	waitWindowsCacheGone(t, images.OriginPath(startup.FileName))
	waitWindowsCacheGone(t, images.ThumbPath(startup.FileName))

	runtime.dataMu.Lock()
	guarded, err := images.StorePNG(testCachePNG(t, 9))
	if err != nil {
		runtime.dataMu.Unlock()
		t.Fatal(err)
	}
	ageCacheFiles(t, images.OriginPath(guarded.FileName), images.ThumbPath(guarded.FileName))
	time.Sleep(40 * time.Millisecond)
	if _, err := os.Stat(images.OriginPath(guarded.FileName)); err != nil {
		runtime.dataMu.Unlock()
		t.Fatalf("cache cleanup ran while data was locked: %v", err)
	}
	runtime.dataMu.Unlock()
	waitWindowsCacheGone(t, images.OriginPath(guarded.FileName))
	waitWindowsCacheGone(t, images.ThumbPath(guarded.FileName))

	periodic, err := images.StorePNG(testCachePNG(t, 10))
	if err != nil {
		t.Fatal(err)
	}
	ageCacheFiles(t, images.OriginPath(periodic.FileName), images.ThumbPath(periodic.FileName))
	waitWindowsCacheGone(t, images.OriginPath(periodic.FileName))
	waitWindowsCacheGone(t, images.ThumbPath(periodic.FileName))
}

func waitWindowsCacheGone(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("cache cleanup did not remove %s", path)
}
