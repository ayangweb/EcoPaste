package app

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func legacyPaths(t *testing.T) *storage.Paths {
	t.Helper()
	root := t.TempDir()
	paths := &storage.Paths{
		Base: root, Bootstrap: filepath.Join(root, "bootstrap"), Root: root,
		DB:        filepath.Join(root, "db"),
		Resources: filepath.Join(root, "resources"),
		Config:    filepath.Join(root, "config"),
		State:     filepath.Join(root, "state"),
		Logs:      filepath.Join(root, "logs"),
	}
	for _, dir := range []string{paths.DB, paths.Config, paths.State} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
	}
	return paths
}

func createLegacyDatabase(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "database", "testdata", "legacy-1.1.0.sql"))
	if err != nil {
		t.Fatalf("read legacy fixture: %v", err)
	}
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("open legacy database: %v", err)
	}
	if _, err := db.Exec(string(data)); err != nil {
		db.Close()
		t.Fatalf("apply legacy fixture: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close legacy database: %v", err)
	}
}

func TestPrepareLegacyStorageMigratesSettingsAndDatabase(t *testing.T) {
	ctx := context.Background()
	paths := legacyPaths(t)
	createLegacyDatabase(t, filepath.Join(paths.DB, "clipboard.db"))

	legacySettings := `{
	  "general": {"autoStart": false, "trayIcon": true},
	  "appearance": {"theme": "dark", "language": "zh-CN"},
	  "shortcuts": {"openClipboard": "Alt+C", "openPreference": "Alt+X"},
	  "clipboard": {
	    "capture": {"text": true, "html": false, "rtf": false, "image": true, "files": true,
	      "maxTextMb": 0, "maxImageMb": 100, "order": ["files", "image", "text"]},
	    "content": {"autoPaste": "singleClickPaste", "copyPlain": true,
	      "copyThenHideWindow": true, "showOriginalPreview": false, "autoFavorite": true,
	      "deleteConfirm": false, "sort": "createdAtDesc"},
	    "display": {"textMaxLines": 1, "imageMaxHeight": 40, "fileMaxCount": 2},
	    "sensitive": {"collectSecrets": false, "redactSecrets": true},
	    "history": {"retention": {"value": 7, "unit": "days"}, "maxCount": 100},
	    "search": {"clearOnHide": false},
	    "window": {"position": "center", "scrollToTopOnOpen": false,
	      "selectRangeOnOpen": "all"},
	    "filters": {"excludedAppIds": ["com.apple.keychainaccess", "com.example.editor"]}
	  }
	}`
	settingsPath := filepath.Join(paths.Config, settings.FileName)
	if err := os.WriteFile(settingsPath, []byte(legacySettings), 0o644); err != nil {
		t.Fatalf("write legacy settings: %v", err)
	}

	prepareLegacyStorage(ctx, paths)

	store, err := settings.Open(settingsPath)
	if err != nil {
		t.Fatalf("open migrated settings: %v", err)
	}
	snapshot := store.Snapshot()
	if snapshot.Appearance.Theme != settings.ThemeDark || snapshot.Appearance.Language != settings.LanguageZhCN {
		t.Fatalf("appearance = %+v", snapshot.Appearance)
	}
	if snapshot.Clipboard.Capture.MaxTextMB != 1024 {
		t.Fatalf("max text MB = %d", snapshot.Clipboard.Capture.MaxTextMB)
	}
	if snapshot.Clipboard.Sensitive.Handling != settings.SecretHandlingSkip {
		t.Fatalf("sensitive handling = %q", snapshot.Clipboard.Sensitive.Handling)
	}
	if snapshot.Clipboard.Display.Density != settings.DensityCompact {
		t.Fatalf("density = %q", snapshot.Clipboard.Display.Density)
	}
	if snapshot.Clipboard.Content.AutoPaste != settings.AutoPasteSingleClickPaste ||
		!snapshot.Clipboard.Content.CopyPlain || !snapshot.Clipboard.Content.CopyThenHideWindow ||
		!snapshot.Clipboard.Content.AutoFavorite || snapshot.Clipboard.Content.ConfirmDelete {
		t.Fatalf("content = %+v", snapshot.Clipboard.Content)
	}
	if snapshot.Clipboard.History.Retention.Value != 7 ||
		snapshot.Clipboard.History.Retention.Unit != settings.RetentionDays ||
		snapshot.Clipboard.History.MaxCount != 100 {
		t.Fatalf("history = %+v", snapshot.Clipboard.History)
	}
	if snapshot.Clipboard.Window.Position != settings.PositionCenter || !snapshot.Clipboard.Window.ClearFiltersOnOpen {
		t.Fatalf("window = %+v", snapshot.Clipboard.Window)
	}

	migrationFiles, err := filepath.Glob(filepath.Join(paths.Config, "settings.legacy-*.json"))
	if err != nil || len(migrationFiles) != 1 {
		t.Fatalf("settings backups = %v, err = %v", migrationFiles, err)
	}

	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatalf("open migrated database: %v", err)
	}
	page, err := db.Page(ctx, database.Query{Limit: 10})
	if err != nil {
		db.Close()
		t.Fatalf("page migrated database: %v", err)
	}
	if len(page.Items) != 4 || page.Total != 4 {
		db.Close()
		t.Fatalf("page = %+v", page)
	}
	permissions, err := db.ListSourceAppPermissions(ctx)
	if err != nil {
		db.Close()
		t.Fatalf("list migrated permissions: %v", err)
	}
	if len(permissions) != 2 {
		db.Close()
		t.Fatalf("permissions = %+v", permissions)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close migrated database: %v", err)
	}

	backupDir := filepath.Join(paths.State, "legacy-backup")
	entries, err := os.ReadDir(backupDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("legacy backups = %v, err = %v", entries, err)
	}
	original := filepath.Join(backupDir, entries[0].Name(), "db-original", "clipboard.db")
	var originalVersion int
	originalDB, err := sql.Open("sqlite", "file:"+original+"?mode=ro")
	if err != nil {
		t.Fatalf("open archived legacy database: %v", err)
	}
	if err := originalDB.QueryRow("PRAGMA user_version").Scan(&originalVersion); err != nil {
		originalDB.Close()
		t.Fatalf("read archived legacy database: %v", err)
	}
	originalDB.Close()
	if originalVersion != 0 {
		t.Fatalf("archived legacy version = %d", originalVersion)
	}

	marker, err := readLegacyMarker(paths)
	if err != nil {
		t.Fatalf("read marker: %v", err)
	}
	if marker.Status != "done" || marker.Items != 4 {
		t.Fatalf("marker = %+v", marker)
	}

	// A second launch must not create another migration or backup.
	prepareLegacyStorage(ctx, paths)
	entries, err = os.ReadDir(backupDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("legacy backups after second launch = %v, err = %v", entries, err)
	}
}

