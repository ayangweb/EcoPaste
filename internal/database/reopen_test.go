package database

import (
	"context"
	"path/filepath"
	"testing"
)

func TestReopenSwitchesLiveConnection(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	first, err := Open(filepath.Join(dir, "first.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if _, _, err := first.Upsert(ctx, &Item{Kind: KindText, Content: "first"}); err != nil {
		t.Fatal(err)
	}
	second, err := Open(filepath.Join(dir, "second.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := second.Upsert(ctx, &Item{Kind: KindText, Content: "second"}); err != nil {
		t.Fatal(err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}

	if err := first.Reopen(filepath.Join(dir, "second.db")); err != nil {
		t.Fatal(err)
	}
	counts, err := first.Counts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Items != 1 || counts.Text != 1 {
		t.Fatalf("counts after reopen = %+v", counts)
	}
	page, err := first.Page(ctx, Query{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("page after reopen = %+v", page)
	}
	item, err := first.FindByID(ctx, page.Items[0].ID)
	if err != nil || item == nil || item.Content != "second" {
		t.Fatalf("item after reopen = %+v, %v", item, err)
	}
}

func TestReopenAfterCloseRestoresUsableConnection(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "clipboard.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Upsert(ctx, &Item{Kind: KindText, Content: "kept"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := db.Reopen(path); err != nil {
		t.Fatal(err)
	}
	counts, err := db.Counts(ctx)
	if err != nil || counts.Items != 1 {
		t.Fatalf("counts after reopen = %+v, %v", counts, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}
