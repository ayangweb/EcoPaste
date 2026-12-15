package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// TestPrepareInstalledLegacyData is a manual verification hook. Point
// ECOPASTE_LEGACY_SOURCE at a copy of an installed 1.x environment root
// (the directory containing db, config, state and resources).
func TestPrepareInstalledLegacyData(t *testing.T) {
	source := os.Getenv("ECOPASTE_LEGACY_SOURCE")
	if source == "" {
		t.Skip("set ECOPASTE_LEGACY_SOURCE to verify an installed 1.x data root")
	}
	root := t.TempDir()
	copyLegacyTree(t, source, root)
	paths := &storage.Paths{
		Base: root, Bootstrap: filepath.Join(root, "bootstrap"), Root: root,
		DB:        filepath.Join(root, "db"),
		Resources: filepath.Join(root, "resources"),
		Config:    filepath.Join(root, "config"),
		State:     filepath.Join(root, "state"),
		Logs:      filepath.Join(root, "logs"),
	}
	if err := os.MkdirAll(paths.Logs, 0o755); err != nil {
		t.Fatalf("create logs: %v", err)
	}

	prepareLegacyStorage(context.Background(), paths)

	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatalf("open real migrated database: %v", err)
	}
	defer db.Close()
	page, err := db.Page(context.Background(), database.Query{Limit: 100})
	if err != nil {
		t.Fatalf("page real migrated database: %v", err)
	}
	if len(page.Items) == 0 {
		t.Fatal("real migration imported no items")
	}
	marker, err := readLegacyMarker(paths)
	if err != nil {
		t.Fatalf("read marker: %v", err)
	}
	if marker.Status != "done" || marker.Items != page.Total {
		t.Fatalf("marker = %+v, page total = %d", marker, page.Total)
	}
}

func copyLegacyTree(t *testing.T, source, target string) {
	t.Helper()
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatalf("create target: %v", err)
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	for _, entry := range entries {
		src := filepath.Join(source, entry.Name())
		dst := filepath.Join(target, entry.Name())
		if entry.IsDir() {
			copyLegacyTree(t, src, dst)
			continue
		}
		input, err := os.Open(src)
		if err != nil {
			t.Fatalf("open %s: %v", src, err)
		}
		info, err := input.Stat()
		if err != nil {
			input.Close()
			t.Fatalf("stat %s: %v", src, err)
		}
		output, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode())
		if err != nil {
			input.Close()
			t.Fatalf("create %s: %v", dst, err)
		}
		if _, err := io.Copy(output, input); err != nil {
			output.Close()
			input.Close()
			t.Fatalf("copy %s: %v", src, err)
		}
		output.Close()
		input.Close()
	}
}
