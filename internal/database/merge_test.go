package database

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
)

func TestMergeBackupAddsMissingRowsAndPreservesExistingMetadata(t *testing.T) {
	current := openTestDB(t)
	backup := openTestDB(t)
	ctx := context.Background()
	timestamp := now()

	if _, _, err := current.Upsert(ctx, testItem(KindText, "hello", "hello")); err != nil {
		t.Fatal(err)
	}
	if _, err := current.sql.ExecContext(ctx, `INSERT INTO clipboard_groups
		(id, name, created_at, updated_at)
		VALUES ('group-shared', 'Current', ?, ?)`, timestamp, timestamp); err != nil {
		t.Fatal(err)
	}
	if err := current.EnsureApp(ctx, "com.example.shared", "Current App", nil); err != nil {
		t.Fatal(err)
	}

	if _, _, err := backup.Upsert(ctx, testItem(KindText, "hello", "hello")); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.sql.ExecContext(ctx, `INSERT INTO clipboard_groups
		(id, name, created_at, updated_at)
		VALUES ('group-shared', 'Backup', ?, ?)`, timestamp, timestamp); err != nil {
		t.Fatal(err)
	}
	group, err := backup.CreateGroup(ctx, "Imported")
	if err != nil {
		t.Fatal(err)
	}
	if err := backup.EnsureApp(ctx, "com.example.shared", "Backup App", nil); err != nil {
		t.Fatal(err)
	}
	if err := backup.EnsureApp(ctx, "com.example.imported", "Imported App", nil); err != nil {
		t.Fatal(err)
	}
	if err := backup.UpsertFileIcon(ctx, ".pdf", "pdf-icon.png"); err != nil {
		t.Fatal(err)
	}
	note := "imported note"
	importedAppID := "com.example.imported"
	itemID, imported, err := backup.Upsert(ctx, &Item{
		ID: "imported-text", Kind: KindText, GroupID: &group.ID,
		SourceAppID: &importedAppID,
		Content:     "imported text", Note: &note, IsFavorite: true, IsSensitive: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if imported {
		t.Fatal("backup item unexpectedly deduplicated")
	}
	if _, _, err := backup.Upsert(ctx, testItem(KindImage, "image.png", "")); err != nil {
		t.Fatal(err)
	}

	result, err := current.MergeBackup(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	if result.Items != 2 || result.Skipped != 1 {
		t.Errorf("merge result = %+v", result)
	}
	counts, err := current.Counts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Items != 3 {
		t.Errorf("counts = %+v", counts)
	}
	item, err := current.FindByID(ctx, itemID)
	if err != nil {
		t.Fatal(err)
	}
	if item == nil || item.Note == nil || *item.Note != note ||
		!item.IsFavorite || !item.IsSensitive || item.GroupID == nil ||
		*item.GroupID != group.ID || item.SourceAppID == nil ||
		*item.SourceAppID != "com.example.imported" {
		t.Errorf("imported item = %+v", item)
	}
	sharedGroup, err := current.FindGroup(ctx, "group-shared")
	if err != nil {
		t.Fatal(err)
	}
	if sharedGroup == nil || sharedGroup.Name != "Current" {
		t.Errorf("shared group = %+v", sharedGroup)
	}
	sharedApp, err := current.FindApp(ctx, "com.example.shared")
	if err != nil {
		t.Fatal(err)
	}
	if sharedApp.Name != "Current App" {
		t.Errorf("shared app = %+v", sharedApp)
	}
	if _, ok, err := current.FileIcon(ctx, ".pdf"); err != nil || !ok {
		t.Errorf("merged file icon = %t, %v", ok, err)
	}
}

func TestMergeBackupRejectsConflictingItemID(t *testing.T) {
	current := openTestDB(t)
	backup := openTestDB(t)
	ctx := context.Background()
	if _, _, err := current.Upsert(ctx, &Item{ID: "shared-id", Kind: KindText, Content: "current"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := backup.Upsert(ctx, &Item{ID: "shared-id", Kind: KindText, Content: "backup"}); err != nil {
		t.Fatal(err)
	}
	if _, err := current.MergeBackup(ctx, backup); err == nil {
		t.Fatal("merge succeeded with a conflicting item ID")
	}
}

func BenchmarkMergeBackupItems(b *testing.B) {
	ctx := context.Background()
	backup := openBenchmarkDB(b, "backup")
	current := openBenchmarkDB(b, "current")
	for index := range 1000 {
		content := fmt.Sprintf("clipboard item %d with searchable content", index)
		if _, _, err := backup.Upsert(ctx, testItem(KindText, content, content)); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	for index := range b.N {
		if index > 0 {
			if _, err := current.sql.ExecContext(ctx, "DELETE FROM clipboard_items"); err != nil {
				b.Fatal(err)
			}
		}
		b.StartTimer()
		if _, err := current.MergeBackup(ctx, backup); err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
	}
}

func openBenchmarkDB(b *testing.B, name string) *DB {
	b.Helper()
	db, err := Open(filepath.Join(b.TempDir(), name, "clipboard.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = db.Close() })
	return db
}

func TestMergeBackupKeepsAvailableShortcutsAndDropsConflicts(t *testing.T) {
	current := openTestDB(t)
	backup := openTestDB(t)
	ctx := context.Background()
	localID, _, err := current.Upsert(ctx, testItem(KindText, "local", "local"))
	if err != nil {
		t.Fatal(err)
	}
	if err := current.SetItemShortcut(ctx, localID, "Alt+1"); err != nil {
		t.Fatal(err)
	}
	conflictID, _, err := backup.Upsert(ctx, testItem(KindText, "imported conflict", "conflict"))
	if err != nil {
		t.Fatal(err)
	}
	if err := backup.SetItemShortcut(ctx, conflictID, "Alt+1"); err != nil {
		t.Fatal(err)
	}
	freeID, _, err := backup.Upsert(ctx, testItem(KindText, "imported free", "free"))
	if err != nil {
		t.Fatal(err)
	}
	if err := backup.SetItemShortcut(ctx, freeID, "Alt+2"); err != nil {
		t.Fatal(err)
	}

	result, err := current.MergeBackup(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	if result.Items != 2 {
		t.Fatalf("merge result = %+v", result)
	}
	local, err := current.FindByID(ctx, localID)
	if err != nil || local == nil || local.Shortcut != "Alt+1" {
		t.Fatalf("local shortcut = %+v, %v", local, err)
	}
	conflict, err := current.FindByID(ctx, conflictID)
	if err != nil || conflict == nil {
		t.Fatalf("merged conflict item = %+v, %v", conflict, err)
	}
	if conflict.Shortcut != "" {
		t.Errorf("conflicting merged shortcut = %q, want cleared", conflict.Shortcut)
	}
	free, err := current.FindByID(ctx, freeID)
	if err != nil || free == nil || free.Shortcut != "Alt+2" {
		t.Fatalf("merged free shortcut = %+v, %v", free, err)
	}
}
