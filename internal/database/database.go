package database

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

// DB owns the SQLite connection. One connection serializes writes, which
// keeps the watcher, cleanup and UI on a single writer without lock
// contention.
type DB struct {
	mu  sync.RWMutex
	sql *sql.DB
}

// schemaVersion is the current clipboard schema. A released 1.x database is
// imported into a fresh schema at startup; a 2.0.0 database is upgraded in
// place by ensureSchema.
const schemaVersion = 3

// oldestSupportedSchemaVersion is the first released 2.x schema that can be
// opened or migrated in place.
const oldestSupportedSchemaVersion = 2

// Open opens the clipboard database, initializing a new database when empty.
func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create database dir: %w", err)
	}
	dsn := databaseURI(path) +
		"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	d := &DB{sql: db}
	if err := d.ensureSchema(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec("PRAGMA journal_mode = WAL"); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable database WAL: %w", err)
	}
	return d, nil
}

// OpenSnapshot opens an existing backup database without changing its schema or contents.
func OpenSnapshot(ctx context.Context, path string) (*DB, error) {
	db, err := sql.Open("sqlite", databaseURI(path)+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open database snapshot: %w", err)
	}
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		db.Close()
		return nil, fmt.Errorf("read database snapshot schema version: %w", err)
	}
	if version < oldestSupportedSchemaVersion || version > schemaVersion {
		db.Close()
		return nil, fmt.Errorf("unsupported database schema version: %d", version)
	}
	return &DB{sql: db}, nil
}

func databaseURI(path string) string {
	path = filepath.ToSlash(path)
	// Windows drive paths need a leading slash to form a file:///C:/... URI;
	// without it SQLite reads "C:" as the URI authority.
	if runtime.GOOS == "windows" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// conn returns the current connection. The field is replaced by Reopen when
// the data root changes, so every access goes through the lock.
func (d *DB) conn() *sql.DB {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.sql
}

// Close flushes and closes the database.
func (d *DB) Close() error { return d.conn().Close() }

// Reopen switches the live connection to the database at path. The new
// connection is opened and validated before the current one is closed, so a
// failed open leaves the running connection usable.
func (d *DB) Reopen(path string) error {
	next, err := Open(path)
	if err != nil {
		return err
	}
	d.mu.Lock()
	old := d.sql
	d.sql = next.sql
	next.sql = nil
	d.mu.Unlock()
	if old != nil {
		return old.Close()
	}
	return nil
}

// queryStringSet reads one text column into a set, collapsing duplicates.
func (d *DB) queryStringSet(ctx context.Context, query string, args ...any) (map[string]struct{}, error) {
	rows, err := d.conn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	values := map[string]struct{}{}
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values[value] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

func (d *DB) ensureSchema(ctx context.Context) error {
	tx, err := d.conn().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin database initialization: %w", err)
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("read database schema version: %w", err)
	}
	if version != 0 && (version < oldestSupportedSchemaVersion || version > schemaVersion) {
		return fmt.Errorf("unsupported database schema version: %d", version)
	}
	if version == 0 {
		var hasSchema bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sqlite_schema)").Scan(&hasSchema); err != nil {
			return fmt.Errorf("inspect database schema: %w", err)
		}
		if hasSchema {
			return fmt.Errorf("database schema has no version")
		}
		if _, err := tx.ExecContext(ctx, schema); err != nil {
			return fmt.Errorf("create database schema: %w", err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
			return fmt.Errorf("set database schema version: %w", err)
		}
	} else if version < schemaVersion {
		if err := migrateSchema(ctx, tx, version); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
			return fmt.Errorf("set database schema version: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit database schema: %w", err)
	}
	return nil
}

// migrateSchema upgrades a released database in place. Older 2.x versions are
// migrated step by step so each schema change stays explicit and testable.
func migrateSchema(ctx context.Context, tx *sql.Tx, version int) error {
	for version < schemaVersion {
		switch version {
		case 2:
			if _, err := tx.ExecContext(ctx,
				"ALTER TABLE clipboard_items ADD COLUMN ocr_indexed INTEGER NOT NULL DEFAULT 0"); err != nil {
				return fmt.Errorf("add clipboard_items.ocr_indexed: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE clipboard_items SET ocr_indexed = 1
				WHERE kind = 'image' AND search_text IS NOT NULL AND TRIM(search_text) <> ''`); err != nil {
				return fmt.Errorf("mark indexed images: %w", err)
			}
			version = 3
		default:
			return fmt.Errorf("no database migration from schema version %d", version)
		}
	}
	return nil
}

// Fixed-width UTC timestamps keep SQLite's text ordering chronological.
const timestampLayout = "2006-01-02T15:04:05.000000000Z"

func formatTime(value time.Time) string { return value.UTC().Format(timestampLayout) }

func now() string { return formatTime(time.Now()) }

func parseTime(value string) time.Time {
	parsed, _ := time.Parse(timestampLayout, value)
	return parsed
}
