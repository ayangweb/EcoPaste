//go:build darwin

package macos

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// resetIconImageCache releases every cached image. Tests call it between
// cases so one test cannot observe another test's decoded icons.
func resetIconImageCache() {
	iconImageCache.Clear()
}

func TestLoadIconImageCachesByPath(t *testing.T) {
	resetIconImageCache()
	t.Cleanup(resetIconImageCache)

	source := image.NewRGBA(image.Rect(0, 0, 24, 24))
	source.Set(0, 0, color.RGBA{A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "icon.png")
	if err := os.WriteFile(path, encoded.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	first := loadIconImage(path)
	if first == 0 {
		t.Fatal("loadIconImage returned no image")
	}
	if second := loadIconImage(path); second != first {
		t.Fatalf("second load = %v, want cached %v", second, first)
	}
	if missing := loadIconImage(""); missing != 0 {
		t.Fatalf("empty path = %v, want 0", missing)
	}
}
