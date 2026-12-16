package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

// MergeResult reports how a backup merge changed the current database.
type MergeResult struct {
	Items   int64
	Skipped int64
}

// MergeBackup inserts backup rows that are missing from the current
// database. Existing IDs and (kind, content_hash) pairs keep their current
// metadata.
func (d *DB) MergeBackup(ctx context.Context, backup *DB) (MergeResult, error) {
	var result MergeResult
	if backup == nil {
		return result, fmt.Errorf("backup database is nil")
	}
	tx, err := d.conn().BeginTx(ctx, nil)
	if err != nil {
		return result, fmt.Errorf("begin backup merge: %w", err)
	}
	defer tx.Rollback()

	if err := mergeGroups(ctx, tx, backup); err != nil {
		return result, err
	}
	if err := mergeApps(ctx, tx, backup); err != nil {
		return result, err
	}
	if err := mergeSourceAppPermissions(ctx, tx, backup); err != nil {
		return result, err
	}
	if err := mergeFileIcons(ctx, tx, backup); err != nil {
		return result, err
	}
	if err := mergeItems(ctx, tx, backup, &result); err != nil {
		return result, err
	}
	if err := tx.Commit(); err != nil {
		return result, fmt.Errorf("commit backup merge: %w", err)
	}
	return result, nil
}

func mergeGroups(ctx context.Context, tx *sql.Tx, backup *DB) error {
	rows, err := backup.conn().QueryContext(ctx, `SELECT id, name, created_at, updated_at FROM clipboard_groups`)
	if err != nil {
		return fmt.Errorf("read backup groups: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, createdAt, updatedAt string
		if err := rows.Scan(&id, &name, &createdAt, &updatedAt); err != nil {
			return fmt.Errorf("scan backup group: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO clipboard_groups
			(id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`, id, name, createdAt, updatedAt); err != nil {
			return fmt.Errorf("merge backup group: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read backup groups: %w", err)
	}
	return nil
}

func mergeApps(ctx context.Context, tx *sql.Tx, backup *DB) error {
	rows, err := backup.conn().QueryContext(ctx, `SELECT id, name, icon_file,
		created_at, updated_at FROM clipboard_apps`)
	if err != nil {
		return fmt.Errorf("read backup apps: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id, name, createdAt, updatedAt string
			iconFile                       sql.NullString
		)
		if err := rows.Scan(&id, &name, &iconFile, &createdAt, &updatedAt); err != nil {
			return fmt.Errorf("scan backup app: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO clipboard_apps
			(id, name, icon_file, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			id, name, iconFile, createdAt, updatedAt); err != nil {
			return fmt.Errorf("merge backup app: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read backup apps: %w", err)
	}
	return nil
}

func mergeSourceAppPermissions(ctx context.Context, tx *sql.Tx, backup *DB) error {
	err := backup.readPermissions(ctx, func(permission sourceapp.Permission, created, updated string) error {
		return writePermission(ctx, tx, upsertPermission, permission, created, updated)
	})
	if err != nil {
		return fmt.Errorf("merge backup source app permissions: %w", err)
	}
	return nil
}

func mergeFileIcons(ctx context.Context, tx *sql.Tx, backup *DB) error {
	rows, err := backup.conn().QueryContext(ctx, `SELECT cache_key, icon_file,
		created_at, updated_at FROM file_type_icons`)
	if err != nil {
		return fmt.Errorf("read backup file icons: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var cacheKey, iconFile, createdAt, updatedAt string
		if err := rows.Scan(&cacheKey, &iconFile, &createdAt, &updatedAt); err != nil {
			return fmt.Errorf("scan backup file icon: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO file_type_icons
			(cache_key, icon_file, created_at, updated_at) VALUES (?, ?, ?, ?)`,
			cacheKey, iconFile, createdAt, updatedAt); err != nil {
			return fmt.Errorf("merge backup file icon: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read backup file icons: %w", err)
	}
	return nil
}

func mergeItems(ctx context.Context, tx *sql.Tx, backup *DB, result *MergeResult) error {
	formats, err := backup.allItemFormats(ctx)
	if err != nil {
		return err
	}
	rows, err := backup.conn().QueryContext(ctx,
		"SELECT "+itemColumns+" FROM clipboard_items ORDER BY created_at ASC")
	if err != nil {
		return fmt.Errorf("read backup items: %w", err)
	}
	defer rows.Close()
	statement, err := tx.PrepareContext(ctx, `INSERT INTO clipboard_items
		(id, kind, sub_kind, group_id, source_app_id, content, content_hash, search_text,
		 summary, file_types, size, width, height, use_count, is_favorite, is_pinned,
		 is_sensitive, note, created_at, updated_at)
		SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
		WHERE NOT EXISTS (
			SELECT 1 FROM clipboard_items WHERE kind = ? AND content_hash = ?
		)`)
	if err != nil {
		return fmt.Errorf("prepare backup item merge: %w", err)
	}
	defer statement.Close()
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return fmt.Errorf("scan backup item: %w", err)
		}
		args := appendItemArgs(make([]any, 0, 22), item)
		args = append(args, item.Kind, item.ContentHash)
		inserted, err := statement.ExecContext(ctx, args...)
		if err != nil {
			return fmt.Errorf("merge backup item: %w", err)
		}
		affected, err := inserted.RowsAffected()
		if err != nil {
			return fmt.Errorf("check merged item: %w", err)
		}
		if affected == 0 {
			result.Skipped++
		} else {
			if err := writeFormats(ctx, tx, item.ID, formats[item.ID]); err != nil {
				return err
			}
			result.Items++
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read backup items: %w", err)
	}
	return nil
}

func (d *DB) allItemFormats(ctx context.Context) (map[string][]ItemFormat, error) {
	rows, err := d.conn().QueryContext(ctx,
		"SELECT item_id, format, content FROM clipboard_item_formats ORDER BY item_id, format")
	if err != nil {
		return nil, fmt.Errorf("read backup item formats: %w", err)
	}
	defer rows.Close()
	formats := map[string][]ItemFormat{}
	for rows.Next() {
		var itemID, kind, content string
		if err := rows.Scan(&itemID, &kind, &content); err != nil {
			return nil, fmt.Errorf("scan backup item format: %w", err)
		}
		formats[itemID] = append(formats[itemID], ItemFormat{Kind: Format(kind), Content: content})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read backup item formats: %w", err)
	}
	return formats, nil
}
