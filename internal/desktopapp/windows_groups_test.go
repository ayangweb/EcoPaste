//go:build windows

package desktopapp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestWindowsHistoryGroupsLifecycle(t *testing.T) {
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
	history := &windowsHistory{db: db, store: store, images: storage.NewImageStore(filepath.Join(dir, "resources"))}

	created, err := history.CreateGroup(ctx, "  Work  ")
	if err != nil {
		t.Fatal(err)
	}
	if created == nil || created.Name != "Work" {
		t.Fatalf("created group = %+v", created)
	}
	if _, err := history.CreateGroup(ctx, "work"); err == nil || err.Error() != i18n.T(i18n.ErrorGroupNameDuplicate) {
		t.Fatalf("duplicate error = %v", err)
	}
	if _, err := history.CreateGroup(ctx, "   "); err == nil || err.Error() != i18n.T(i18n.ErrorGroupNameEmpty) {
		t.Fatalf("empty error = %v", err)
	}
	long := strings.Repeat("a", presentation.GroupNameMaxChars+1)
	if _, err := history.CreateGroup(ctx, long); err == nil || !strings.Contains(err.Error(), "32") {
		t.Fatalf("long error = %v", err)
	}

	groups, err := history.Groups(ctx)
	if err != nil || len(groups) != 1 || groups[0].Name != "Work" {
		t.Fatalf("Groups() = %+v, %v", groups, err)
	}
	renamed, err := history.RenameGroup(ctx, created.ID, " Office ")
	if err != nil || !renamed {
		t.Fatalf("RenameGroup() = %v, %v", renamed, err)
	}
	same, err := history.RenameGroup(ctx, created.ID, "Office")
	if err != nil || same {
		t.Fatalf("same-name RenameGroup() = %v, %v", same, err)
	}
	if _, err := history.RenameGroup(ctx, "missing", "Office"); err == nil || err.Error() != i18n.T(i18n.ErrorGroupMissing) {
		t.Fatalf("missing rename error = %v", err)
	}

	now := time.Now().Add(-time.Hour).UTC()
	summary := "hello group"
	item := &database.Item{
		Kind:      database.KindText,
		Content:   "hello group body",
		Summary:   &summary,
		CreatedAt: now,
		UpdatedAt: now,
	}
	itemID, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	if err := history.MoveToGroup(ctx, itemID, created.ID); err != nil {
		t.Fatal(err)
	}
	page, err := history.List(ctx, presentation.HistoryQuery{GroupID: created.ID, Limit: 10})
	if err != nil || len(page.Items) != 1 || page.Items[0].GroupID != created.ID {
		t.Fatalf("group page = %+v, %v", page, err)
	}
	if err := history.MoveToGroup(ctx, itemID, ""); err != nil {
		t.Fatal(err)
	}
	page, err = history.List(ctx, presentation.HistoryQuery{GroupID: created.ID, Limit: 10})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("after ungroup page = %+v, %v", page, err)
	}
	if err := history.MoveToGroup(ctx, itemID, "missing"); err == nil || err.Error() != i18n.T(i18n.ErrorGroupMissing) {
		t.Fatalf("missing group move error = %v", err)
	}

	deleted, err := history.DeleteGroup(ctx, created.ID)
	if err != nil || !deleted {
		t.Fatalf("DeleteGroup() = %v, %v", deleted, err)
	}
	groups, err = history.Groups(ctx)
	if err != nil || len(groups) != 0 {
		t.Fatalf("groups after delete = %+v, %v", groups, err)
	}
	found, err := db.FindByID(ctx, itemID)
	if err != nil || found == nil || found.GroupID != nil {
		t.Fatalf("item after group delete = %+v, %v", found, err)
	}
	if deleted, err := history.DeleteGroup(ctx, created.ID); err == nil || deleted || err.Error() != i18n.T(i18n.ErrorGroupMissing) {
		t.Fatalf("missing delete = %v, %v", deleted, err)
	}
}
