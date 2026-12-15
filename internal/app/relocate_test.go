package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyTreeHonorsCanceledContext(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "data.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	dst := filepath.Join(t.TempDir(), "target")
	err := copyTree(ctx, src, dst, nil, make([]byte, copyBufferSize))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("copyTree error = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("target exists after canceled copy: %v", err)
	}
}

func TestCopyTreeCopiesNestedContents(t *testing.T) {
	src := t.TempDir()
	data := []byte("one shared buffer")
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first.txt", "nested/second.txt"} {
		if err := os.WriteFile(filepath.Join(src, filepath.FromSlash(name)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, "skip.txt"), []byte("skip"), 0o644); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(t.TempDir(), "target")
	if err := copyTree(context.Background(), src, dst, func(name string) bool {
		return name == "skip.txt"
	}, make([]byte, copyBufferSize)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first.txt", "nested/second.txt"} {
		got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(data) {
			t.Fatalf("%s = %q, want %q", name, got, data)
		}
	}
	if _, err := os.Stat(filepath.Join(dst, "skip.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("skipped file copied: %v", err)
	}
}
