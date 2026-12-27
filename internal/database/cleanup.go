package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// CleanupResult reports what one cleanup pass removed.
type CleanupResult struct {
	Removed    int64
	ImageFiles []string
}

// CleanupHistory deletes unprotected items older than olderThan and, when
// maxCount is positive, keeps only the newest maxCount unprotected items.
func (d *DB) CleanupHistory(ctx context.Context, olderThan *time.Time, maxCount int) (CleanupResult, error) {
	var out CleanupResult
	if olderThan != nil {
		result, err := d.deleteReturning(ctx,
			`DELETE FROM clipboard_items
			 WHERE is_pinned = 0 AND is_favorite = 0 AND created_at < ?`,
			formatTime(*olderThan))
		if err != nil {
			return out, fmt.Errorf("cleanup history by retention: %w", err)
		}
		out.merge(result)
	}
	if maxCount > 0 {
		result, err := d.deleteReturning(ctx,
			`DELETE FROM clipboard_items WHERE id IN (
				SELECT id FROM clipboard_items
				WHERE is_pinned = 0 AND is_favorite = 0
				ORDER BY created_at DESC
				LIMIT -1 OFFSET ?
			 )`, int64(maxCount))
		if err != nil {
			return out, fmt.Errorf("cleanup history by max count: %w", err)
		}
		out.merge(result)
	}
	return out, nil
}

// HistoryStorageBytes returns the SQLite page footprint of clipboard history
// objects: the clipboard_items table, its indexes and its FTS5 shadow tables.
func (d *DB) HistoryStorageBytes(ctx context.Context) (int64, error) {
	// dbstat only uses its name index for IN constraints; OR predicates force
	// a scan of every page in the database, including unrelated tables.
	const query = `SELECT COALESCE(SUM(pgsize), 0) FROM dbstat
		WHERE name IN (
			SELECT name FROM sqlite_schema
			WHERE name = 'clipboard_items'
			   OR name LIKE 'clipboard_items_%'
			   OR (type = 'index' AND tbl_name = 'clipboard_items')
		)`
	var total int64
	if err := d.conn().QueryRowContext(ctx, query).Scan(&total); err != nil {
		return 0, fmt.Errorf("measure history storage: %w", err)
	}
	return total, nil
}

// CleanupCandidate is one unprotected history row in storage cleanup order.
// Content is the image file name for image rows and empty otherwise. Bytes
// estimates the row's text payload, not its page or file footprint.
type CleanupCandidate struct {
	ID      string
	Kind    Kind
	Content string
	Bytes   int64
}

// CleanupCandidates returns unprotected history rows oldest first.
func (d *DB) CleanupCandidates(ctx context.Context) ([]CleanupCandidate, error) {
	const query = `SELECT id, kind, CASE WHEN kind = 'image' THEN content ELSE '' END,
		COALESCE(size, LENGTH(CAST(content AS BLOB)))
		+ COALESCE(LENGTH(CAST(search_text AS BLOB)), 0)
		+ COALESCE(LENGTH(CAST(summary AS BLOB)), 0)
		+ COALESCE(LENGTH(CAST(note AS BLOB)), 0)
		FROM clipboard_items
		WHERE is_pinned = 0 AND is_favorite = 0
		ORDER BY created_at ASC, id ASC`
	rows, err := d.conn().QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list history cleanup candidates: %w", err)
	}
	defer rows.Close()

	var candidates []CleanupCandidate
	for rows.Next() {
		var candidate CleanupCandidate
		if err := rows.Scan(&candidate.ID, &candidate.Kind, &candidate.Content, &candidate.Bytes); err != nil {
			return nil, fmt.Errorf("scan history cleanup candidate: %w", err)
		}
		candidates = append(candidates, candidate)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read history cleanup candidates: %w", err)
	}
	return candidates, nil
}

// DeleteOldestUnprotected deletes the oldest count unprotected history rows.
func (d *DB) DeleteOldestUnprotected(ctx context.Context, count int) (CleanupResult, error) {
	if count <= 0 {
		return CleanupResult{}, nil
	}
	result, err := d.deleteReturning(ctx,
		`DELETE FROM clipboard_items WHERE id IN (
			SELECT id FROM clipboard_items
			WHERE is_pinned = 0 AND is_favorite = 0
			ORDER BY created_at ASC, id ASC
			LIMIT ?
		 )`, count)
	if err != nil {
		return result, fmt.Errorf("cleanup history by storage: %w", err)
	}
	return result, nil
}

// ClearHistory deletes all items except the categories the caller keeps.
func (d *DB) ClearHistory(ctx context.Context, deleteFavorites, deletePinned bool) (CleanupResult, error) {
	var where []string
	if !deleteFavorites {
		where = append(where, "is_favorite = 0")
	}
	if !deletePinned {
		where = append(where, "is_pinned = 0")
	}
	query := "DELETE FROM clipboard_items"
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	result, err := d.deleteReturning(ctx, query)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("clear history: %w", err)
	}
	return result, nil
}

func (d *DB) deleteReturning(ctx context.Context, query string, args ...any) (CleanupResult, error) {
	// Copy only image file names into SQLite's RETURNING buffer. A text or
	// file row may contain large content that cleanup never uses.
	rows, err := d.conn().QueryContext(ctx, query+" RETURNING CASE WHEN kind = 'image' THEN content END", args...)
	if err != nil {
		return CleanupResult{}, err
	}
	defer rows.Close()

	var out CleanupResult
	for rows.Next() {
		var image sql.NullString
		if err := rows.Scan(&image); err != nil {
			return out, err
		}
		out.Removed++
		if image.Valid {
			out.ImageFiles = append(out.ImageFiles, image.String)
		}
	}
	return out, rows.Err()
}

func (r *CleanupResult) merge(other CleanupResult) {
	r.Removed += other.Removed
	r.ImageFiles = append(r.ImageFiles, other.ImageFiles...)
}
