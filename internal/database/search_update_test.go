package database

import (
	"context"
	"database/sql"
	"testing"
)

func TestMetadataUpdatesDoNotRewriteSearchIndex(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	note := "searchable note"
	item := testItem(KindText, "searchable body", "searchable body")
	item.Note = &note
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	group, err := db.CreateGroup(ctx, "group")
	if err != nil {
		t.Fatal(err)
	}
	operations := []struct {
		name string
		run  func() error
	}{
		{"reuse", func() error { _, _, err := db.Upsert(ctx, item); return err }},
		{"favorite", func() error { _, err := db.ToggleFavorite(ctx, id); return err }},
		{"pinned", func() error { _, err := db.TogglePinned(ctx, id); return err }},
		{"mark-favorite", func() error { return db.MarkFavorite(ctx, id) }},
		{"group", func() error { return db.SetGroup(ctx, id, &group.ID) }},
		{"same-note", func() error { return db.SetNote(ctx, id, &note) }},
		{"same-search-text", func() error {
			_, err := db.sql.ExecContext(ctx, "UPDATE clipboard_items SET search_text = search_text WHERE id = ?", id)
			return err
		}},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			before := databaseInteger(t, db.sql, "SELECT total_changes()")
			if err := operation.run(); err != nil {
				t.Fatal(err)
			}
			if changed := databaseInteger(t, db.sql, "SELECT total_changes()") - before; changed != 1 {
				t.Fatalf("SQLite changed %d rows, want only the history row", changed)
			}
			assertSearchCount(t, db, "searchable", 1)
			assertSearchIntegrity(t, db)
		})
	}
}

func TestSearchIndexTracksIndexedValuesAndRowID(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	note := "oldnote"
	item := testItem(KindText, "oldbody", "oldbody")
	item.Note = &note
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	note = "newnote"
	if err := db.SetNote(ctx, id, &note); err != nil {
		t.Fatal(err)
	}
	assertSearchCount(t, db, "oldnote", 0)
	assertSearchCount(t, db, "newnote", 1)
	assertSearchIntegrity(t, db)
	for _, note := range []*string{nil, new(string), nil} {
		if err := db.SetNote(ctx, id, note); err != nil {
			t.Fatal(err)
		}
		assertSearchCount(t, db, "newnote", 0)
		assertSearchIntegrity(t, db)
	}
	if _, err := db.sql.ExecContext(ctx, "UPDATE clipboard_items SET search_text = ? WHERE id = ?", "newbody", id); err != nil {
		t.Fatal(err)
	}
	assertSearchCount(t, db, "oldbody", 0)
	assertSearchCount(t, db, "newbody", 1)
	assertSearchIntegrity(t, db)
	// All three aliases update the external-content row key, even though
	// only rowid appears in the trigger condition.
	for _, alias := range []string{"rowid", "oid", "_rowid_"} {
		if _, err := db.sql.ExecContext(ctx, "UPDATE clipboard_items SET "+alias+" = "+alias+" + 100 WHERE id = ?", id); err != nil {
			t.Fatal(err)
		}
		var indexedID, contentID int64
		if err := db.sql.QueryRowContext(ctx,
			"SELECT rowid FROM clipboard_items_fts WHERE clipboard_items_fts MATCH 'newbody'").Scan(&indexedID); err != nil {
			t.Fatal(err)
		}
		if err := db.sql.QueryRowContext(ctx, "SELECT rowid FROM clipboard_items WHERE id = ?", id).Scan(&contentID); err != nil {
			t.Fatal(err)
		}
		if indexedID != contentID {
			t.Fatalf("%s: indexed rowid = %d, content rowid = %d", alias, indexedID, contentID)
		}
		assertSearchCount(t, db, "newbody", 1)
		assertSearchIntegrity(t, db)
	}
	if _, err := db.sql.ExecContext(ctx, "UPDATE clipboard_items SET search_text = NULL WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	assertSearchCount(t, db, "newbody", 0)
	assertSearchIntegrity(t, db)
}

func databaseInteger(t *testing.T, db *sql.DB, query string) int64 {
	t.Helper()
	var value int64
	if err := db.QueryRow(query).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func assertSearchCount(t *testing.T, db *DB, keyword string, want int64) {
	t.Helper()
	var count int64
	if err := db.sql.QueryRow("SELECT COUNT(*) FROM clipboard_items_fts WHERE clipboard_items_fts MATCH ?", keyword).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != want {
		t.Fatalf("search %q returned %d rows, want %d", keyword, count, want)
	}
}

func assertSearchIntegrity(t *testing.T, db *DB) {
	t.Helper()
	if _, err := db.sql.Exec("INSERT INTO clipboard_items_fts(clipboard_items_fts, rank) VALUES ('integrity-check', 1)"); err != nil {
		t.Fatalf("FTS integrity check: %v", err)
	}
}
