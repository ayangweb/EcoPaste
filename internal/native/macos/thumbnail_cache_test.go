//go:build darwin

package macos

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// resetThumbnailCache releases every cached thumbnail. Tests call it between
// cases so one test cannot observe another test's decoded images.
func resetThumbnailCache() {
	thumbnailCache.Clear()
}

func TestLoadThumbnailCachesByPath(t *testing.T) {
	onMain(func() {
		resetThumbnailCache()
		t.Cleanup(resetThumbnailCache)

		dir := t.TempDir()
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 30, 20))); err != nil {
			t.Fatal(err)
		}
		write := func(name string) string {
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, encoded.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			return path
		}

		path := write("first.png")
		first := loadThumbnail(path)
		if first == 0 {
			t.Fatal("loadThumbnail returned no image")
		}
		if second := loadThumbnail(path); second != first {
			t.Fatalf("second load = %v, want cached %v", second, first)
		}
		if missing := loadThumbnail(filepath.Join(dir, "missing.png")); missing != 0 {
			t.Fatalf("missing path = %v, want 0", missing)
		}
		if empty := loadThumbnail(""); empty != 0 {
			t.Fatalf("empty path = %v, want 0", empty)
		}

		paths := make([]string, thumbnailCacheLimit+2)
		paths[0] = path
		for index := 1; index < len(paths); index++ {
			paths[index] = write(fmt.Sprintf("%03d.png", index))
		}
		for _, item := range paths {
			loadThumbnail(item)
		}
		if got := thumbnailCache.Len(); got != thumbnailCacheLimit {
			t.Fatalf("cache size = %d; want %d", got, thumbnailCacheLimit)
		}
		if _, ok := thumbnailCache.Get(paths[0]); ok {
			t.Fatal("oldest thumbnail was not evicted")
		}
		if _, ok := thumbnailCache.Get(paths[len(paths)-1]); !ok {
			t.Fatal("newest thumbnail was not cached")
		}
	})
}
