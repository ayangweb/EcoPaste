package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

func TestLoadMigrationsRejectsInvalidFiles(t *testing.T) {
	baseline := "CREATE TABLE items (id TEXT PRIMARY KEY);"
	next := "ALTER TABLE items ADD COLUMN name TEXT;"
	tests := []struct {
		name    string
		files   fstest.MapFS
		wantErr string
	}{
		{
			name: "wrong first version",
			files: fstest.MapFS{
				"migrations/0001_init.sql": &fstest.MapFile{Data: []byte(baseline)},
			},
			wantErr: "must be version 2",
		},
		{
			name: "version gap",
			files: fstest.MapFS{
				"migrations/0002_baseline.sql": &fstest.MapFile{Data: []byte(baseline)},
				"migrations/0004_gap.sql":      &fstest.MapFile{Data: []byte(next)},
			},
			wantErr: "want 3",
		},
		{
			name: "invalid filename",
			files: fstest.MapFS{
				"migrations/0002_baseline.sql": &fstest.MapFile{Data: []byte(baseline)},
				"migrations/README.md":         &fstest.MapFile{Data: []byte("docs")},
			},
			wantErr: "invalid migration filename",
		},
		{
			name: "nested directory",
			files: fstest.MapFS{
				"migrations/0002_baseline.sql":      &fstest.MapFile{Data: []byte(baseline)},
				"migrations/nested/0003_nested.sql": &fstest.MapFile{Data: []byte(next)},
			},
			wantErr: "must be a file",
		},
		{
			name: "empty migration",
			files: fstest.MapFS{
				"migrations/0002_baseline.sql": &fstest.MapFile{Data: []byte(" \n\t")},
			},
			wantErr: "is empty",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadMigrations(tt.files, "migrations")
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
			}
		})
	}

	lr, _ := newMigration(2, "0002_baseline.sql", "SELECT 1;\n")
	crlf, _ := newMigration(2, "0002_baseline.sql", "SELECT 1;\r\n")
	if lr.checksum != crlf.checksum || lr.sql != crlf.sql {
		t.Fatalf("line endings changed migration: %+v vs %+v", lr, crlf)
	}
}

func TestOpenAppliesEmbeddedMigrationsOnce(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "clipboard.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	records := readAppliedMigrations(t, db.conn())
	if len(records) != len(embeddedMigrations) {
		t.Fatalf("applied migrations = %d, want %d", len(records), len(embeddedMigrations))
	}
	for i, record := range records {
		want := embeddedMigrations[i]
		if record.version != want.version || record.name != want.name || record.checksum != want.checksum {
			t.Fatalf("record %d = %+v, want %+v", i, record, want)
		}
	}
	var version int
	if err := db.conn().QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Fatalf("schema version = %d, want %d", version, schemaVersion)
	}
	var appliedAt string
	if err := db.conn().QueryRowContext(ctx, "SELECT applied_at FROM schema_migrations WHERE version = ?", schemaVersion).Scan(&appliedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := time.Parse(timestampLayout, appliedAt); err != nil {
		t.Fatalf("applied_at = %q: %v", appliedAt, err)
	}
	itemID, _, err := db.Upsert(ctx, testItem(KindText, "kept", "kept"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetItemShortcut(ctx, itemID, "Alt+1"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if got := readAppliedMigrations(t, reopened.conn()); !reflect.DeepEqual(got, records) {
		t.Fatalf("repeated Open changed migration history:\ngot  %+v\nwant %+v", got, records)
	}
	item, err := reopened.FindByID(ctx, itemID)
	if err != nil || item == nil || item.Shortcut != "Alt+1" {
		t.Fatalf("reopened item = %+v, %v", item, err)
	}
}

func TestOpenAdoptsReleasedBaselineDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "clipboard.db")
	createBaselineDatabase(t, path)

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	records := readAppliedMigrations(t, db.conn())
	if len(records) != 2 || records[0].version != 2 || records[1].version != 3 {
		t.Fatalf("applied migrations = %+v", records)
	}
	if records[0].checksum != embeddedMigrations[0].checksum {
		t.Fatal("adopted baseline checksum does not match embedded baseline")
	}
	var version int
	if err := db.conn().QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Fatalf("schema version = %d, want %d", version, schemaVersion)
	}
	item, err := db.FindByID(ctx, "legacy-item")
	if err != nil || item == nil || item.Content != "legacy content" || item.Shortcut != "" {
		t.Fatalf("legacy item = %+v, %v", item, err)
	}
	if err := db.SetItemShortcut(ctx, "legacy-item", "Alt+2"); err != nil {
		t.Fatal(err)
	}
}

