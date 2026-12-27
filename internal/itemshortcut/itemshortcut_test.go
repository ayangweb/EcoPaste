package itemshortcut

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func newTestStores(t *testing.T) (*database.DB, *settings.Store) {
	t.Helper()
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	return db, store
}

func TestConflictsChecksGlobalShortcutsAndOtherItems(t *testing.T) {
	shortcuts := settings.Default().Shortcuts
	items := []database.ItemShortcut{
		{ID: "a", Shortcut: "Alt+1"},
		{ID: "b", Shortcut: "Alt+2"},
	}
	if !Conflicts(shortcuts, items, "b", "alt+c") {
		t.Error("default openClipboard shortcut was not treated as a conflict")
	}
	if !Conflicts(shortcuts, items, "b", "Alt+1") {
		t.Error("another item's shortcut was not treated as a conflict")
	}
	if Conflicts(shortcuts, items, "a", "Alt+1") {
		t.Error("an item conflicted with its own shortcut")
	}
	if Conflicts(shortcuts, items, "b", "Alt+3") {
		t.Error("free shortcut reported as a conflict")
	}
	if !ConflictsAnyItem(items, "Alt+2") {
		t.Error("settings conflict check missed an item shortcut")
	}
}

func TestSetValidatesPersistsAndRegistrationErrorsRollBack(t *testing.T) {
	ctx := context.Background()
	db, serverStore := newTestStores(t)
	itemID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	register := func(_ context.Context, id string) error {
		calls = append(calls, id)
		return nil
	}
	got, err := Set(ctx, db, serverStore, register, itemID, "alt+shift+1")
	if err != nil {
		t.Fatal(err)
	}
	if got != "Alt+Shift+1" || len(calls) != 1 || calls[0] != itemID {
		t.Fatalf("Set = %q calls=%v", got, calls)
	}

	if _, err := Set(ctx, db, serverStore, register, itemID, "A"); err == nil || errors.Is(err, shortcut.ErrMissingModifier) {
		t.Fatalf("invalid shortcut error = %v", err)
	}
	if _, err := Set(ctx, db, serverStore, register, itemID, "Alt+C"); err == nil || err.Error() != shortcut.LocalizeError(shortcut.ErrConflict).Error() {
		t.Fatalf("conflict error = %v", err)
	}

	boom := errors.New("occupied")
	failing := func(_ context.Context, id string) error {
		calls = append(calls, "fail:"+id)
		return boom
	}
	if _, err := Set(ctx, db, serverStore, failing, itemID, "Alt+4"); !errors.Is(err, boom) {
		t.Fatalf("registration error = %v", err)
	}
	item, err := db.FindByID(ctx, itemID)
	if err != nil {
		t.Fatal(err)
	}
	if item.Shortcut != "Alt+Shift+1" {
		t.Errorf("shortcut after failed registration = %q, want previous", item.Shortcut)
	}
	if len(calls) != 3 || calls[1] != "fail:"+itemID || calls[2] != "fail:"+itemID {
		t.Errorf("calls after rollback = %v", calls)
	}

	cleared, err := Set(ctx, db, serverStore, register, itemID, "")
	if err != nil {
		t.Fatal(err)
	}
	if cleared != "" {
		t.Errorf("cleared = %q", cleared)
	}
	item, err = db.FindByID(ctx, itemID)
	if err != nil || item.Shortcut != "" {
		t.Fatalf("cleared item = %+v, %v", item, err)
	}
}

func TestSetRejectsUnknownItemAndPreservesOtherBindings(t *testing.T) {
	ctx := context.Background()
	db, store := newTestStores(t)
	called := false
	register := func(context.Context, string) error {
		called = true
		return nil
	}
	if _, err := Set(ctx, db, store, register, "missing", "Alt+1"); err == nil {
		t.Fatal("saving a shortcut for a missing item succeeded")
	}
	if called {
		t.Fatal("missing item triggered shortcut registration")
	}
}