func TestPrepareLegacyStorageRecoversExclusionsFromSettingsBackup(t *testing.T) {
	ctx := context.Background()
	paths := legacyPaths(t)
	createLegacyDatabase(t, filepath.Join(paths.DB, "clipboard.db"))

	legacySettings := `{"clipboard":{"filters":{"excludedAppIds":["com.example.editor"]}}}`
	settingsPath := filepath.Join(paths.Config, settings.FileName)
	if err := os.WriteFile(settingsPath, []byte(legacySettings), 0o644); err != nil {
		t.Fatalf("write legacy settings: %v", err)
	}
	// Simulate a crash after the settings rewrite but before the database
	// swap: the live file is 2.0, the only exclusions are in the backup.
	if _, err := settings.MigrateLegacyFile(settingsPath); err != nil {
		t.Fatalf("migrate settings before database: %v", err)
	}

	prepareLegacyStorage(ctx, paths)

	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatalf("open migrated database: %v", err)
	}
	permissions, err := db.ListSourceAppPermissions(ctx)
	if err != nil {
		db.Close()
		t.Fatalf("list permissions: %v", err)
	}
	if len(permissions) != 1 || permissions[0].AppID != "com.example.editor" {
		db.Close()
		t.Fatalf("permissions = %+v", permissions)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close migrated database: %v", err)
	}
}

