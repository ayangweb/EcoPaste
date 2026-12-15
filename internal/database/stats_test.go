package database

import (
	"context"
	"testing"
)

func TestStatsCountsItemsByKind(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	for _, item := range []*Item{
		testItem(KindText, "first", "first"),
		testItem(KindText, "second", "second"),
		testItem(KindImage, "image.png", ""),
		testItem(KindFiles, "/tmp/file.txt", ""),
	} {
		if _, _, err := db.Upsert(ctx, item); err != nil {
			t.Fatal(err)
		}
	}

	stats, err := db.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.SchemaVersion != schemaVersion {
		t.Errorf("schema version = %d, want %d", stats.SchemaVersion, schemaVersion)
	}
	if stats.Total != 4 || stats.Text != 2 || stats.Image != 1 || stats.Files != 1 {
		t.Errorf("stats = %+v", stats)
	}
}
