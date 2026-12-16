package database

import (
	"context"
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
		result, err := d.deleteWhere(ctx,
			"is_pinned = 0 AND is_favorite = 0 AND created_at < ?",
			formatTime(*olderThan))
		if err != nil {
			return out, fmt.Errorf("cleanup history by retention: %w", err)
		}
		out.merge(result)
	}
	if maxCount > 0 {
		result, err := d.deleteWhere(ctx,
			`id IN (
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
// objects: the clipboard_items and clipboard_item_formats tables, their
// indexes and the FTS5 shadow tables.
func (d *DB) HistoryStorageBytes(ctx context.Context) (int64, error) {
	const query = `SELECT COALESCE(SUM(pgsize), 0) FROM dbstat
		WHERE name IN ('clipboard_items', 'clipboard_item_formats')
		   OR name LIKE 'clipboard_items_%'
		   OR name IN (SELECT name FROM sqlite_schema WHERE type = 'index'
		               AND tbl_name IN ('clipboard_items', 'clipboard_item_formats'))`
	var total int64
	if err := d.conn().QueryRowContext(ctx, query).Scan(&total); err != nil {
		return 0, fmt.Errorf("measure history storage: %w", err)
	}
	return total, nil
}

// CleanupCandidate is one unprotected history row in storage cleanup order.
// ImageFiles lists every image file the row references, including an image
// kept as an alternate format. Bytes estimates the row's SQLite payload, not
// its page or image-file footprint.
type CleanupCandidate struct {
	ID         string
	Kind       Kind
	ImageFiles []string
	Bytes      int64
}

// CleanupCandidates returns unprotected history rows oldest first.
func (d *DB) CleanupCandidates(ctx context.Context) ([]CleanupCandidate, error) {
	const query = `SELECT i.id, i.kind,
		CASE WHEN i.kind = 'image' THEN i.content ELSE '' END,
		COALESCE((SELECT content FROM clipboard_item_formats f
			WHERE f.item_id = i.id AND f.format = 'image'), ''),
		COALESCE(LENGTH(CAST(i.content AS BLOB)), 0)
		+ COALESCE(LENGTH(CAST(i.search_text AS BLOB)), 0)
		+ COALESCE(LENGTH(CAST(i.summary AS BLOB)), 0)
		+ COALESCE(LENGTH(CAST(i.note AS BLOB)), 0)
		+ COALESCE((SELECT SUM(LENGTH(CAST(f.content AS BLOB))) FROM clipboard_item_formats f
			WHERE f.item_id = i.id), 0)
		FROM clipboard_items i
		WHERE i.is_pinned = 0 AND i.is_favorite = 0
		ORDER BY i.created_at ASC, i.id ASC`
	rows, err := d.conn().QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list history cleanup candidates: %w", err)
	}
	defer rows.Close()

	var candidates []CleanupCandidate
	for rows.Next() {
		var (
			candidate              CleanupCandidate
			primaryImage, altImage string
		)
		if err := rows.Scan(&candidate.ID, &candidate.Kind, &primaryImage, &altImage, &candidate.Bytes); err != nil {
			return nil, fmt.Errorf("scan history cleanup candidate: %w", err)
		}
		candidate.ImageFiles = appendUniqueFile(candidate.ImageFiles, primaryImage)
		candidate.ImageFiles = appendUniqueFile(candidate.ImageFiles, altImage)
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
	result, err := d.deleteWhere(ctx,
		`id IN (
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
	var clauses []string
	if !deleteFavorites {
		clauses = append(clauses, "is_favorite = 0")
	}
	if !deletePinned {
		clauses = append(clauses, "is_pinned = 0")
	}
	where := "1 = 1"
	if len(clauses) > 0 {
		where = strings.Join(clauses, " AND ")
	}
	result, err := d.deleteWhere(ctx, where)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("clear history: %w", err)
	}
	return result, nil
}

func (d *DB) deleteWhere(ctx context.Context, where string, args ...any) (CleanupResult, error) {
	// Read only image file references before deleting; text and file rows may
	// contain large content that cleanup never uses. The transaction keeps the
	// selection and delete on the same snapshot.
	tx, err := d.conn().BeginTx(ctx, nil)
	if err != nil {
		return CleanupResult{}, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT kind,
		CASE WHEN kind = 'image' THEN content ELSE '' END,
		COALESCE((SELECT content FROM clipboard_item_formats f
			WHERE f.item_id = clipboard_items.id AND f.format = 'image'), '')
		FROM clipboard_items WHERE `+where, args...)
	if err != nil {
		return CleanupResult{}, err
	}
	var out CleanupResult
	for rows.Next() {
		var kind Kind
		var primaryImage, altImage string
		if err := rows.Scan(&kind, &primaryImage, &altImage); err != nil {
			rows.Close()
			return out, err
		}
		out.Removed++
		if kind == KindImage {
			out.ImageFiles = appendUniqueFile(out.ImageFiles, primaryImage)
		}
		out.ImageFiles = appendUniqueFile(out.ImageFiles, altImage)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	if _, err := tx.ExecContext(ctx, "DELETE FROM clipboard_items WHERE "+where, args...); err != nil {
		return out, err
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}

func appendUniqueFile(files []string, file string) []string {
	if file == "" {
		return files
	}
	for _, existing := range files {
		if existing == file {
			return files
		}
	}
	return append(files, file)
}

func (r *CleanupResult) merge(other CleanupResult) {
	r.Removed += other.Removed
	r.ImageFiles = append(r.ImageFiles, other.ImageFiles...)
}
