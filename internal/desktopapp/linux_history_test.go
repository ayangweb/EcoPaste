//go:build linux

package desktopapp

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func newLinuxHistoryFixture(t *testing.T) (*linuxHistory, *database.DB, *settings.Store) {
	t.Helper()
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
	history := newLinuxHistory(db, store, storage.NewImageStore(filepath.Join(dir, "resources")), storage.NewAppIconStore(filepath.Join(dir, "resources")), nil)
	return history, db, store
}

func insertLinuxText(t *testing.T, db *database.DB, content string, createdAt time.Time) string {
	t.Helper()
	summary := content
	id, _, err := db.Upsert(context.Background(), &database.Item{
		Kind:      database.KindText,
		Content:   content,
		Summary:   &summary,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestLinuxHistoryReadsDatabaseAndPreview(t *testing.T) {
	history, db, _ := newLinuxHistoryFixture(t)
	ctx := context.Background()
	created := time.Now().Add(-time.Hour).UTC()
	id := insertLinuxText(t, db, "hello copy body", created)

	page, err := history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("page = %+v, want one item", page)
	}
	got := page.Items[0]
	if got.ID != id || got.Title != "hello copy body" {
		t.Fatalf("item = %+v", got)
	}
	preview, err := history.Preview(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Enabled || preview.Text != "hello copy body" {
		t.Fatalf("preview = %+v", preview)
	}
	if _, err := history.Preview(ctx, "missing"); err == nil || err.Error() != i18n.T(i18n.HistoryItemMissing) {
		t.Fatalf("missing preview error = %v", err)
	}
}

func TestLinuxHistoryGroupsNotesFavoritesAndClear(t *testing.T) {
	history, db, store := newLinuxHistoryFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	first := insertLinuxText(t, db, "first", now.Add(-2*time.Hour))
	second := insertLinuxText(t, db, "second", now.Add(-time.Hour))

	group, err := history.CreateGroup(ctx, " Work ")
	if err != nil {
		t.Fatal(err)
	}
	if group.Name != "Work" {
		t.Fatalf("group name = %q", group.Name)
	}
	if _, err := history.CreateGroup(ctx, "work"); err == nil {
		t.Fatal("duplicate group name was accepted")
	}
	renamed, err := history.RenameGroup(ctx, group.ID, "Projects")
	if err != nil || !renamed {
		t.Fatalf("rename = %v, %v", renamed, err)
	}
	if err := history.MoveToGroup(ctx, first, group.ID); err != nil {
		t.Fatal(err)
	}
	groups, err := history.List(ctx, presentation.HistoryQuery{GroupID: group.ID, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if groups.Total != 1 || groups.Items[0].ID != first || groups.Items[0].GroupID != group.ID {
		t.Fatalf("group page = %+v", groups)
	}

	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"content": map[string]any{"autoFavorite": false}}}); err != nil {
		t.Fatal(err)
	}
	if err := history.SaveNote(ctx, first, "  remember this  "); err != nil {
		t.Fatal(err)
	}
	entry, err := db.FindByID(ctx, first)
	if err != nil || entry == nil || entry.Note == nil || *entry.Note != "remember this" {
		t.Fatalf("saved note = %+v, %v", entry, err)
	}
	if _, err := history.ToggleFavorite(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := history.Delete(ctx, first); err == nil {
		t.Fatal("favorite item was deleted without protection")
	}
	if _, err := history.TogglePinned(ctx, second); err != nil {
		t.Fatal(err)
	}

	if err := history.Clear(ctx, false); err != nil {
		t.Fatal(err)
	}
	page, err := history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 {
		t.Fatalf("clear(preserve) left %d items, want favorite and pinned", page.Total)
	}
	if err := history.Clear(ctx, true); err != nil {
		t.Fatal(err)
	}
	page, err = history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 {
		t.Fatalf("clear(all) left %d items", page.Total)
	}
}

func TestLinuxHistoryDeleteRemovesRows(t *testing.T) {
	history, db, _ := newLinuxHistoryFixture(t)
	ctx := context.Background()
	id := insertLinuxText(t, db, "delete me", time.Now().UTC())
	if err := history.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	if entry, err := db.FindByID(ctx, id); err != nil || entry != nil {
		t.Fatalf("deleted entry = %+v, %v", entry, err)
	}
	select {
	case <-history.Updates():
	default:
		t.Fatal("delete did not signal history updates")
	}
}

func TestLinuxHistoryReuseUpdatesUsageAndOrderWhenEnabled(t *testing.T) {
	history, db, store := newLinuxHistoryFixture(t)
	ctx := context.Background()
	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"content": map[string]any{"updateOnReuse": true}}}); err != nil {
		t.Fatal(err)
	}
	history.runtime = &linuxClipboardRuntime{service: &clipboard.Service{
		DB:       db,
		Settings: func() settings.Clipboard { return store.Snapshot().Clipboard },
		Writer:   &recordingClipboardWriter{},
	}}
	pasteCalls := 0
	history.onPaste = func(context.Context) error { pasteCalls++; return nil }
	created := time.Now().UTC().Add(-2 * time.Hour)
	olderID := insertLinuxText(t, db, "older", created)
	newerID := insertLinuxText(t, db, "newer", created.Add(time.Hour))
	drain := func() {
		for {
			select {
			case <-history.Updates():
			default:
				return
			}
		}
	}
	expectSignal := func(t *testing.T, want bool) {
		t.Helper()
		select {
		case <-history.Updates():
			if !want {
				t.Fatal("reuse signaled a list refresh for createdAt sort")
			}
		default:
			if want {
				t.Fatal("reuse did not signal a list refresh")
			}
		}
	}
	waitPast := func(ts time.Time) {
		for !time.Now().UTC().After(ts) {
			time.Sleep(time.Millisecond)
		}
	}

	drain()
	if err := history.Copy(ctx, olderID, false); err != nil {
		t.Fatal(err)
	}
	afterCopy, err := db.FindByID(ctx, olderID)
	if err != nil {
		t.Fatal(err)
	}
	if afterCopy.UseCount != 2 || !afterCopy.UpdatedAt.After(created) {
		t.Fatalf("copy usage = %+v", afterCopy)
	}
	expectSignal(t, true)
	page, err := history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != olderID {
		t.Fatalf("updatedAt order = %+v", page.Items)
	}

	waitPast(afterCopy.UpdatedAt)
	drain()
	if err := history.Paste(ctx, olderID); err != nil {
		t.Fatal(err)
	}
	if pasteCalls != 1 {
		t.Fatalf("paste calls = %d, want 1", pasteCalls)
	}
	afterPaste, err := db.FindByID(ctx, olderID)
	if err != nil {
		t.Fatal(err)
	}
	if afterPaste.UseCount != 3 || !afterPaste.UpdatedAt.After(afterCopy.UpdatedAt) {
		t.Fatalf("paste usage = %+v", afterPaste)
	}
	expectSignal(t, true)

	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"content": map[string]any{"sort": "createdAtDesc"}}}); err != nil {
		t.Fatal(err)
	}
	waitPast(afterPaste.UpdatedAt)
	drain()
	if err := history.Copy(ctx, olderID, true); err != nil {
		t.Fatal(err)
	}
	afterPlain, err := db.FindByID(ctx, olderID)
	if err != nil {
		t.Fatal(err)
	}
	if afterPlain.UseCount != 4 || !afterPlain.UpdatedAt.After(afterPaste.UpdatedAt) {
		t.Fatalf("plain copy usage = %+v", afterPlain)
	}
	expectSignal(t, false)
	page, err = history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != newerID {
		t.Fatalf("createdAt order = %+v", page.Items)
	}
}
