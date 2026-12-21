package database

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"
)

func insertAt(t *testing.T, db *DB, content string, createdAt time.Time) string {
	t.Helper()
	item := testItem(KindText, content, content)
	item.CreatedAt = createdAt
	item.UpdatedAt = createdAt
	id, _, err := db.Upsert(context.Background(), item)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestCleanupHistoryByRetentionKeepsProtectedItems(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	old := now.Add(-48 * time.Hour)
	cutoff := now.Add(-24 * time.Hour)

	plain := insertAt(t, db, "old plain", old)
	favorite := insertAt(t, db, "old favorite", old)
	pinned := insertAt(t, db, "old pinned", old)
	recent := insertAt(t, db, "recent", now)
	if _, err := db.ToggleFavorite(ctx, favorite); err != nil {
		t.Fatal(err)
	}
	if _, err := db.TogglePinned(ctx, pinned); err != nil {
		t.Fatal(err)
	}

	result, err := db.CleanupHistory(ctx, &cutoff, 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed != 1 {
		t.Errorf("removed = %d, want 1", result.Removed)
	}
	for id, want := range map[string]bool{plain: false, favorite: true, pinned: true, recent: true} {
		item, err := db.FindByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if (item != nil) != want {
			t.Errorf("item %s exists = %v, want %v", id, item != nil, want)
		}
	}
}

func TestCleanupHistoryByMaxCount(t *testing.T) {
	db := openTestDB(t)
	now := time.Now().UTC()
	ids := []string{
		insertAt(t, db, "one", now.Add(-3*time.Hour)),
		insertAt(t, db, "two", now.Add(-2*time.Hour)),
		insertAt(t, db, "three", now.Add(-time.Hour)),
	}
	result, err := db.CleanupHistory(context.Background(), nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed != 2 {
		t.Errorf("removed = %d, want 2", result.Removed)
	}
	item, err := db.FindByID(context.Background(), ids[2])
	if err != nil {
		t.Fatal(err)
	}
	if item == nil {
		t.Error("newest item was removed")
	}
}

func TestClearHistoryOptionallyKeepsFavoritesAndPinned(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	plain := insertAt(t, db, "plain", now)
	favorite := insertAt(t, db, "favorite", now)
	pinned := insertAt(t, db, "pinned", now)
	if _, err := db.ToggleFavorite(ctx, favorite); err != nil {
		t.Fatal(err)
	}
	if _, err := db.TogglePinned(ctx, pinned); err != nil {
		t.Fatal(err)
	}

	result, err := db.ClearHistory(ctx, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed != 1 {
		t.Errorf("removed = %d, want 1", result.Removed)
	}
	for id, want := range map[string]bool{plain: false, favorite: true, pinned: true} {
		item, err := db.FindByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if (item != nil) != want {
			t.Errorf("item %s exists = %v, want %v", id, item != nil, want)
		}
	}

	if _, err := db.ClearHistory(ctx, true, true); err != nil {
		t.Fatal(err)
	}
	page, err := db.Page(ctx, Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 {
		t.Errorf("remaining = %d, want 0", page.Total)
	}
}

func TestCleanupReturnsImageFiles(t *testing.T) {
	db := openTestDB(t)
	now := time.Now().UTC()
	item := &Item{Kind: KindImage, Content: "abc123.png", CreatedAt: now.Add(-48 * time.Hour)}
	item.UpdatedAt = item.CreatedAt
	if _, _, err := db.Upsert(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	cutoff := now.Add(-24 * time.Hour)
	result, err := db.CleanupHistory(context.Background(), &cutoff, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.ImageFiles) != 1 || result.ImageFiles[0] != "abc123.png" {
		t.Errorf("image files = %v", result.ImageFiles)
	}
}

func TestHistoryStorageBytesCountsHistoryIndexesAndFTS(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	before, err := db.HistoryStorageBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for index := range 20 {
		insertAt(t, db, strings.Repeat("x", 200)+strconv.Itoa(index), time.Now().UTC())
	}
	after, err := db.HistoryStorageBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after-before < 20*200 {
		t.Errorf("history bytes increased by %d, want at least content bytes %d", after-before, 20*200)
	}
}

func TestHistoryStorageBytesIgnoresUnrelatedTables(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	before, err := db.HistoryStorageBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.conn().ExecContext(ctx, `CREATE TABLE unrelated (id INTEGER PRIMARY KEY, data BLOB)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.conn().ExecContext(ctx, `INSERT INTO unrelated(data) VALUES (zeroblob(200000))`); err != nil {
		t.Fatal(err)
	}
	withUnrelated, err := db.HistoryStorageBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if withUnrelated != before {
		t.Fatalf("history bytes changed from %d to %d after unrelated table write", before, withUnrelated)
	}
	for index := range 50 {
		insertAt(t, db, strings.Repeat("x", 500)+strconv.Itoa(index), time.Now().UTC())
	}
	after, err := db.HistoryStorageBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after <= withUnrelated {
		t.Fatalf("history bytes = %d, want increase from %d", after, withUnrelated)
	}
}

func TestCleanupCandidatesAreOldestUnprotectedFirst(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	old := insertAt(t, db, "old", now.Add(-3*time.Hour))
	favorite := insertAt(t, db, "favorite", now.Add(-2*time.Hour))
	newest := insertAt(t, db, "newest", now.Add(-time.Hour))
	if _, err := db.ToggleFavorite(ctx, favorite); err != nil {
		t.Fatal(err)
	}

	candidates, err := db.CleanupCandidates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 2 || candidates[0].ID != old || candidates[1].ID != newest {
		t.Fatalf("candidates = %+v, want oldest first without favorite", candidates)
	}
	for _, candidate := range candidates {
		if candidate.Bytes <= 0 {
			t.Errorf("candidate %q has %d bytes", candidate.ID, candidate.Bytes)
		}
	}
}

func TestDeleteOldestUnprotected(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	oldest := insertAt(t, db, "oldest", now.Add(-3*time.Hour))
	middle := insertAt(t, db, "middle", now.Add(-2*time.Hour))
	newest := insertAt(t, db, "newest", now.Add(-time.Hour))

	result, err := db.DeleteOldestUnprotected(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed != 2 {
		t.Errorf("removed = %d, want 2", result.Removed)
	}
	for id, want := range map[string]bool{oldest: false, middle: false, newest: true} {
		item, err := db.FindByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if (item != nil) != want {
			t.Errorf("item %s exists = %v, want %v", id, item != nil, want)
		}
	}
}