func TestRecoverLegacySwapRestoresOriginalDatabase(t *testing.T) {
	paths := legacyPaths(t)
	createLegacyDatabase(t, filepath.Join(paths.DB, "clipboard.db"))

	backupDir := filepath.Join(paths.State, "legacy-backup", "manual")
	originalDir := filepath.Join(backupDir, "db-original")
	if err := copyDatabaseDir(paths.DB, originalDir); err != nil {
		t.Fatalf("copy original database: %v", err)
	}
	if err := os.RemoveAll(paths.DB); err != nil {
		t.Fatalf("simulate interrupted swap: %v", err)
	}
	marker := legacyMigrationMarker{
		Version: 1, Status: "swapping", Source: "1.1.0", Backup: backupDir,
		MigratedAt: time.Now().UTC(),
	}
	if err := writeLegacyMarker(paths, marker); err != nil {
		t.Fatalf("write swapping marker: %v", err)
	}

	recoverLegacySwap(paths)

	var version int
	db, err := sql.Open("sqlite", "file:"+filepath.Join(paths.DB, "clipboard.db")+"?mode=ro")
	if err != nil {
		t.Fatalf("open restored database: %v", err)
	}
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		db.Close()
		t.Fatalf("read restored database: %v", err)
	}
	db.Close()
	if version != 0 {
		t.Fatalf("restored database version = %d, want legacy 0", version)
	}
	got, err := readLegacyMarker(paths)
	if err != nil {
		t.Fatalf("read marker after recovery: %v", err)
	}
	if got.Status != "failed" {
		t.Fatalf("marker after recovery = %+v", got)
	}
}

func TestRecoverLegacySwapFinalizesCompletedSwap(t *testing.T) {
	paths := legacyPaths(t)
	backupDir := filepath.Join(paths.State, "legacy-backup", "manual")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		t.Fatalf("create backup dir: %v", err)
	}
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatalf("create current database: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close current database: %v", err)
	}
	marker := legacyMigrationMarker{
		Version: 1, Status: "swapping", Source: "1.1.0", Backup: backupDir,
		MigratedAt: time.Now().UTC(),
	}
	if err := writeLegacyMarker(paths, marker); err != nil {
		t.Fatalf("write swapping marker: %v", err)
	}

	recoverLegacySwap(paths)

	got, err := readLegacyMarker(paths)
	if err != nil {
		t.Fatalf("read marker after recovery: %v", err)
	}
	if got.Status != "done" {
		t.Fatalf("marker after recovery = %+v", got)
	}
}

func TestMigrateLegacyDatabaseFailureStartsEmpty(t *testing.T) {
	ctx := context.Background()
	paths := legacyPaths(t)
	dbPath := filepath.Join(paths.DB, "clipboard.db")
	createLegacyDatabase(t, dbPath)

	raw, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatalf("open legacy database: %v", err)
	}
	if _, err := raw.Exec("UPDATE clipboard_items SET kind = 'unsupported' WHERE id = 'item-text'"); err != nil {
		raw.Close()
		t.Fatalf("make legacy database unimportable: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close legacy database: %v", err)
	}

	if err := migrateLegacyDatabase(ctx, paths, nil); err == nil {
		t.Fatal("expected the incompatible legacy row to fail")
	}

	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatalf("open empty fallback database: %v", err)
	}
	page, err := db.Page(ctx, database.Query{Limit: 10})
	if err != nil {
		db.Close()
		t.Fatalf("page fallback database: %v", err)
	}
	if page.Total != 0 {
		db.Close()
		t.Fatalf("fallback page = %+v", page)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close fallback database: %v", err)
	}

	backupDir := filepath.Join(paths.State, "legacy-backup")
	entries, err := os.ReadDir(backupDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("legacy backups = %v, err = %v", entries, err)
	}
	failedPath := filepath.Join(backupDir, entries[0].Name(), "db-failed", "clipboard.db")
	var failedVersion int
	query, err := sql.Open("sqlite", "file:"+failedPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open failed legacy backup: %v", err)
	}
	if err := query.QueryRow("PRAGMA user_version").Scan(&failedVersion); err != nil {
		query.Close()
		t.Fatalf("read failed legacy backup: %v", err)
	}
	query.Close()
	if failedVersion != 0 {
		t.Fatalf("failed legacy version = %d", failedVersion)
	}
}
