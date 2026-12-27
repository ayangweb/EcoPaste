package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

const (
	migrationsDir = "migrations"
	// baselineSchemaVersion is the released 2.0.0 schema, stored as
	// 0002_baseline.sql. Existing 2.x databases carry this PRAGMA user_version
	// without a schema_migrations table, so the runner adopts them at this
	// version before applying newer migrations.
	baselineSchemaVersion = 2
)

const createSchemaMigrationsTable = `CREATE TABLE schema_migrations (
    version    INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    checksum   TEXT NOT NULL,
    applied_at TEXT NOT NULL
)`

var migrationNamePattern = regexp.MustCompile(`^(\d{4})_([a-z0-9_]+)\.sql$`)

type migration struct {
	version  int
	name     string
	sql      string
	checksum string
}

type appliedMigration struct {
	version  int
	name     string
	checksum string
}

var (
	embeddedMigrations = mustLoadMigrations()
	// schema is the concatenated migration SQL, used to rebuild a table
	// definition when SQLite needs to replace an unnamed CHECK constraint.
	schema = joinMigrationSQL(embeddedMigrations)
	// schemaVersion is the latest embedded migration version. A released 1.x
	// database is imported into a fresh database at startup; Open adopts the
	// released 2.0.0 baseline and applies pending migrations, and rejects
	// unknown or newer schemas.
	schemaVersion = embeddedMigrations[len(embeddedMigrations)-1].version
)

func mustLoadMigrations() []migration {
	migrations, err := loadMigrations(migrationFS, migrationsDir)
	if err != nil {
		panic(fmt.Sprintf("database: load embedded migrations: %v", err))
	}
	return migrations
}

func joinMigrationSQL(migrations []migration) string {
	statements := make([]string, 0, len(migrations))
	for _, m := range migrations {
		statements = append(statements, m.sql)
	}
	return strings.Join(statements, "\n\n")
}

func loadMigrations(fsys fs.FS, dir string) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	migrations := make([]migration, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			return nil, fmt.Errorf("migration %q must be a file", entry.Name())
		}
		name := entry.Name()
		match := migrationNamePattern.FindStringSubmatch(name)
		if match == nil {
			return nil, fmt.Errorf("invalid migration filename %q", name)
		}
		version, err := strconv.Atoi(match[1])
		if err != nil || version <= 0 {
			return nil, fmt.Errorf("invalid migration version in %q", name)
		}
		if len(migrations) == 0 {
			if version != baselineSchemaVersion {
				return nil, fmt.Errorf("first migration %q must be version %d", name, baselineSchemaVersion)
			}
		} else if want := migrations[len(migrations)-1].version + 1; version != want {
			return nil, fmt.Errorf("migration %q has version %d, want %d", name, version, want)
		}
		content, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", name, err)
		}
		m, err := newMigration(version, name, string(content))
		if err != nil {
			return nil, err
		}
		migrations = append(migrations, m)
	}
	if len(migrations) == 0 {
		return nil, errors.New("no database migrations found")
	}
	return migrations, nil
}

func newMigration(version int, name, content string) (migration, error) {
	// .gitattributes pins SQL files to LF, and normalizing here keeps checksums
	// stable even if a source archive uses CRLF line endings.
	content = strings.ReplaceAll(content, "\r\n", "\n")
	statement := strings.TrimSpace(content)
	if statement == "" {
		return migration{}, fmt.Errorf("migration %q is empty", name)
	}
	sum := sha256.Sum256([]byte(content))
	return migration{
		version:  version,
		name:     name,
		sql:      statement,
		checksum: hex.EncodeToString(sum[:]),
	}, nil
}

func (d *DB) ensureSchema(ctx context.Context) error {
	return migrateDatabase(ctx, d.conn(), embeddedMigrations)
}

