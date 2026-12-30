package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestInspectBackupModes(t *testing.T) {
	src, root := testSource(t)
	plain := filepath.Join(root, "plain.ecopastebak")
	if _, err := Export(context.Background(), src, plain, ExportOptions{Mode: ModePlain}); err != nil {
		t.Fatal(err)
	}
	if mode, err := Inspect(plain); err != nil || mode != ModePlain {
		t.Errorf("Inspect(plain) = %q, %v", mode, err)
	}
	encrypted := filepath.Join(root, "encrypted.ecopastebak")
	if _, err := Export(context.Background(), src, encrypted, ExportOptions{
		Mode: ModeEncrypted, Password: "password",
	}); err != nil {
		t.Fatal(err)
	}
	if mode, err := Inspect(encrypted); err != nil || mode != ModeEncrypted {
		t.Errorf("Inspect(encrypted) = %q, %v", mode, err)
	}
}

func TestStageAndApplyImport(t *testing.T) {
	for _, mode := range []Mode{ModePlain, ModeEncrypted} {
		t.Run(string(mode), func(t *testing.T) { testStageAndApplyImport(t, mode) })
	}
}

func saveAppRules(t *testing.T, db *database.DB) sourceapp.Permission {
	t.Helper()
	permission := sourceapp.Permission{
		AppID:  "com.example.editor",
		Mode:   sourceapp.ModeBlockWake | sourceapp.ModeCopyPlain | sourceapp.ModePastePlain | sourceapp.ModeSkipSensitive,
		Origin: sourceapp.OriginUser,
	}
	if err := db.SaveSourceAppPermission(t.Context(), permission.AppID, permission.Mode, permission.Origin); err != nil {
		t.Fatal(err)
	}
	return permission
}

func checkImportedAppRules(t *testing.T, db *database.DB, want sourceapp.Permission) {
	t.Helper()
	permissions, err := db.ListSourceAppPermissions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(permissions) != 1 || permissions[0] != want {
		t.Errorf("imported permissions = %+v, want %+v", permissions, want)
	}
}

