//go:build windows

package clipboard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
)

func TestDetectTextSubKindRecognizesQuotedWindowsPath(t *testing.T) {
	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := DetectTextSubKind(`"` + file + `"`); !ok || got != database.SubPath {
		t.Fatalf("DetectTextSubKind(quoted path) = (%q, %v), want (%q, true)", got, ok, database.SubPath)
	}
	if _, ok := DetectTextSubKind(`"` + filepath.Join(t.TempDir(), "missing.txt") + `"`); ok {
		t.Fatal("quoted missing path was classified as a path")
	}
}
