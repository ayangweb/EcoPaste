package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func formatByKind(formats []ItemFormat) map[Format]string {
	out := make(map[Format]string, len(formats))
	for _, format := range formats {
		out[format.Kind] = format.Content
	}
	return out
}

func TestOpenMigratesVersion2Database(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "db", "clipboard.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := db.Upsert(ctx, &Item{Kind: KindText, Content: "kept before upgrade"})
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
	if _, err := raw.ExecContext(ctx, `DROP TABLE clipboard_item_formats`); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.ExecContext(ctx, `PRAGMA user_version = 2`); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	migrated, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer migrated.Close()
	stats, err := migrated.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.SchemaVersion != 3 {
		t.Fatalf("schema version = %d, want 3", stats.SchemaVersion)
	}
	kept, err := migrated.FindByID(ctx, id)
	if err != nil || kept == nil || kept.Content != "kept before upgrade" {
		t.Fatalf("existing item after migration = %+v, %v", kept, err)
	}
	item := &Item{
		Kind:    KindText,
		Content: "after upgrade",
		Formats: []ItemFormat{{Kind: FormatText, Content: "alternate"}},
	}
	newID, _, err := migrated.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	got, err := migrated.FindByID(ctx, newID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || !slices.Equal(got.Formats, item.Formats) {
		t.Fatalf("formats after migration = %+v", got)
	}
}

func TestItemFormatsPersistMergeAndCascade(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	item := testItem(KindText, "rich", "rich")
	item.Formats = []ItemFormat{
		{Kind: FormatRTF, Content: `{\rtf1 rich}`},
		{Kind: FormatImage, Content: "alt.png"},
	}
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	got, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || !slices.Equal(got.Formats, []ItemFormat{
		{Kind: FormatImage, Content: "alt.png"},
		{Kind: FormatRTF, Content: `{\rtf1 rich}`},
	}) {
		t.Fatalf("stored formats = %+v", got)
	}

	repeatID, deduplicated, err := db.Upsert(ctx, &Item{
		Kind: KindText, Content: "rich",
		Formats: []ItemFormat{{Kind: FormatHTML, Content: "<b>rich</b>"}, {Kind: FormatRTF, Content: "updated"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !deduplicated || repeatID != id {
		t.Fatalf("dedupe id = %q duplicate = %t, want %q", repeatID, deduplicated, id)
	}
	got, err = db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	formats := formatByKind(got.Formats)
	if len(formats) != 3 || formats[FormatHTML] != "<b>rich</b>" ||
		formats[FormatRTF] != "updated" || formats[FormatImage] != "alt.png" {
		t.Fatalf("merged formats = %+v", formats)
	}

	if _, _, err := db.Upsert(ctx, &Item{Kind: KindImage, Content: "primary.png"}); err != nil {
		t.Fatal(err)
	}
	imageFiles, err := db.ImageFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"primary.png", "alt.png"} {
		if _, ok := imageFiles[name]; !ok {
			t.Errorf("ImageFiles is missing %q: %v", name, imageFiles)
		}
	}
	if refs := got.ImageRefs(); !slices.Equal(refs, []string{"alt.png"}) {
		t.Errorf("image refs = %v", refs)
	}

	if err := db.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	var formatsLeft int
	if err := db.conn().QueryRowContext(ctx,
		"SELECT COUNT(*) FROM clipboard_item_formats WHERE item_id = ?", id).Scan(&formatsLeft); err != nil {
		t.Fatal(err)
	}
	if formatsLeft != 0 {
		t.Errorf("cascade left %d formats", formatsLeft)
	}
}

func TestCleanupHandlesAlternateImageFilesAndFormats(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	item := &Item{
		Kind:      KindFiles,
		Content:   "/tmp/a\n/tmp/b",
		Formats:   []ItemFormat{{Kind: FormatImage, Content: "alt.png"}, {Kind: FormatText, Content: "caption"}},
		CreatedAt: now.Add(-48 * time.Hour),
	}
	item.UpdatedAt = item.CreatedAt
	if _, _, err := db.Upsert(ctx, item); err != nil {
		t.Fatal(err)
	}
	candidates, err := db.CleanupCandidates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || !slices.Equal(candidates[0].ImageFiles, []string{"alt.png"}) {
		t.Fatalf("candidates = %+v", candidates)
	}
	if candidates[0].Bytes < int64(len("/tmp/a\n/tmp/b")+len("alt.png")+len("caption")) {
		t.Errorf("candidate bytes = %d", candidates[0].Bytes)
	}
	cutoff := now.Add(-24 * time.Hour)
	result, err := db.CleanupHistory(ctx, &cutoff, 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed != 1 || !slices.Equal(result.ImageFiles, []string{"alt.png"}) {
		t.Fatalf("cleanup result = %+v", result)
	}
	var formatsLeft int
	if err := db.conn().QueryRowContext(ctx, "SELECT COUNT(*) FROM clipboard_item_formats").Scan(&formatsLeft); err != nil {
		t.Fatal(err)
	}
	if formatsLeft != 0 {
		t.Errorf("cleanup left %d formats", formatsLeft)
	}
}

func TestHistoryStorageBytesCountsAlternateFormats(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	before, err := db.HistoryStorageBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for index := range 20 {
		id, _, err := db.Upsert(ctx, &Item{
			Kind:    KindText,
			Content: "item " + strconv.Itoa(index),
			Formats: []ItemFormat{{Kind: FormatHTML, Content: strings.Repeat("y", 200) + strconv.Itoa(index)}},
		})
		if err != nil || id == "" {
			t.Fatalf("upsert item %d: id=%q err=%v", index, id, err)
		}
	}
	after, err := db.HistoryStorageBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after-before < 20*200 {
		t.Errorf("history bytes increased by %d, want at least format bytes %d", after-before, 20*200)
	}
}

func TestMergeBackupCopiesFormats(t *testing.T) {
	current := openTestDB(t)
	backup := openTestDB(t)
	ctx := context.Background()
	id, _, err := backup.Upsert(ctx, &Item{
		ID:      "backup-formats",
		Kind:    KindFiles,
		Content: "/tmp/a",
		Formats: []ItemFormat{{Kind: FormatImage, Content: "alt.png"}, {Kind: FormatText, Content: "caption"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := current.MergeBackup(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	if result.Items != 1 {
		t.Fatalf("merge result = %+v", result)
	}
	got, err := current.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || !slices.Equal(got.Formats, []ItemFormat{
		{Kind: FormatImage, Content: "alt.png"},
		{Kind: FormatText, Content: "caption"},
	}) {
		t.Fatalf("merged formats = %+v", got)
	}
}