func testStageAndApplyImport(t *testing.T, mode Mode) {
	ctx := context.Background()
	src, sourceRoot := testSource(t)
	permission := saveAppRules(t, src.Database)
	archive := filepath.Join(sourceRoot, "history.ecopastebak")
	password := ""
	if mode == ModeEncrypted {
		password = "test password"
	}
	if _, err := Export(ctx, src, archive, ExportOptions{Mode: mode, Password: password}); err != nil {
		t.Fatal(err)
	}
	paths := testImportPaths(t)
	plan, err := StageImport(ctx, archive, password, paths.State)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Mode != mode || plan.Items != 3 || plan.Texts != 1 || plan.Images != 1 || plan.Files != 1 {
		t.Errorf("plan = %+v", plan)
	}
	result, applied, err := ApplyPendingImport(ctx, paths)
	if err != nil {
		t.Fatal(err)
	}
	if !applied || result.Items != 3 {
		t.Errorf("applied = %t, result = %+v", applied, result)
	}
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	checkImportedAppRules(t, db, permission)
	counts, err := db.Counts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if counts.Items != 3 {
		t.Errorf("imported counts = %+v", counts)
	}
	settings, err := os.ReadFile(filepath.Join(paths.Config, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(settings) != `{"general":{}}` {
		t.Errorf("settings = %q", settings)
	}
	if _, err := os.Stat(filepath.Join(paths.Resources, "clipboard-images", "origin", "a.png")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(paths.Resources, "old.png")); err == nil {
		t.Error("old resources were kept")
	}
	for _, path := range []string{
		filepath.Join(paths.State, storage.PendingBackupDir),
		filepath.Join(paths.State, storage.BackupRollbackDir),
	} {
		if _, err := os.Stat(path); err == nil {
			t.Errorf("%s was not cleaned up", path)
		}
	}
}

func TestMergeImport(t *testing.T) {
	src, sourceRoot := testSource(t)
	permission := saveAppRules(t, src.Database)
	archive := filepath.Join(sourceRoot, "history.ecopastebak")
	if err := os.WriteFile(filepath.Join(src.Resources, "b.png"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Export(context.Background(), src, archive, ExportOptions{Mode: ModePlain}); err != nil {
		t.Fatal(err)
	}

	paths := testImportPaths(t)
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.SaveSourceAppPermission(t.Context(), permission.AppID, sourceapp.ModeBlockCapture, sourceapp.OriginSystem); err != nil {
		t.Fatal(err)
	}
	existing := &database.Item{Kind: database.KindText, Content: "hello"}
	if _, _, err := db.Upsert(context.Background(), existing); err != nil {
		t.Fatal(err)
	}
	note := "local note"
	if err := db.SetNote(context.Background(), existing.ID, &note); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(paths.Resources, "clipboard-images", "origin"), 0o755); err != nil {
		t.Fatal(err)
	}
	localImage := filepath.Join(paths.Resources, "clipboard-images", "origin", "a.png")
	if err := os.WriteFile(localImage, []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := Merge(context.Background(), archive, "", db, paths.Resources)
	if err != nil {
		t.Fatal(err)
	}
	if result.Items != 2 || result.Skipped != 1 || result.Resources != 1 {
		t.Errorf("result = %+v", result)
	}
	checkImportedAppRules(t, db, permission)
	if general, ok := result.Settings["general"].(map[string]any); !ok || len(general) != 0 {
		t.Errorf("settings patch = %#v", result.Settings)
	}
	counts, err := db.Counts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if counts.Items != 4 {
		t.Errorf("counts = %+v", counts)
	}
	merged, err := db.FindByID(context.Background(), existing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if merged == nil || merged.Note == nil || *merged.Note != note {
		t.Errorf("duplicate metadata = %+v", merged)
	}
	images, err := db.Page(context.Background(), database.Query{Filter: "image"})
	if err != nil {
		t.Fatal(err)
	}
	if len(images.Items) != 1 || images.Items[0].Content != "a.png" || images.Items[0].UseCount != 1 {
		t.Errorf("imported images = %+v", images.Items)
	}
	data, err := os.ReadFile(localImage)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "local" {
		t.Errorf("existing resource was overwritten: %q", data)
	}
	data, err = os.ReadFile(filepath.Join(paths.Resources, "b.png"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new" {
		t.Errorf("missing resource = %q", data)
	}
}

func TestApplyImportRejectsInvalidSourceAppRules(t *testing.T) {
	ctx := t.Context()
	paths := testImportPaths(t)
	src, root := testSource(t)
	saveAppRules(t, src.Database)
	archive := filepath.Join(root, "history.ecopastebak")
	if _, err := Export(ctx, src, archive, ExportOptions{Mode: ModePlain}); err != nil {
		t.Fatal(err)
	}
	if _, err := StageImport(ctx, archive, "", paths.State); err != nil {
		t.Fatal(err)
	}
	// Simulate a corrupt snapshot between staging and the next launch.
	pending, err := sql.Open("sqlite", filepath.Join(paths.State, storage.PendingBackupDir, "db", "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = pending.ExecContext(ctx, `UPDATE clipboard_app_permissions SET mode = 'copyPlain+unknown'`)
	pending.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyPendingImport(ctx, paths); err == nil {
		t.Fatal("applied a backup with invalid source app rules")
	}
	current, err := database.OpenSnapshot(ctx, filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer current.Close()
	if counts, err := current.Counts(ctx); err != nil || counts.Items != 1 {
		t.Fatalf("current history after rejected import = %+v, %v", counts, err)
	}
}

func TestApplyImportRestoresOnFailure(t *testing.T) {
	paths := testImportPaths(t)
	pending := filepath.Join(paths.State, storage.PendingBackupDir)
	if err := os.MkdirAll(filepath.Join(pending, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pending, "manifest.json"), fmt.Appendf(nil, `{"formatVersion":%d}`, formatVersion), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pending, "config", "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, applied, err := ApplyPendingImport(context.Background(), paths); err == nil || !applied {
		t.Fatalf("applied = %t, err = %v", applied, err)
	}
	if _, err := os.Stat(filepath.Join(paths.DB, "clipboard.db")); err != nil {
		t.Errorf("current database was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Config, "settings.json")); err != nil {
		t.Errorf("current settings were removed: %v", err)
	}
}

func TestApplyImportKeepsRollbackWhenRestoreFails(t *testing.T) {
	ctx := context.Background()
	src, sourceRoot := testSource(t)
	archive := filepath.Join(sourceRoot, "history.ecopastebak")
	if _, err := Export(ctx, src, archive, ExportOptions{Mode: ModePlain}); err != nil {
		t.Fatal(err)
	}
	paths := testImportPaths(t)
	if _, err := StageImport(ctx, archive, "", paths.State); err != nil {
		t.Fatal(err)
	}

	pending := filepath.Join(paths.State, storage.PendingBackupDir)
	rollback := filepath.Join(paths.State, storage.BackupRollbackDir)
	swapErr := errors.New("swap resources failed")
	restoreErr := errors.New("restore database failed")
	ops := pendingImportOps{
		rename: func(oldpath, newpath string) error {
			if oldpath == filepath.Join(pending, "resources") && newpath == paths.Resources {
				return swapErr
			}
			if oldpath == filepath.Join(rollback, "db") && newpath == paths.DB {
				return restoreErr
			}
			return os.Rename(oldpath, newpath)
		},
		removeAll: os.RemoveAll,
	}

	_, applied, err := applyPendingImport(ctx, paths, ops)
	if !applied {
		t.Fatal("applied = false, want true")
	}
	if !errors.Is(err, swapErr) || !errors.Is(err, restoreErr) {
		t.Fatalf("err = %v, want errors wrapping %v and %v", err, swapErr, restoreErr)
	}
	rollbackDB, err := database.OpenSnapshot(ctx, filepath.Join(rollback, "db", "clipboard.db"))
	if err != nil {
		t.Fatalf("rollback database was not preserved: %v", err)
	}
	defer rollbackDB.Close()
	if counts, err := rollbackDB.Counts(ctx); err != nil || counts.Items != 1 {
		t.Fatalf("rollback database counts = %+v, err = %v; want 1 item", counts, err)
	}
	if _, err := os.Stat(filepath.Join(paths.Resources, "old.png")); err != nil {
		t.Errorf("resources were not restored: %v", err)
	}
	settings, err := os.ReadFile(filepath.Join(paths.Config, "settings.json"))
	if err != nil || string(settings) != `{"general":{"trayIcon":false}}` {
		t.Errorf("settings were not restored: %q, %v", settings, err)
	}
	if _, err := os.Stat(pending); !os.IsNotExist(err) {
		t.Errorf("pending backup was not removed: %v", err)
	}
}

func TestApplyImportDoesNotRollbackWhenPendingCleanupFails(t *testing.T) {
	ctx := context.Background()
	src, sourceRoot := testSource(t)
	archive := filepath.Join(sourceRoot, "history.ecopastebak")
	if _, err := Export(ctx, src, archive, ExportOptions{Mode: ModePlain}); err != nil {
		t.Fatal(err)
	}
	paths := testImportPaths(t)
	if _, err := StageImport(ctx, archive, "", paths.State); err != nil {
		t.Fatal(err)
	}

	pending := filepath.Join(paths.State, storage.PendingBackupDir)
	rollback := filepath.Join(paths.State, storage.BackupRollbackDir)
	ops := pendingImportOps{
		rename: os.Rename,
		removeAll: func(path string) error {
			if path == pending {
				return errors.New("cleanup denied")
			}
			return os.RemoveAll(path)
		},
	}

	result, applied, err := applyPendingImport(ctx, paths, ops)
	if err != nil || !applied || result.Items != 3 {
		t.Fatalf("result = %+v, applied = %t, err = %v; want 3 items, applied, nil err", result, applied, err)
	}
	db, err := database.OpenSnapshot(ctx, filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if counts, err := db.Counts(ctx); err != nil || counts.Items != 3 {
		t.Fatalf("live database counts = %+v, err = %v; want 3 items", counts, err)
	}
	if _, err := os.Stat(filepath.Join(paths.Resources, "clipboard-images", "origin", "a.png")); err != nil {
		t.Errorf("imported resource missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Resources, "old.png")); !os.IsNotExist(err) {
		t.Errorf("old resource remained: %v", err)
	}
	settings, err := os.ReadFile(filepath.Join(paths.Config, "settings.json"))
	if err != nil || string(settings) != `{"general":{}}` {
		t.Errorf("settings = %q, %v; want imported settings", settings, err)
	}
	if _, err := os.Stat(rollback); !os.IsNotExist(err) {
		t.Errorf("rollback directory was not removed: %v", err)
	}
}

func TestImportRejectsUnsupportedBackupBeforeChangingLocalData(t *testing.T) {
	ctx := context.Background()
	paths := testImportPaths(t)
	current, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer current.Close()
	root := t.TempDir()
	oldDBPath := filepath.Join(root, "clipboard.db")
	oldDB, err := sql.Open("sqlite", oldDBPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = oldDB.Exec(`CREATE TABLE clipboard_items (id TEXT PRIMARY KEY)`)
	oldDB.Close()
	if err != nil {
		t.Fatal(err)
	}
	dbData, err := os.ReadFile(oldDBPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []uint16{1, formatVersion} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			var data bytes.Buffer
			archive := zip.NewWriter(&data)
			for name, contents := range map[string][]byte{
				"manifest.json":        fmt.Appendf(nil, `{"formatVersion":%d}`, version),
				"db/clipboard.db":      dbData,
				"config/settings.json": []byte(`{}`),
				"resources/new.txt":    []byte("new"),
			} {
				entry, err := archive.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := entry.Write(contents); err != nil {
					t.Fatal(err)
				}
			}
			if err := archive.Close(); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, "backup.ecopastebak")
			if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Inspect(path); (err == nil) != (version == formatVersion) {
				t.Fatalf("Inspect format %d: %v", version, err)
			}
			if _, err := StageImport(ctx, path, "", paths.State); err == nil {
				t.Fatal("staged incompatible backup")
			}
			if _, err := Merge(ctx, path, "", current, paths.Resources); err == nil {
				t.Fatal("merged incompatible backup")
			}
			for _, path := range []string{filepath.Join(paths.State, storage.PendingBackupDir), filepath.Join(paths.Resources, "new.txt")} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("import changed %q: %v", path, err)
				}
			}
		})
	}
}

func testImportPaths(t *testing.T) *storage.Paths {
	t.Helper()
	root := t.TempDir()
	paths := &storage.Paths{
		Root:      root,
		State:     filepath.Join(root, "state"),
		DB:        filepath.Join(root, "db"),
		Resources: filepath.Join(root, "resources"),
		Config:    filepath.Join(root, "config"),
	}
	for _, dir := range []string{paths.State, paths.DB, paths.Resources, paths.Config} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Upsert(context.Background(), &database.Item{
		Kind: database.KindText, Content: "existing",
	}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if err := os.WriteFile(filepath.Join(paths.Resources, "old.png"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.Config, "settings.json"), []byte(`{"general":{"trayIcon":false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return paths
}
