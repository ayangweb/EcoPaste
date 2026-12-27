//go:build windows

package windows

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestAppIconPNGRejectsMissingPath(t *testing.T) {
	if got := AppIconPNG(""); got != nil {
		t.Fatalf("AppIconPNG(empty) returned %d bytes", len(got))
	}
	if got := AppIconPNG(filepath.Join(t.TempDir(), "missing.exe")); got != nil {
		t.Fatalf("AppIconPNG(missing) returned %d bytes", len(got))
	}
}

func TestAppIconPNGExtractsSystemIcon(t *testing.T) {
	root := os.Getenv("WINDIR")
	if root == "" {
		t.Skip("WINDIR is not set")
	}
	data := AppIconPNG(filepath.Join(root, "System32", "shell32.dll"))
	if len(data) == 0 {
		t.Fatal("AppIconPNG(shell32.dll) returned no data")
	}
	icon, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode icon PNG: %v", err)
	}
	bounds := icon.Bounds()
	if bounds.Dx() != appIconPixels || bounds.Dy() != appIconPixels {
		t.Fatalf("icon size = %dx%d, want %dx%d", bounds.Dx(), bounds.Dy(), appIconPixels, appIconPixels)
	}
	opaque := false
	for y := bounds.Min.Y; y < bounds.Max.Y && !opaque; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, alpha := icon.At(x, y).RGBA()
			if alpha > 0 {
				opaque = true
				break
			}
		}
	}
	if !opaque {
		t.Fatal("extracted icon is fully transparent")
	}
}
