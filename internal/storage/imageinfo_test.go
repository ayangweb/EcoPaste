package storage

import (
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestImagePixelSizeReadsRegisteredFormats(t *testing.T) {
	imageData := image.NewRGBA(image.Rect(0, 0, 7, 5))
	imageData.Set(0, 0, color.RGBA{R: 255, A: 255})

	cases := []struct {
		name string
		ext  string
		save func(*os.File) error
	}{
		{"png", ".png", func(file *os.File) error { return png.Encode(file, imageData) }},
		{"jpeg", ".jpg", func(file *os.File) error { return jpeg.Encode(file, imageData, nil) }},
		{"gif", ".gif", func(file *os.File) error { return gif.Encode(file, imageData, nil) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "image"+tc.ext)
			file, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := tc.save(file); err != nil {
				file.Close()
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
			width, height, ok := ImagePixelSize(path)
			if !ok || width != 7 || height != 5 {
				t.Fatalf("ImagePixelSize = %d, %d, %v; want 7, 5, true", width, height, ok)
			}
		})
	}
}

func TestImagePixelSizeRejectsUnreadableInput(t *testing.T) {
	if _, _, ok := ImagePixelSize(""); ok {
		t.Error("empty path reported an image size")
	}
	if _, _, ok := ImagePixelSize(filepath.Join(t.TempDir(), "missing.png")); ok {
		t.Error("missing file reported an image size")
	}
	path := filepath.Join(t.TempDir(), "invalid.png")
	if err := os.WriteFile(path, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := ImagePixelSize(path); ok {
		t.Error("invalid file reported an image size")
	}
	dir := t.TempDir()
	if _, _, ok := ImagePixelSize(dir); ok {
		t.Error("directory reported an image size")
	}
}
