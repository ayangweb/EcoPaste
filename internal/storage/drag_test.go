package storage

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDragStoreWriteCreatesStagedFile(t *testing.T) {
	root := t.TempDir()
	store := NewDragStore(root)
	path, err := store.Write("图片 2026-12-15 10.30.45.png", []byte("png"))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != root {
		t.Errorf("staged path %q is not under %q", path, root)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "png" {
		t.Errorf("staged bytes = %q, want %q", data, "png")
	}
}

func TestDragStoreWriteKeepsNamesDistinct(t *testing.T) {
	root := t.TempDir()
	store := NewDragStore(root)
	first, err := store.Write("图片.png", []byte("first"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Write("图片.png", []byte("second"))
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("two drags share %q, so the second replaces the first", first)
	}
	if data, err := os.ReadFile(first); err != nil || string(data) != "first" {
		t.Errorf("first drag file = %q, %v", data, err)
	}
	if data, err := os.ReadFile(second); err != nil || string(data) != "second" {
		t.Errorf("second drag file = %q, %v", data, err)
	}
}

func TestDragStoreWriteRejectsEmptyInput(t *testing.T) {
	store := NewDragStore(t.TempDir())
	if _, err := store.Write("", []byte("data")); err == nil {
		t.Error("empty name was written")
	}
	if _, err := store.Write("image.png", nil); err == nil {
		t.Error("empty data was written")
	}
}

func TestDragStoreRemoveStaleKeepsFreshFiles(t *testing.T) {
	root := t.TempDir()
	store := NewDragStore(root)
	stale, err := store.Write("stale.png", []byte("old"))
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := store.Write("fresh.png", []byte("new"))
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	removed, err := store.RemoveStale(time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Errorf("removed %d files, want 1", removed)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale drag file survived: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("fresh drag file was removed: %v", err)
	}
}

func TestDragStoreRemoveStaleIgnoresMissingDirectory(t *testing.T) {
	store := NewDragStore(filepath.Join(t.TempDir(), "missing"))
	removed, err := store.RemoveStale(time.Now(), time.Hour)
	if err != nil {
		t.Fatalf("missing directory reported an error: %v", err)
	}
	if removed != 0 {
		t.Errorf("removed %d files from a missing directory", removed)
	}
}

func TestDragStoreKeepsStagedFilesPrivate(t *testing.T) {
	root := t.TempDir()
	store := NewDragStore(root)
	path, err := store.Write("secret.png", []byte("png"))
	if err != nil {
		t.Fatal(err)
	}
	if dir, err := os.Stat(root); err != nil || dir.Mode().Perm() != 0o700 {
		t.Errorf("staging directory mode = %v, want 0700", dir.Mode().Perm())
	}
	if file, err := os.Stat(path); err != nil || file.Mode().Perm() != 0o600 {
		t.Errorf("staged file mode = %v, want 0600", file.Mode().Perm())
	}
}

func TestDragRootIsPerUser(t *testing.T) {
	root := DragRoot()
	if !strings.Contains(root, strconv.Itoa(os.Getuid())) {
		t.Errorf("drag root %q is not per-user (missing uid %d); local users would share staged clipboard content", root, os.Getuid())
	}
}
