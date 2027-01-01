//go:build linux

package desktopapp

import (
	"context"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestLinuxHistoryEditsText(t *testing.T) {
	history, db, store := newLinuxHistoryFixture(t)
	ctx := context.Background()
	now := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)

	id := insertLinuxText(t, db, "before", now)
	plain := "rich text"
	sub := database.SubHTML
	richID, _, err := db.Upsert(ctx, &database.Item{
		Kind:       database.KindText,
		Content:    "<b>rich text</b>",
		SearchText: &plain,
		Summary:    &plain,
		SubKind:    &sub,
		CreatedAt:  now,
		UpdatedAt:  now,
	})
	if err != nil {
		t.Fatal(err)
	}
	imageID, _, err := db.Upsert(ctx, &database.Item{
		Kind: database.KindImage, Content: "clipboard-images/a.png", CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}

	content, err := history.EditContent(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if content.ID != id || content.Text != "before" || content.Rich {
		t.Fatalf("plain edit content = %+v", content)
	}
	rich, err := history.EditContent(ctx, richID)
	if err != nil {
		t.Fatal(err)
	}
	if !rich.Rich || rich.Text != plain {
		t.Fatalf("rich edit content = %+v", rich)
	}
	if _, err := history.EditContent(ctx, imageID); err == nil || err.Error() != i18n.Error(i18n.ErrorEditUnsupported).Error() {
		t.Fatalf("image edit err = %v", err)
	}
	if _, err := history.EditContent(ctx, "missing"); err == nil || err.Error() != i18n.Error(i18n.HistoryItemMissing).Error() {
		t.Fatalf("missing edit err = %v", err)
	}

	if err := history.SaveEdit(ctx, id, "edited"); err == nil || err.Error() != i18n.Error(i18n.ClipboardServiceDown).Error() {
		t.Fatalf("runtime-less save err = %v", err)
	}
	history.runtime = &linuxClipboardRuntime{service: &clipboard.Service{
		DB:       db,
		Images:   history.images,
		Settings: func() settings.Clipboard { return store.Snapshot().Clipboard },
	}}
	if err := history.SaveEdit(ctx, id, "https://example.com/edited"); err != nil {
		t.Fatal(err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil || item == nil {
		t.Fatalf("item = %v, err = %v", item, err)
	}
	if item.Content != "https://example.com/edited" || item.SubKind == nil || *item.SubKind != database.SubURL {
		t.Fatalf("edited item = %+v", item)
	}
	if !item.UpdatedAt.Equal(now) {
		t.Errorf("edit refreshed updated_at: got %v, want %v", item.UpdatedAt, now)
	}
	if err := history.SaveEdit(ctx, id, ""); err == nil || err.Error() != i18n.Error(i18n.ErrorEditEmpty).Error() {
		t.Fatalf("empty save err = %v", err)
	}
}
