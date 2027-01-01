package app

import (
	"context"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func editActionModel(t *testing.T) (*historyModel, *database.DB) {
	t.Helper()
	model, db := actionModel(t)
	cfg := settings.Default().Clipboard
	model.runtime.service = &clipboard.Service{
		DB:       db,
		Images:   model.runtime.images,
		Settings: func() settings.Clipboard { return cfg },
	}
	return model, db
}

func seedEditItem(t *testing.T, db *database.DB, item *database.Item) string {
	t.Helper()
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	if item.UpdatedAt.IsZero() {
		item.UpdatedAt = item.CreatedAt
	}
	id, _, err := db.Upsert(context.Background(), item)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestEditContentShowsRawTextForSensitiveRows(t *testing.T) {
	model, db := editActionModel(t)
	token := "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	id := seedEditItem(t, db, &database.Item{
		Kind:        database.KindText,
		Content:     token,
		SearchText:  &token,
		Summary:     &token,
		IsSensitive: true,
	})
	content, err := model.EditContent(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if content.ID != id || content.Text != token || content.Rich {
		t.Fatalf("edit content = %+v", content)
	}
}

func TestEditContentMapsRichTextAndRejectsOtherKinds(t *testing.T) {
	model, db := editActionModel(t)
	plain := "hello world"
	html := "<b>hello world</b>"
	richID := seedEditItem(t, db, &database.Item{
		Kind:       database.KindText,
		Content:    "<b>hello world</b>",
		SearchText: &plain,
		Summary:    &plain,
		SubKind:    ptrOf(database.SubHTML),
	})
	rich, err := model.EditContent(context.Background(), richID)
	if err != nil {
		t.Fatal(err)
	}
	if !rich.Rich || rich.Text != plain || html == rich.Text {
		t.Fatalf("rich edit content = %+v", rich)
	}

	imageID := seedEditItem(t, db, &database.Item{Kind: database.KindImage, Content: "clipboard-images/a.png"})
	if _, err := model.EditContent(context.Background(), imageID); err == nil || err.Error() != i18n.Error(i18n.ErrorEditUnsupported).Error() {
		t.Fatalf("image EditContent err = %v", err)
	}
	if _, err := model.EditContent(context.Background(), "missing"); err == nil || err.Error() != i18n.Error(i18n.HistoryItemMissing).Error() {
		t.Fatalf("missing EditContent err = %v", err)
	}
}

func TestSaveEditUpdatesRowAndRequiresService(t *testing.T) {
	model, db := editActionModel(t)
	id := seedEditItem(t, db, &database.Item{
		Kind:       database.KindText,
		Content:    "before",
		SearchText: ptrOf("before"),
		Summary:    ptrOf("before"),
	})
	ctx := context.Background()
	if err := model.SaveEdit(ctx, id, "https://example.com/edited"); err != nil {
		t.Fatal(err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil || item == nil {
		t.Fatalf("item = %v, err = %v", item, err)
	}
	if item.Content != "https://example.com/edited" || item.SubKind == nil || *item.SubKind != database.SubURL {
		t.Fatalf("edited item = %+v", item)
	}
	if err := model.SaveEdit(ctx, id, ""); err == nil || err.Error() != i18n.Error(i18n.ErrorEditEmpty).Error() {
		t.Fatalf("empty SaveEdit err = %v", err)
	}

	model.runtime.service = nil
	if err := model.SaveEdit(ctx, id, "another"); err == nil || err.Error() != i18n.Error(i18n.ClipboardServiceDown).Error() {
		t.Fatalf("service down err = %v", err)
	}
}

func ptrOf[T any](value T) *T {
	return &value
}
