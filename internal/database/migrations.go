package database

import (
	"context"
	"database/sql"
	"fmt"
)

// baselineSchemaVersion is the schema shipped with EcoPaste 2.0.0.
const baselineSchemaVersion = 2

// schemaVersion is the current database schema version.
const schemaVersion = 3

type schemaMigration struct {
	version    int
	statements string
}

// schemaMigrations run in order after the 2.0.0 baseline schema. Released
// migrations must not be edited; add a new entry instead.
var schemaMigrations = []schemaMigration{
	{
		version: 3,
		statements: `CREATE TABLE clipboard_item_formats (
    item_id TEXT NOT NULL REFERENCES clipboard_items(id) ON DELETE CASCADE,
    format  TEXT NOT NULL,
    content TEXT NOT NULL,
    PRIMARY KEY (item_id, format)
);
CREATE INDEX idx_clipboard_item_formats_format ON clipboard_item_formats (format);`,
	},
}

func applyMigrations(ctx context.Context, tx *sql.Tx, from int) error {
	version := from
	for _, migration := range schemaMigrations {
		if migration.version <= version {
			continue
		}
		if migration.version != version+1 {
			return fmt.Errorf("missing database migration for schema version %d", version+1)
		}
		if _, err := tx.ExecContext(ctx, migration.statements); err != nil {
			return fmt.Errorf("migrate database schema to version %d: %w", migration.version, err)
		}
		version = migration.version
	}
	if version != schemaVersion {
		return fmt.Errorf("database schema migration ended at version %d, want %d", version, schemaVersion)
	}
	return nil
}
