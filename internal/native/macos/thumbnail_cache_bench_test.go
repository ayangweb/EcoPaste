//go:build darwin

package macos

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/ebitengine/purego/objc"
)

func thumbnailBenchmarkPath(b *testing.B) string {
	b.Helper()
	source := image.NewRGBA(image.Rect(0, 0, 300, 200))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		b.Fatal(err)
	}
	path := filepath.Join(b.TempDir(), "thumb.png")
	if err := os.WriteFile(path, encoded.Bytes(), 0o644); err != nil {
		b.Fatal(err)
	}
	return path
}

func BenchmarkLoadThumbnailCached(b *testing.B) {
	onMain(func() {
		resetThumbnailCache()
		defer resetThumbnailCache()
		path := thumbnailBenchmarkPath(b)
		loadThumbnail(path)
		b.ReportAllocs()
		for b.Loop() {
			loadThumbnail(path)
		}
	})
}

func BenchmarkLoadImageUncached(b *testing.B) {
	onMain(func() {
		path := thumbnailBenchmarkPath(b)
		b.ReportAllocs()
		for b.Loop() {
			pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
			loadImage(path)
			pool.Send(sel("drain"))
		}
	})
}
