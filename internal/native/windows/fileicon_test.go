//go:build windows

package windows

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestFileIconPNGForFileAndFolder(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "report.txt")
	if err := os.WriteFile(filePath, []byte("report"), 0o644); err != nil {
		t.Fatal(err)
	}
	folderPath := filepath.Join(root, "folder")
	if err := os.Mkdir(folderPath, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"file": filePath, "folder": folderPath} {
		t.Run(name, func(t *testing.T) {
			data := FileIconPNG(path)
			if len(data) == 0 {
				t.Fatalf("FileIconPNG(%q) returned no data", path)
			}
			config, err := png.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("decode icon: %v", err)
			}
			if config.Width != fileIconPixels || config.Height != fileIconPixels {
				t.Fatalf("icon size = %dx%d, want %d", config.Width, config.Height, fileIconPixels)
			}
		})
	}
	if data := FileIconPNG("  "); len(data) != 0 {
		t.Fatalf("blank path returned %d bytes", len(data))
	}
}
