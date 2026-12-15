package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const (
	insertPermission = `INSERT INTO clipboard_app_permissions
		(app_id, mode, origin, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`
	upsertPermission = insertPermission + ` ON CONFLICT(app_id) DO UPDATE SET
		mode = excluded.mode, origin = excluded.origin, updated_at = excluded.updated_at`
)

// SeedSourceAppPermissions keeps explicit user choices, including allowances
// for password managers that would otherwise be blocked on every launch.
func (d *DB) SeedSourceAppPermissions(ctx context.Context, permissions []sourceapp.Permission) error {
	return d.storePermissions(ctx, insertPermission+` ON CONFLICT(app_id) DO NOTHING`, permissions)
}

// SaveSourceAppPermission keeps an explicit row even when all rules are off.
func (d *DB) SaveSourceAppPermission(ctx context.Context, id string, mode sourceapp.Mode, origin sourceapp.Origin) error {
	return d.storePermissions(ctx, upsertPermission, []sourceapp.Permission{{AppID: id, Mode: mode, Origin: origin}})
}

func (d *DB) storePermissions(ctx context.Context, query string, permissions []sourceapp.Permission) error {
	tx, err := d.conn().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin source app permission save: %w", err)
	}
	defer tx.Rollback()
	timestamp := now()
	for _, permission := range permissions {
		if err := writePermission(ctx, tx, query, permission, timestamp, timestamp); err != nil {
			return fmt.Errorf("save source app permission: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit source app permissions: %w", err)
	}
	return nil
}

// ListSourceAppPermissions returns every configured application ordered by id.
func (d *DB) ListSourceAppPermissions(ctx context.Context) ([]sourceapp.Permission, error) {
	var permissions []sourceapp.Permission
	err := d.readPermissions(ctx, func(permission sourceapp.Permission, _, _ string) error {
		permissions = append(permissions, permission)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return permissions, nil
}

func (d *DB) readPermissions(ctx context.Context, visit func(sourceapp.Permission, string, string) error) error {
	const query = `SELECT app_id, mode, origin, created_at, updated_at FROM clipboard_app_permissions ORDER BY app_id`
	rows, err := d.conn().QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("list source app permissions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var permission sourceapp.Permission
		var mode, created, updated string
		if err := rows.Scan(&permission.AppID, &mode, &permission.Origin, &created, &updated); err != nil {
			return fmt.Errorf("scan source app permission: %w", err)
		}
		var ok bool
		permission.Mode, ok = sourceapp.ParseMode(mode)
		if !ok || !validPermission(permission) {
			return errors.New("invalid stored source app permission")
		}
		if err := visit(permission, created, updated); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read source app permissions: %w", err)
	}
	return nil
}

func validPermission(permission sourceapp.Permission) bool {
	return permission.AppID != "" && sourceapp.IsOrigin(permission.Origin) && sourceapp.IsMode(permission.Mode)
}

const singleModeExpression = `mode IN ('allowed', 'blockCapture', 'blockWake', 'blockCaptureAndWake', 'copyPlain', 'pastePlain')`

func writePermission(ctx context.Context, tx *sql.Tx, query string, permission sourceapp.Permission, created, updated string) error {
	if !validPermission(permission) {
		return errors.New("invalid source app permission")
	}
	mode := permission.Mode.String()
	write := func() error {
		_, err := tx.ExecContext(ctx, query, permission.AppID, mode, permission.Origin, created, updated)
		return err
	}
	err := write()
	failure, ok := errors.AsType[*sqlite.Error](err)
	if !ok || failure.Code() != sqlite3.SQLITE_CONSTRAINT_CHECK ||
		!strings.Contains(failure.Error(), "CHECK constraint failed: "+singleModeExpression) {
		return err
	}
	if err := removeSingleModeCheck(ctx, tx); err != nil {
		return err
	}
	return write()
}

// SQLite cannot drop an unnamed CHECK. Only replace the exact permissions
// table that rejected the write, in the transaction that will retry it.
func removeSingleModeCheck(ctx context.Context, tx *sql.Tx) error {
	var definition string
	const lookup = `SELECT sql FROM sqlite_schema WHERE name = 'clipboard_app_permissions' AND type = 'table'
		AND NOT EXISTS (SELECT 1 FROM sqlite_schema WHERE tbl_name = 'clipboard_app_permissions'
			AND type IN ('index', 'trigger') AND sql IS NOT NULL)`
	if err := tx.QueryRowContext(ctx, lookup).Scan(&definition); err != nil {
		return fmt.Errorf("check source app permission table: %w", err)
	}
	const table = "CREATE TABLE clipboard_app_permissions"
	_, rest, found := strings.Cut(schema, table)
	columns, _, complete := strings.Cut(rest, ";")
	compact := func(text string) string { return strings.Join(strings.Fields(text), "") }
	before, after, hasCheck := strings.Cut(compact(definition), compact(",CHECK ("+singleModeExpression+")"))
	if !found || !complete || !hasCheck || before+after != compact(table+columns) {
		return errors.New("unexpected source app permission table")
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE clipboard_app_permissions_expanded`+columns+`;
		INSERT INTO clipboard_app_permissions_expanded (app_id, mode, origin, created_at, updated_at)
			SELECT app_id, mode, origin, created_at, updated_at FROM clipboard_app_permissions;
		DROP TABLE clipboard_app_permissions;
		ALTER TABLE clipboard_app_permissions_expanded RENAME TO clipboard_app_permissions`); err != nil {
		return fmt.Errorf("expand source app permissions: %w", err)
	}
	return nil
}

// ResetSourceAppPermissions replaces every permission with the seeded defaults
// and returns the IDs whose metadata may need cleanup.
func (d *DB) ResetSourceAppPermissions(ctx context.Context, defaults []sourceapp.Permission) ([]string, error) {
	tx, err := d.conn().BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin source app permission reset: %w", err)
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `DELETE FROM clipboard_app_permissions RETURNING app_id`)
	if err != nil {
		return nil, fmt.Errorf("clear source app permissions: %w", err)
	}
	defer rows.Close()
	var removed []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan removed source app permission: %w", err)
		}
		removed = append(removed, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read removed source app permissions: %w", err)
	}
	timestamp := now()
	for _, permission := range defaults {
		permission.Origin = sourceapp.OriginSystem
		if err := writePermission(ctx, tx, insertPermission, permission, timestamp, timestamp); err != nil {
			return nil, fmt.Errorf("restore default source app permission: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit source app permission reset: %w", err)
	}
	slices.Sort(removed)
	return removed, nil
}
