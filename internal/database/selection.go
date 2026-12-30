package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

var ErrSelectionChanged = errors.New("clipboard selection changed")

// MatchingItems takes a lightweight snapshot in exactly the order of Page.
// No text, paths, icons or thumbnails are needed for select-all.
func (d *DB) MatchingItems(ctx context.Context, q Query, visit func(Item)) error {
	where, args := filterSQL(q)
	rows, err := d.conn().QueryContext(ctx, "SELECT id,kind,group_id,is_favorite,is_pinned FROM clipboard_items"+where+" ORDER BY "+historyOrder(q.Sort), args...)
	if err != nil {
		return fmt.Errorf("select matching items: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item Item
		if err := rows.Scan(&item.ID, &item.Kind, &item.GroupID, &item.IsFavorite, &item.IsPinned); err != nil {
			return fmt.Errorf("read matching item: %w", err)
		}
		visit(item)
	}
	return rows.Err()
}

// One bound JSON array avoids SQLite's parameter limit for large selections.
func selectionIDs(ids []string) (string, error) {
	if len(ids) == 0 {
		return "", ErrSelectionChanged
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return "", fmt.Errorf("encode selected IDs: %w", err)
	}
	return string(encoded), nil
}

// VisitSelection streams full values in click order. A missing row fails the
// entire transfer before the system clipboard is replaced.
func (d *DB) VisitSelection(ctx context.Context, ids []string, visit func(Item) error) error {
	encoded, err := selectionIDs(ids)
	if err != nil {
		return err
	}
	rows, err := d.conn().QueryContext(ctx, "SELECT c.id,c.kind,c.content,c.search_text FROM json_each(?) AS selected CROSS JOIN clipboard_items c ON c.id=selected.value", encoded)
	if err != nil {
		return fmt.Errorf("load selected items: %w", err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var item Item
		if err := rows.Scan(&item.ID, &item.Kind, &item.Content, &item.SearchText); err != nil {
			return fmt.Errorf("read selected item: %w", err)
		}
		if count >= len(ids) || ids[count] != item.ID {
			return ErrSelectionChanged
		}
		if err := visit(item); err != nil {
			return err
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if count != len(ids) {
		return ErrSelectionChanged
	}
	return nil
}

const selectedWhere = " WHERE id IN (SELECT value FROM json_each(?))"

func (d *DB) SetFavorites(ctx context.Context, ids []string, value bool) error {
	return d.updateSelection(ctx, ids, "is_favorite = ?", value)
}
func (d *DB) SetPins(ctx context.Context, ids []string, value bool) error {
	return d.updateSelection(ctx, ids, "is_pinned = ?", value)
}
func (d *DB) SetGroups(ctx context.Context, ids []string, groupID string) error {
	return d.updateSelection(ctx, ids, "group_id = NULLIF(?, '')", groupID)
}
func (d *DB) ReuseSelection(ctx context.Context, ids []string) error {
	return d.updateSelection(ctx, ids, "use_count = use_count + 1, updated_at = ?", now())
}
func (d *DB) updateSelection(ctx context.Context, ids []string, assignment string, value any) error {
	encoded, err := selectionIDs(ids)
	if err != nil {
		return err
	}
	tx, err := d.conn().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "UPDATE clipboard_items SET "+assignment+selectedWhere, value, encoded)
	if err != nil {
		return fmt.Errorf("update selected items: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != int64(len(ids)) {
		return ErrSelectionChanged
	}
	return tx.Commit()
}

// Recheck protection inside the DELETE. A newly protected or missing item
// invalidates the confirmed set and rolls back all changes, including FTS.
func (d *DB) DeleteSelection(ctx context.Context, ids []string) (CleanupResult, error) {
	encoded, err := selectionIDs(ids)
	if err != nil {
		return CleanupResult{}, err
	}
	tx, err := d.conn().BeginTx(ctx, nil)
	if err != nil {
		return CleanupResult{}, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "DELETE FROM clipboard_items"+selectedWhere+" AND is_favorite=0 AND is_pinned=0 RETURNING CASE WHEN kind='image' THEN content ELSE '' END", encoded)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("delete selected items: %w", err)
	}
	defer rows.Close()
	var out CleanupResult
	for rows.Next() {
		var file string
		if err := rows.Scan(&file); err != nil {
			return CleanupResult{}, err
		}
		if file != "" {
			out.ImageFiles = append(out.ImageFiles, file)
		}
		out.Removed++
	}
	if err := rows.Err(); err != nil {
		return CleanupResult{}, err
	}
	if int(out.Removed) != len(ids) {
		return CleanupResult{}, ErrSelectionChanged
	}
	if err := tx.Commit(); err != nil {
		return CleanupResult{}, err
	}
	return out, nil
}
