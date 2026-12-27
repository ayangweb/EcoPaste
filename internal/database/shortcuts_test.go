package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenUpgradesItemShortcutsSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clipboard.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	itemID, _, err := db.Upsert(ctx, testItem(KindText, "kept", "kept"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`DROP INDEX idx_clipboard_items_shortcut`,
		`ALTER TABLE clipboard_items DROP COLUMN shortcut`,
		`DROP TABLE schema_migrations`,
		`PRAGMA user_version = 2`,
	} {
		if _, err := raw.Exec(statement); err != nil {
			raw.Close()
			t.Fatalf("%s: %v", statement, err)
		}
	}
	raw.Close()

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var version int
	if err := reopened.conn().QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Fatalf("schema version = %d, want %d", version, schemaVersion)
	}
	item, err := reopened.FindByID(ctx, itemID)
	if err != nil || item == nil || item.Shortcut != "" {
		t.Fatalf("migrated item = %+v, %v", item, err)
	}
	if err := reopened.SetItemShortcut(ctx, itemID, "Alt+1"); err != nil {
		t.Fatal(err)
	}
}

func TestSetItemShortcutPreservesUpdatedAtAndEnforcesUniqueness(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	first, _, err := db.Upsert(ctx, &Item{Kind: KindText, Content: "first", Summary: strPtr("first summary")})
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := db.Upsert(ctx, &Item{Kind: KindText, Content: "second", CreatedAt: time.Now().Add(-time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	before, err := db.FindByID(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	if err := db.SetItemShortcut(ctx, first, "Alt+1"); err != nil {
		t.Fatal(err)
	}
	after, err := db.FindByID(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if after.Shortcut != "Alt+1" {
		t.Fatalf("shortcut = %q", after.Shortcut)
	}
	if !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("updated_at changed: %v -> %v", before.UpdatedAt, after.UpdatedAt)
	}
	if err := db.SetItemShortcut(ctx, second, "Alt+1"); err == nil {
		t.Fatal("duplicate shortcut was accepted")
	} else if !IsItemShortcutUniqueViolation(err) {
		t.Fatalf("duplicate error = %v, want unique violation", err)
	}
	if err := db.SetItemShortcut(ctx, first, ""); err != nil {
		t.Fatal(err)
	}
	cleared, err := db.FindByID(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Shortcut != "" {
		t.Fatalf("cleared shortcut = %q", cleared.Shortcut)
	}
	if err := db.SetItemShortcut(ctx, second, "Alt+1"); err != nil {
		t.Fatalf("reusing cleared shortcut: %v", err)
	}
	if err := db.SetItemShortcut(ctx, "missing", "Alt+2"); err != sql.ErrNoRows {
		t.Fatalf("missing item error = %v", err)
	}
}

func TestItemShortcutsListsLabelsAndPageCarriesShortcut(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	first, _, err := db.Upsert(ctx, &Item{Kind: KindText, Content: "content one", Summary: strPtr("summary one")})
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := db.Upsert(ctx, &Item{Kind: KindText, Content: "  content two  "})
	if err != nil {
		t.Fatal(err)
	}
	image, _, err := db.Upsert(ctx, &Item{Kind: KindImage, Content: "image.png"})
	if err != nil {
		t.Fatal(err)
	}
	for id, key := range map[string]string{first: "Alt+1", second: "Alt+2", image: "Alt+3"} {
		if err := db.SetItemShortcut(ctx, id, key); err != nil {
			t.Fatal(err)
		}
	}
	shortcuts, err := db.ItemShortcuts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(shortcuts) != 3 {
		t.Fatalf("shortcuts = %+v", shortcuts)
	}
	byID := map[string]ItemShortcut{}
	for _, item := range shortcuts {
		byID[item.ID] = item
	}
	if byID[first].Label != "summary one" || byID[second].Label != "content two" || byID[image].Label != "" {
		t.Errorf("labels = %+v", byID)
	}
	page, err := db.Page(ctx, Query{Filter: "text"})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, item := range page.Items {
		seen[item.ID] = item.Shortcut
	}
	if seen[first] != "Alt+1" || seen[second] != "Alt+2" {
		t.Errorf("page shortcuts = %v", seen)
	}
}

func strPtr(value string) *string { return &value }
