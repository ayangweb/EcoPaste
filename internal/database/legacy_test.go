package database

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

func createLegacyFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "legacy-1.1.0.sql"))
	if err != nil {
		t.Fatalf("read legacy fixture: %v", err)
	}
	path := filepath.Join(t.TempDir(), "clipboard.db")
	db, err := sql.Open("sqlite", databaseURI(path))
	if err != nil {
		t.Fatalf("open legacy fixture: %v", err)
	}
	if _, err := db.Exec(string(data)); err != nil {
		db.Close()
		t.Fatalf("apply legacy fixture: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close legacy fixture: %v", err)
	}
	return path
}

func TestInspectLegacyDatabase(t *testing.T) {
	ctx := context.Background()
	path := createLegacyFixture(t)
	legacy, stats, err := InspectLegacyDatabase(ctx, path)
	if err != nil {
		t.Fatalf("inspect legacy database: %v", err)
	}
	if !legacy {
		t.Fatal("fixture was not detected as legacy")
	}
	if stats.Items != 4 || stats.Apps != 2 || stats.Groups != 1 || stats.FileIcons != 2 {
		t.Fatalf("stats = %+v", stats)
	}
	if stats.Images != 1 || stats.Files != 1 || stats.Texts != 2 {
		t.Fatalf("kind stats = %+v", stats)
	}
}

func TestImportLegacyDatabase(t *testing.T) {
	ctx := context.Background()
	source := createLegacyFixture(t)
	target := filepath.Join(t.TempDir(), "v2", "clipboard.db")

	imported, err := ImportLegacyDatabase(ctx, source, target, []string{"com.example.editor"})
	if err != nil {
		t.Fatalf("import legacy database: %v", err)
	}
	if imported.Items != 4 || imported.Apps != 2 || imported.Groups != 1 || imported.FileIcons != 2 {
		t.Fatalf("imported stats = %+v", imported)
	}
	if imported.Warnings != 0 {
		t.Fatalf("warnings = %d", imported.Warnings)
	}

	db, err := Open(target)
	if err != nil {
		t.Fatalf("open imported database: %v", err)
	}
	defer db.Close()

	var version int
	if err := db.sql.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read imported schema version: %v", err)
	}
	if version != schemaVersion {
		t.Fatalf("schema version = %d, want %d", version, schemaVersion)
	}

	page, err := db.Page(ctx, Query{Limit: 10})
	if err != nil {
		t.Fatalf("page imported items: %v", err)
	}
	if len(page.Items) != 4 || page.Total != 4 {
		t.Fatalf("page = %+v", page)
	}

	urlItem, err := db.FindByID(ctx, "item-url")
	if err != nil {
		t.Fatalf("find imported url: %v", err)
	}
	if urlItem == nil || !urlItem.IsFavorite || urlItem.Note == nil || *urlItem.Note != "favorite link" {
		t.Fatalf("url item = %+v", urlItem)
	}
	if urlItem.GroupID == nil || *urlItem.GroupID != "group-a" {
		t.Fatalf("url group = %+v", urlItem.GroupID)
	}
	wantTime := time.Date(2026, 12, 12, 13, 46, 11, 300023000, time.UTC)
	if !urlItem.CreatedAt.Equal(wantTime) {
		t.Fatalf("created at = %s, want %s", urlItem.CreatedAt, wantTime)
	}

	imageItem, err := db.FindByID(ctx, "item-image")
	if err != nil {
		t.Fatalf("find imported image: %v", err)
	}
	if imageItem == nil || !imageItem.IsPinned || imageItem.Width == nil || *imageItem.Width != 100 {
		t.Fatalf("image item = %+v", imageItem)
	}
	if imageItem.CreatedAt.Nanosecond() != 0 {
		t.Fatalf("legacy six-digit time was not normalized: %s", imageItem.CreatedAt)
	}

	search, err := db.Page(ctx, Query{Keyword: "hello migration", Limit: 10})
	if err != nil {
		t.Fatalf("search imported items: %v", err)
	}
	if len(search.Items) != 1 || search.Items[0].ID != "item-text" {
		t.Fatalf("search page = %+v", search.Items)
	}

	permissions, err := db.ListSourceAppPermissions(ctx)
	if err != nil {
		t.Fatalf("list imported permissions: %v", err)
	}
	want := sourceapp.Permission{AppID: "com.example.editor", Mode: sourceapp.ModeBlockCapture, Origin: sourceapp.OriginUser}
	if len(permissions) != 1 || permissions[0] != want {
		t.Fatalf("permissions = %+v", permissions)
	}

	// The importer must never mutate the installed 1.x database.
	var sourceVersion, sourceItems int
	if err := openQuery(ctx, source, "PRAGMA user_version", &sourceVersion); err != nil {
		t.Fatalf("read source version: %v", err)
	}
	if err := openQuery(ctx, source, "SELECT COUNT(*) FROM clipboard_items", &sourceItems); err != nil {
		t.Fatalf("count source items: %v", err)
	}
	if sourceVersion != 0 || sourceItems != 4 {
		t.Fatalf("source changed: version=%d items=%d", sourceVersion, sourceItems)
	}
}

func TestIsLegacyDatabaseRejectsCurrentSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clipboard.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("open current database: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close current database: %v", err)
	}
	legacy, err := IsLegacyDatabase(path)
	if err != nil {
		t.Fatalf("inspect current database: %v", err)
	}
	if legacy {
		t.Fatal("current 2.0 database was detected as legacy")
	}
}

func openQuery(ctx context.Context, path, query string, target any) error {
	db, err := sql.Open("sqlite", databaseURI(path)+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	return db.QueryRowContext(ctx, query).Scan(target)
}
