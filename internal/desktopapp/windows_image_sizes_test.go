//go:build windows

package desktopapp

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writeTestPNG(t *testing.T, path string, width, height int) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestFileImageSizeCacheReusesAndInvalidates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "picture.png")
	writeTestPNG(t, path, 10, 20)

	cache := newFileImageSizeCache()
	origDecode := cache.decode
	calls := 0
	cache.decode = func(path string) (int, int, bool) {
		calls++
		return origDecode(path)
	}

	if width, height, ok := cache.Size(path); !ok || width != 10 || height != 20 {
		t.Fatalf("first size = %dx%d ok=%v", width, height, ok)
	}
	if width, height, ok := cache.Size(path); !ok || width != 10 || height != 20 {
		t.Fatalf("cached size = %dx%d ok=%v", width, height, ok)
	}
	if calls != 1 {
		t.Fatalf("decode calls = %d, want 1", calls)
	}

	writeTestPNG(t, path, 30, 40)
	if width, height, ok := cache.Size(path); !ok || width != 30 || height != 40 {
		t.Fatalf("updated size = %dx%d ok=%v", width, height, ok)
	}
	if calls != 2 {
		t.Fatalf("decode calls after update = %d, want 2", calls)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := cache.Size(path); ok {
		t.Fatal("missing file reported a size")
	}
	if cache.entries.Len() != 0 {
		t.Fatalf("cache entries = %d, want 0", cache.entries.Len())
	}
	writeTestPNG(t, path, 10, 20)
	if width, height, ok := cache.Size(path); !ok || width != 10 || height != 20 {
		t.Fatalf("recreated size = %dx%d ok=%v", width, height, ok)
	}
	if calls != 3 {
		t.Fatalf("decode calls after recreate = %d, want 3", calls)
	}
}
