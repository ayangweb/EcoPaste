//go:build windows

package desktopapp

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestWindowsHistoryReadsDatabaseAndPreview(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	created := time.Now().Add(-time.Hour).UTC()
	summary := "hello copy"
	item := &database.Item{
		Kind:      database.KindText,
		Content:   "hello copy body",
		Summary:   &summary,
		CreatedAt: created,
		UpdatedAt: created,
	}
	if _, _, err := db.Upsert(ctx, item); err != nil {
		t.Fatal(err)
	}
	history := &windowsHistory{db: db, store: store, images: storage.NewImageStore(filepath.Join(dir, "resources"))}
	page, err := history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("page = %+v, want one item", page)
	}
	got := page.Items[0]
	if got.Title != "hello copy" {
		t.Fatalf("item title = %q", got.Title)
	}
	preview, err := history.Preview(ctx, got.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Enabled || preview.Text != "hello copy body" {
		t.Fatalf("preview = %+v", preview)
	}
}
