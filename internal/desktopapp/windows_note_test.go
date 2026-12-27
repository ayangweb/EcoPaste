//go:build windows

package desktopapp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestWindowsSaveNoteNormalizesAndAutoFavorites(t *testing.T) {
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
	history := &windowsHistory{db: db, store: store}
	ctx := context.Background()
	first := &database.Item{Kind: database.KindText, Content: "first"}
	firstID, _, err := db.Upsert(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if err := history.SaveNote(ctx, firstID, "  a useful note  "); err != nil {
		t.Fatal(err)
	}
	got, err := db.FindByID(ctx, firstID)
	if err != nil || got == nil || got.Note == nil || *got.Note != "a useful note" {
		t.Fatalf("saved note = %+v, err=%v", got, err)
	}
	if got.IsFavorite {
		t.Error("saving a note changed favorite state while auto-favorite was off")
	}

	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"content": map[string]any{"autoFavorite": true}}}); err != nil {
		t.Fatal(err)
	}
	second := &database.Item{Kind: database.KindText, Content: "second"}
	secondID, _, err := db.Upsert(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	if err := history.SaveNote(ctx, secondID, strings.Repeat("备", windowsNoteMaxChars+10)); err != nil {
		t.Fatal(err)
	}
	got, err = db.FindByID(ctx, secondID)
	if err != nil || got == nil || got.Note == nil {
		t.Fatalf("favorite note = %+v, err=%v", got, err)
	}
	if runes := []rune(*got.Note); len(runes) != windowsNoteMaxChars {
		t.Errorf("note length = %d, want %d", len(runes), windowsNoteMaxChars)
	}
	if !got.IsFavorite {
		t.Error("saving a non-empty note did not favorite the item")
	}
	if err := history.SaveNote(ctx, secondID, "   "); err != nil {
		t.Fatal(err)
	}
	got, err = db.FindByID(ctx, secondID)
	if err != nil || got == nil {
		t.Fatalf("cleared item = %+v, err=%v", got, err)
	}
	if got.Note != nil {
		t.Errorf("cleared note = %q, want nil", *got.Note)
	}
	if !got.IsFavorite {
		t.Error("clearing a note removed favorite state")
	}
	if err := history.SaveNote(ctx, "missing-id", "text"); err == nil || err.Error() != i18n.T(i18n.HistoryItemMissing) {
		t.Errorf("missing item error = %v, want %q", err, i18n.T(i18n.HistoryItemMissing))
	}
}
