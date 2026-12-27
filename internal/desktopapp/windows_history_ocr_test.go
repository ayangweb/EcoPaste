//go:build windows

package desktopapp

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestWindowsHistoryOCRValidation(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	images := storage.NewImageStore(filepath.Join(dir, "resources"))
	ctx := context.Background()
	textID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "plain"})
	if err != nil {
		t.Fatal(err)
	}
	imageID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindImage, Content: "missing.png"})
	if err != nil {
		t.Fatal(err)
	}
	history := &windowsHistory{db: db, store: store, images: images}
	if err := history.OCR(ctx, "missing"); err == nil || err.Error() != i18n.T(i18n.HistoryItemMissing) {
		t.Fatalf("missing OCR error = %v", err)
	}
	if err := history.OCR(ctx, textID); err == nil || err.Error() != i18n.T(i18n.ErrorNotImage) {
		t.Fatalf("text OCR error = %v", err)
	}
	if err := history.OCR(ctx, imageID); err == nil || err.Error() != i18n.T(i18n.ErrorOCRUnavailable) {
		t.Fatalf("unavailable OCR error = %v", err)
	}
}
