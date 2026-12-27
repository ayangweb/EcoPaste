//go:build linux

package desktopapp

import (
	"context"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
)

func TestLinuxHistoryOCRValidation(t *testing.T) {
	history, db, _ := newLinuxHistoryFixture(t)
	ctx := context.Background()
	textID := insertLinuxText(t, db, "plain", time.Now().UTC())
	imageID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindImage, Content: "missing.png"})
	if err != nil {
		t.Fatal(err)
	}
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
