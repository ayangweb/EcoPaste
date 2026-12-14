package database

import (
	"context"
	"fmt"

	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

// SeedSourceAppPermissions inserts permissions that do not exist yet. Existing
// rows keep their mode and origin, so seeding never overwrites a user choice.
func (d *DB) SeedSourceAppPermissions(ctx context.Context, permissions []sourceapp.Permission) error {
	const query = `INSERT OR IGNORE INTO clipboard_app_permissions
		(app_id, mode, origin, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`
	timestamp := now()
	for _, permission := range permissions {
		if permission.AppID == "" || !sourceapp.IsMode(permission.Mode) || !sourceapp.IsOrigin(permission.Origin) {
			continue
		}
		if _, err := d.sql.ExecContext(ctx, query,
			permission.AppID, permission.Mode.String(), string(permission.Origin), timestamp, timestamp); err != nil {
			return fmt.Errorf("seed source app permission: %w", err)
		}
	}
	return nil
}

// ListSourceAppPermissions returns every configured application ordered by id.
func (d *DB) ListSourceAppPermissions(ctx context.Context) ([]sourceapp.Permission, error) {
	const query = `SELECT app_id, mode, origin FROM clipboard_app_permissions ORDER BY app_id ASC`
	rows, err := d.sql.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list source app permissions: %w", err)
	}
	defer rows.Close()

	var permissions []sourceapp.Permission
	for rows.Next() {
		var (
			id, modeText, origin string
		)
		if err := rows.Scan(&id, &modeText, &origin); err != nil {
			return nil, fmt.Errorf("scan source app permission: %w", err)
		}
		mode, ok := sourceapp.ParseMode(modeText)
		if !ok {
			return nil, fmt.Errorf("invalid source app permission mode: %q", modeText)
		}
		permission := sourceapp.Permission{
			AppID: id, Mode: mode, Origin: sourceapp.Origin(origin),
		}
		permissions = append(permissions, permission)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read source app permissions: %w", err)
	}
	return permissions, nil
}

// SaveSourceAppPermission stores one application's mode and origin. The row is
// always kept, including when the user selects "allowed", because the origin
// records that the choice was deliberate.
func (d *DB) SaveSourceAppPermission(ctx context.Context, id string, mode sourceapp.Mode, origin sourceapp.Origin) error {
	if id == "" || !sourceapp.IsMode(mode) || !sourceapp.IsOrigin(origin) {
		return fmt.Errorf("invalid source app permission: id=%q mode=%q origin=%q", id, mode.String(), origin)
	}
	const query = `INSERT INTO clipboard_app_permissions
		(app_id, mode, origin, created_at, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(app_id) DO UPDATE SET
			mode = excluded.mode,
			origin = excluded.origin,
			updated_at = excluded.updated_at`
	timestamp := now()
	if _, err := d.sql.ExecContext(ctx, query, id, mode.String(), string(origin), timestamp, timestamp); err != nil {
		return fmt.Errorf("save source app permission: %w", err)
	}
	return nil
}

// ResetSourceAppPermissions replaces every permission with the seeded defaults
// and returns the ids that had a stored row, so callers can clean metadata that
// only existed for those permissions.
func (d *DB) ResetSourceAppPermissions(ctx context.Context, defaults []sourceapp.Permission) ([]string, error) {
	var removed []string
	const listQuery = `SELECT app_id FROM clipboard_app_permissions ORDER BY app_id ASC`
	rows, err := d.sql.QueryContext(ctx, listQuery)
	if err != nil {
		return nil, fmt.Errorf("list source app permissions before reset: %w", err)
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan source app permission before reset: %w", err)
		}
		removed = append(removed, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("read source app permissions before reset: %w", err)
	}
	rows.Close()

	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin source app permission reset: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM clipboard_app_permissions`); err != nil {
		return nil, fmt.Errorf("clear source app permissions: %w", err)
	}
	timestamp := now()
	const insert = `INSERT INTO clipboard_app_permissions
		(app_id, mode, origin, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`
	for _, permission := range defaults {
		if permission.AppID == "" || !sourceapp.IsMode(permission.Mode) {
			continue
		}
		if _, err := tx.ExecContext(ctx, insert, permission.AppID,
			permission.Mode.String(), string(sourceapp.OriginSystem), timestamp, timestamp); err != nil {
			return nil, fmt.Errorf("restore default source app permission: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit source app permission reset: %w", err)
	}
	return removed, nil
}
