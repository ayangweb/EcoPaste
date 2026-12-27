package database

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenMigratesV2SchemaAndMarksIndexedImages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clipboard.db")
	schemaV2, err := os.ReadFile(filepath.Join("testdata", "schema-v2.0.0.sql"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", databaseURI(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(string(schemaV2)); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec("PRAGMA user_version = 2"); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	const timestamp = "2026-12-15T00:00:00.000000000Z"
	rows := []struct {
		id, kind   string
		searchText any
	}{
		{"img-text", "image", "receipt total 42"},
		{"img-null", "image", nil},
		{"img-blank", "image", "   "},
		{"text-row", "text", "plain text"},
	}
	for _, row := range rows {
		if _, err := raw.Exec(`INSERT INTO clipboard_items
			(id, kind, content, content_hash, search_text, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			row.id, row.kind, row.id+".png", "hash-"+row.id, row.searchText, timestamp, timestamp); err != nil {
			raw.Close()
			t.Fatal(err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := Open(path)
	if err != nil {
		t.Fatalf("open v2 database: %v", err)
	}
	ctx := context.Background()
	var version int
	if err := db.sql.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Fatalf("schema version = %d, want %d", version, schemaVersion)
	}
	for id, want := range map[string]bool{
		"img-text": true, "img-null": false, "img-blank": false, "text-row": false,
	} {
		got, err := db.ImageOCRIndexed(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("ImageOCRIndexed(%q) = %v, want %v", id, got, want)
		}
	}
	unindexed, err := db.UnindexedImages(ctx, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(unindexed) != 2 || unindexed[0].ID != "img-blank" || unindexed[1].ID != "img-null" {
		t.Fatalf("unindexed after migration = %+v", unindexed)
	}
	assertSearchIntegrity(t, db)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen migrated database: %v", err)
	}
	reopened.Close()
}

func TestOpenSnapshotAcceptsReleasedSchemaVersions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clipboard.db")
	schemaV2, err := os.ReadFile(filepath.Join("testdata", "schema-v2.0.0.sql"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", databaseURI(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(string(schemaV2)); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec("PRAGMA user_version = 2"); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	raw.Close()

	snapshot, err := OpenSnapshot(context.Background(), path)
	if err != nil {
		t.Fatalf("open v2 snapshot: %v", err)
	}
	snapshot.Close()
	raw2, err := sql.Open("sqlite", databaseURI(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw2.Exec("PRAGMA user_version = 99"); err != nil {
		raw2.Close()
		t.Fatal(err)
	}
	raw2.Close()
	if snapshot, err := OpenSnapshot(context.Background(), path); err == nil {
		snapshot.Close()
		t.Fatal("opened unsupported schema version snapshot")
	}
}