// migrateDatabase brings db to the latest embedded migration in one SQLite
// transaction. A failure or process exit rolls every pending migration back,
// leaving the previous schema and user_version intact for the next startup.
func migrateDatabase(ctx context.Context, db *sql.DB, migrations []migration) error {
	if len(migrations) == 0 {
		return errors.New("database has no migrations")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin database migration: %w", err)
	}
	defer tx.Rollback()

	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("read database schema version: %w", err)
	}
	var hasTracking int
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM sqlite_schema
		WHERE type = 'table' AND name = 'schema_migrations'
	)`).Scan(&hasTracking); err != nil {
		return fmt.Errorf("inspect database migration history: %w", err)
	}

	applied := make([]appliedMigration, 0, len(migrations))
	switch {
	case hasTracking == 1:
		rows, err := tx.QueryContext(ctx, `SELECT version, name, checksum FROM schema_migrations ORDER BY version`)
		if err != nil {
			return fmt.Errorf("read database migration history: %w", err)
		}
		for rows.Next() {
			var record appliedMigration
			if err := rows.Scan(&record.version, &record.name, &record.checksum); err != nil {
				rows.Close()
				return fmt.Errorf("scan database migration history: %w", err)
			}
			applied = append(applied, record)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("read database migration history: %w", err)
		}
		rows.Close()
		if len(applied) == 0 {
			var hasOtherSchema int
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
				SELECT 1 FROM sqlite_schema WHERE name <> 'schema_migrations'
			)`).Scan(&hasOtherSchema); err != nil {
				return fmt.Errorf("inspect database schema: %w", err)
			}
			if hasOtherSchema == 1 {
				return errors.New("database schema has no migration history")
			}
			if version != 0 {
				return fmt.Errorf("database schema version %d does not match migration history", version)
			}
		}
	default:
		var hasSchema int
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sqlite_schema)").Scan(&hasSchema); err != nil {
			return fmt.Errorf("inspect database schema: %w", err)
		}
		if hasSchema == 1 {
			if version == 0 {
				return errors.New("database schema has no version")
			}
			if version != migrations[0].version {
				return fmt.Errorf("unsupported database schema version: %d", version)
			}
			var hasItems int
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
				SELECT 1 FROM sqlite_schema
				WHERE type = 'table' AND name = 'clipboard_items'
			)`).Scan(&hasItems); err != nil {
				return fmt.Errorf("inspect database schema: %w", err)
			}
			if hasItems == 0 {
				return fmt.Errorf("unsupported database schema version: %d", version)
			}
			if err := createTrackingTable(ctx, tx); err != nil {
				return err
			}
			baseline := migrations[0]
			if err := recordMigration(ctx, tx, baseline); err != nil {
				return err
			}
			applied = append(applied, appliedMigration{
				version:  baseline.version,
				name:     baseline.name,
				checksum: baseline.checksum,
			})
		} else {
			if version != 0 {
				return fmt.Errorf("unsupported database schema version: %d", version)
			}
			if err := createTrackingTable(ctx, tx); err != nil {
				return err
			}
		}
	}

	if err := verifyAppliedMigrations(applied, migrations); err != nil {
		return err
	}
	if len(applied) > 0 {
		if got, want := version, applied[len(applied)-1].version; got != want {
			return fmt.Errorf("database schema version %d does not match migration version %d", got, want)
		}
	}

	for _, m := range migrations[len(applied):] {
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			return fmt.Errorf("apply database migration %s: %w", m.name, err)
		}
		if err := recordMigration(ctx, tx, m); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.version)); err != nil {
			return fmt.Errorf("set database schema version %d: %w", m.version, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit database migrations: %w", err)
	}
	return nil
}

func verifyAppliedMigrations(applied []appliedMigration, migrations []migration) error {
	latest := migrations[len(migrations)-1].version
	if len(applied) > len(migrations) {
		return fmt.Errorf("database schema version %d is newer than supported version %d", applied[len(applied)-1].version, latest)
	}
	for i, actual := range applied {
		expected := migrations[i]
		if actual.version != expected.version {
			if actual.version > latest {
				return fmt.Errorf("database schema version %d is newer than supported version %d", actual.version, latest)
			}
			return fmt.Errorf("database migration history has version %d, want %d", actual.version, expected.version)
		}
		if actual.name != expected.name {
			return fmt.Errorf("database migration %d is recorded as %q, want %q", expected.version, actual.name, expected.name)
		}
		if actual.checksum != expected.checksum {
			return fmt.Errorf("database migration %s checksum mismatch: applied migration files must not be changed", expected.name)
		}
	}
	return nil
}

func createTrackingTable(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, createSchemaMigrationsTable); err != nil {
		return fmt.Errorf("create database migration history: %w", err)
	}
	return nil
}

func recordMigration(ctx context.Context, tx *sql.Tx, m migration) error {
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, ?, ?)`,
		m.version, m.name, m.checksum, now(),
	); err != nil {
		return fmt.Errorf("record database migration %s: %w", m.name, err)
	}
	return nil
}
