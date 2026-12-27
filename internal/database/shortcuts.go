package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ItemShortcut is one clipboard row bound to a global shortcut, with the text
// used to describe its action to the platform.
type ItemShortcut struct {
	ID       string
	Shortcut string
	Label    string
}

// SetItemShortcut replaces an item's global shortcut without touching
// updated_at. An empty value clears the binding.
func (d *DB) SetItemShortcut(ctx context.Context, id, shortcut string) error {
	result, err := d.conn().ExecContext(ctx,
		"UPDATE clipboard_items SET shortcut = NULLIF(?, '') WHERE id = ?", shortcut, id)
	if err != nil {
		return fmt.Errorf("set clipboard item shortcut: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check clipboard item shortcut update: %w", err)
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ItemShortcuts lists every item that has a global shortcut.
func (d *DB) ItemShortcuts(ctx context.Context) ([]ItemShortcut, error) {
	rows, err := d.conn().QueryContext(ctx, `
		SELECT id, shortcut,
			CASE
				WHEN trim(COALESCE(summary, '')) <> '' THEN trim(summary)
				WHEN kind = 'image' THEN ''
				ELSE substr(trim(content), 1, 80)
			END
		FROM clipboard_items
		WHERE shortcut IS NOT NULL AND shortcut <> ''
		ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list clipboard item shortcuts: %w", err)
	}
	defer rows.Close()
	var shortcuts []ItemShortcut
	for rows.Next() {
		var item ItemShortcut
		if err := rows.Scan(&item.ID, &item.Shortcut, &item.Label); err != nil {
			return nil, fmt.Errorf("scan clipboard item shortcut: %w", err)
		}
		shortcuts = append(shortcuts, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read clipboard item shortcuts: %w", err)
	}
	return shortcuts, nil
}

// IsItemShortcutUniqueViolation reports whether err comes from the unique
// shortcut index, so callers can present a conflict instead of a storage bug.
func IsItemShortcutUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var sqliteErr interface{ Code() int }
	if errors.As(err, &sqliteErr) {
		// SQLITE_CONSTRAINT_UNIQUE = 2067, SQLITE_CONSTRAINT = 19.
		return sqliteErr.Code() == 2067
	}
	return false
}
