package database

import (
	"context"
	"fmt"
)

// Stats summarizes the clipboard history without reading item content.
type Stats struct {
	SchemaVersion int
	Total         int64
	Text          int64
	Image         int64
	Files         int64
}

// Stats returns the schema version and item counts used by diagnostics.
func (d *DB) Stats(ctx context.Context) (Stats, error) {
	var stats Stats
	if err := d.conn().QueryRowContext(ctx, "PRAGMA user_version").Scan(&stats.SchemaVersion); err != nil {
		return Stats{}, fmt.Errorf("read schema version: %w", err)
	}
	query := `SELECT COUNT(*),
		COUNT(CASE WHEN kind = ? THEN 1 END),
		COUNT(CASE WHEN kind = ? THEN 1 END),
		COUNT(CASE WHEN kind = ? THEN 1 END)
		FROM clipboard_items`
	if err := d.conn().QueryRowContext(ctx, query, KindText, KindImage, KindFiles).
		Scan(&stats.Total, &stats.Text, &stats.Image, &stats.Files); err != nil {
		return Stats{}, fmt.Errorf("count history items: %w", err)
	}
	return stats, nil
}