func TestOpenRollsBackFailedMigrationOnReleasedBaseline(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "clipboard.db")
	createBaselineDatabase(t, path)

	raw, err := sql.Open("sqlite", databaseURI(path)+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	broken, err := newMigration(3, "0003_item_shortcuts.sql", "ALTER TABLE clipboard_items ADD COLUMN shortcut TEXT; UPDATE missing_table SET value = 1;")
	if err != nil {
		t.Fatal(err)
	}
	err = migrateDatabase(ctx, raw, []migration{embeddedMigrations[0], broken})
	if err == nil || !strings.Contains(err.Error(), "0003_item_shortcuts.sql") {
		raw.Close()
		t.Fatalf("migration error = %v", err)
	}
	assertBaselineUnchanged(t, raw)
	raw.Close()

	db, err := Open(path)
	if err != nil {
		t.Fatalf("retry migration: %v", err)
	}
	defer db.Close()
	item, err := db.FindByID(ctx, "legacy-item")
	if err != nil || item == nil || item.Content != "legacy content" {
		t.Fatalf("legacy item after retry = %+v, %v", item, err)
	}
	if records := readAppliedMigrations(t, db.conn()); len(records) != 2 {
		t.Fatalf("applied migrations after retry = %+v", records)
	}
}

func TestOpenRejectsTamperedOrNewerMigrationHistory(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "clipboard.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	raw, err := sql.Open("sqlite", databaseURI(path)+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.ExecContext(ctx, `UPDATE schema_migrations SET checksum = 'tampered' WHERE version = ?`, schemaVersion); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		raw.Close()
		t.Fatalf("checksum tamper error = %v", err)
	}
	if _, err := raw.ExecContext(ctx, `UPDATE schema_migrations SET checksum = ? WHERE version = ?`, embeddedMigrations[len(embeddedMigrations)-1].checksum, schemaVersion); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, ?, ?)`,
		schemaVersion+1, "9999_future.sql", "future", now()); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "newer than supported version") {
		raw.Close()
		t.Fatalf("newer schema error = %v", err)
	}
	var version int
	if err := raw.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if version != schemaVersion {
		raw.Close()
		t.Fatalf("schema version changed by rejected migration: %d", version)
	}
	raw.Close()

	legacyPath := filepath.Join(t.TempDir(), "legacy-version.db")
	createBaselineDatabase(t, legacyPath)
	legacyRaw, err := sql.Open("sqlite", databaseURI(legacyPath)+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacyRaw.ExecContext(ctx, "PRAGMA user_version = 99"); err != nil {
		legacyRaw.Close()
		t.Fatal(err)
	}
	legacyRaw.Close()
	if _, err := Open(legacyPath); err == nil || !strings.Contains(err.Error(), "unsupported database schema version: 99") {
		t.Fatalf("unsupported version error = %v", err)
	}
}

func TestMigrateDatabaseSerializesConcurrentStartups(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "clipboard.db")
	dsn := databaseURI(path) + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate"
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			db, err := sql.Open("sqlite", dsn)
			if err != nil {
				errs <- err
				return
			}
			defer db.Close()
			db.SetMaxOpenConns(1)
			errs <- migrateDatabase(ctx, db, embeddedMigrations)
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent migration: %v", err)
		}
	}

	db, err := sql.Open("sqlite", databaseURI(path)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	records := readAppliedMigrations(t, db)
	if len(records) != len(embeddedMigrations) {
		t.Fatalf("applied migrations = %d, want %d", len(records), len(embeddedMigrations))
	}
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Fatalf("schema version = %d, want %d", version, schemaVersion)
	}
}

func createBaselineDatabase(t *testing.T, path string) {
	t.Helper()
	raw, err := sql.Open("sqlite", databaseURI(path)+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(embeddedMigrations[0].sql); err != nil {
		t.Fatalf("create baseline schema: %v", err)
	}
	if _, err := raw.Exec("PRAGMA user_version = 2"); err != nil {
		t.Fatalf("set baseline version: %v", err)
	}
	if _, err := raw.Exec(
		`INSERT INTO clipboard_items (id, kind, content, content_hash, created_at, updated_at)
		 VALUES ('legacy-item', 'text', 'legacy content', 'legacy-hash', ?, ?)`,
		now(), now(),
	); err != nil {
		t.Fatalf("insert baseline item: %v", err)
	}
}

func assertBaselineUnchanged(t *testing.T, raw *sql.DB) {
	t.Helper()
	ctx := context.Background()
	var version int
	if err := raw.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 2 {
		t.Fatalf("schema version after failed migration = %d, want 2", version)
	}
	var hasTracking int
	if err := raw.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'schema_migrations'
	)`).Scan(&hasTracking); err != nil {
		t.Fatal(err)
	}
	if hasTracking != 0 {
		t.Fatal("failed migration left schema_migrations table behind")
	}
	rows, err := raw.QueryContext(ctx, "PRAGMA table_info(clipboard_items)")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			t.Fatal(err)
		}
		if name == "shortcut" {
			t.Fatal("failed migration left shortcut column behind")
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	var content string
	if err := raw.QueryRowContext(ctx, `SELECT content FROM clipboard_items WHERE id = 'legacy-item'`).Scan(&content); err != nil {
		t.Fatal(err)
	}
	if content != "legacy content" {
		t.Fatalf("legacy item content = %q", content)
	}
}

func readAppliedMigrations(t *testing.T, db *sql.DB) []appliedMigration {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), `SELECT version, name, checksum FROM schema_migrations ORDER BY version`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var records []appliedMigration
	for rows.Next() {
		var record appliedMigration
		if err := rows.Scan(&record.version, &record.name, &record.checksum); err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return records
}
