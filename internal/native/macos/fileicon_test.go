//go:build darwin

package macos

import (
	"bytes"
	"image/png"
	"os"
	"testing"
)

func TestFileIconPNGCapsPixels(t *testing.T) {
	path := "/System/Applications/Notes.app"
	if _, err := os.Stat(path); err != nil {
		t.Skip("Notes.app is not installed")
	}
	data := FileIconPNG(path)
	if len(data) == 0 {
		t.Fatal("icon is empty")
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode icon: %v", err)
	}
	if config.Width > iconPixels || config.Height > iconPixels {
		t.Fatalf("icon = %dx%d, want at most %dpx", config.Width, config.Height, iconPixels)
	}
	// Cached icons skip the resize pass when their PNG is already 8-bit
	// RGBA, so the renderer must keep emitting that shape.
	if data[24] != 8 || data[25] != 6 {
		t.Fatalf("icon PNG depth/color = %d/%d, want 8-bit truecolor with alpha", data[24], data[25])
	}
}
