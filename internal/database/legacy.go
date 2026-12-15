package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"
)

// LegacyStats describes the contents of a pre-2.0 EcoPaste database.
type LegacyStats struct {
	Items     int64 `json:"items"`
	Apps      int64 `json:"apps"`
	Groups    int64 `json:"groups"`
	FileIcons int64 `json:"fileIcons"`
	Images    int64 `json:"images"`
	Files     int64 `json:"files"`
	Texts     int64 `json:"texts"`
	Warnings  int64 `json:"warnings"`
}

// IsLegacyDatabase reports whether path is a 1.x SQLite database produced
// by sqlx. Those databases keep their schema version in _sqlx_migrations
// and leave PRAGMA user_version at 0.
func IsLegacyDatabase(path string) (bool, error) {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("stat legacy database: %w", err)
	}
	source, err := openLegacyDatabase(path, true)
	if err != nil {
		return false, err
	}
	defer source.Close()
	return hasLegacySchema(context.Background(), source)
}

// InspectLegacyDatabase reports whether path is a 1.x database and how many
// rows it contains. It never writes to the source.
func InspectLegacyDatabase(ctx context.Context, path string) (bool, LegacyStats, error) {
	var stats LegacyStats
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, stats, nil
		}
		return false, stats, fmt.Errorf("stat legacy database: %w", err)
	}
	source, err := openLegacyDatabase(path, true)
	if err != nil {
		return false, stats, err
	}
	defer source.Close()
	legacy, err := hasLegacySchema(ctx, source)
	if err != nil || !legacy {
		return legacy, stats, err
	}
	stats, err = countLegacyRows(ctx, source)
	return true, stats, err
}

// ImportLegacyDatabase copies the rows of a 1.x database into a fresh 2.0
// database. The source is only read; target must point at a new database file
// whose parent directory is empty or expected to hold only this file.
func ImportLegacyDatabase(ctx context.Context, sourcePath, targetPath string, excludedApps []string) (LegacyStats, error) {
	var stats LegacyStats
	source, err := openLegacyDatabase(sourcePath, false)
	if err != nil {
		return stats, err
	}
	defer source.Close()

	legacy, err := hasLegacySchema(ctx, source)
	if err != nil {
		return stats, err
	}
	if !legacy {
		return stats, errors.New("not a legacy EcoPaste database")
	}
	stats, err = countLegacyRows(ctx, source)
	if err != nil {
		return stats, err
	}

	apps, err := readLegacyApps(ctx, source)
	if err != nil {
		return stats, err
	}
	groups, err := readLegacyGroups(ctx, source)
	if err != nil {
		return stats, err
	}

	db, err := Open(targetPath)
	if err != nil {
		return stats, err
	}
	defer db.Close()

	tx, err := db.conn().BeginTx(ctx, nil)
	if err != nil {
		return stats, fmt.Errorf("begin legacy import: %w", err)
	}
	defer tx.Rollback()

	groupStatement, err := tx.PrepareContext(ctx, `INSERT INTO clipboard_groups
		(id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return stats, fmt.Errorf("prepare group import: %w", err)
	}
	defer groupStatement.Close()

	validGroups := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		if group.id == "" {
			return stats, errors.New("legacy group has an empty id")
		}
		if _, err := groupStatement.ExecContext(ctx, group.id, group.name,
			formatTime(group.createdAt), formatTime(group.updatedAt)); err != nil {
			return stats, fmt.Errorf("import legacy group %q: %w", group.id, err)
		}
		validGroups[group.id] = struct{}{}
	}

	appStatement, err := tx.PrepareContext(ctx, `INSERT INTO clipboard_apps
		(id, name, icon_file, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return stats, fmt.Errorf("prepare app import: %w", err)
	}
	defer appStatement.Close()

	validApps := make(map[string]struct{}, len(apps))
	for _, app := range apps {
		if app.id == "" {
			return stats, errors.New("legacy application has an empty id")
		}
		if _, err := appStatement.ExecContext(ctx, app.id, app.name, app.iconFile,
			formatTime(app.createdAt), formatTime(app.updatedAt)); err != nil {
			return stats, fmt.Errorf("import legacy application %q: %w", app.id, err)
		}
		validApps[app.id] = struct{}{}
	}

	itemStatement, err := tx.PrepareContext(ctx, insertItemSQL)
	if err != nil {
		return stats, fmt.Errorf("prepare item import: %w", err)
	}
	defer itemStatement.Close()

	invalidTimes, orphanRefs := 0, 0
	importedItems := int64(0)
	itemRows, err := source.QueryContext(ctx, `SELECT id, kind, sub_kind, group_id,
		source_app_id, content, content_hash, search_text, summary, file_types, size,
		width, height, use_count, is_favorite, is_pinned, is_sensitive, note,
		created_at, updated_at FROM clipboard_items ORDER BY created_at, id`)
	if err != nil {
		return stats, fmt.Errorf("read legacy items: %w", err)
	}
	defer itemRows.Close()

	for itemRows.Next() {
		item, orphanRef, err := scanLegacyItem(itemRows, validApps, validGroups)
		if err != nil {
			return stats, err
		}
		if orphanRef {
			orphanRefs++
		}
		if _, err := itemStatement.ExecContext(ctx, itemArgs(item)...); err != nil {
			return stats, fmt.Errorf("import legacy item %q: %w", item.ID, err)
		}
		importedItems++
	}
	if err := itemRows.Err(); err != nil {
		return stats, fmt.Errorf("read legacy items: %w", err)
	}

	iconStatement, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO file_type_icons
		(cache_key, icon_file, created_at, updated_at) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return stats, fmt.Errorf("prepare file icon import: %w", err)
	}
	defer iconStatement.Close()

	importedIcons := int64(0)
	iconRows, err := source.QueryContext(ctx, `SELECT cache_key, icon_file,
		created_at, updated_at FROM file_type_icons ORDER BY cache_key,
		platform`)
	if err != nil {
		return stats, fmt.Errorf("read legacy file icons: %w", err)
	}
	defer iconRows.Close()

	seenIcons := make(map[string]struct{})
	for iconRows.Next() {
		var (
			cacheKey, iconFile     string
			createdRaw, updatedRaw string
		)
		if err := iconRows.Scan(&cacheKey, &iconFile, &createdRaw, &updatedRaw); err != nil {
			return stats, fmt.Errorf("scan legacy file icon: %w", err)
		}
		if cacheKey == "" || iconFile == "" {
			return stats, errors.New("legacy file icon has an empty cache key or file name")
		}
		if _, seen := seenIcons[cacheKey]; seen {
			continue
		}
		seenIcons[cacheKey] = struct{}{}
		createdAt, ok := legacyTime(createdRaw)
		if !ok {
			invalidTimes++
			createdAt = time.Now().UTC()
		}
		updatedAt, ok := legacyTime(updatedRaw)
		if !ok {
			invalidTimes++
			updatedAt = createdAt
		}
		if _, err := iconStatement.ExecContext(ctx, cacheKey, iconFile,
			formatTime(createdAt), formatTime(updatedAt)); err != nil {
			return stats, fmt.Errorf("import legacy file icon %q: %w", cacheKey, err)
		}
		importedIcons++
	}
	if err := iconRows.Err(); err != nil {
		return stats, fmt.Errorf("read legacy file icons: %w", err)
	}

	if err := importLegacyPermissions(ctx, tx, excludedApps); err != nil {
		return stats, err
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO clipboard_items_fts(clipboard_items_fts) VALUES('rebuild')`); err != nil {
		return stats, fmt.Errorf("rebuild legacy search index: %w", err)
	}

	imported := LegacyStats{
		Items: importedItems, Apps: int64(len(validApps)), Groups: int64(len(validGroups)),
		FileIcons: importedIcons,
	}
	if err := verifyLegacyImport(ctx, tx, imported); err != nil {
		return stats, err
	}
	if err := tx.Commit(); err != nil {
		return stats, fmt.Errorf("commit legacy import: %w", err)
	}
	// Checkpoint before the directory is renamed so the new database is
	// self-contained even if the process stops immediately afterwards.
	_, _ = db.conn().ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	if err := db.Close(); err != nil {
		return stats, fmt.Errorf("close imported database: %w", err)
	}

	stats.Items = importedItems
	stats.Apps = imported.Apps
	stats.Groups = imported.Groups
	stats.FileIcons = imported.FileIcons
	if invalidTimes > 0 || orphanRefs > 0 {
		stats.Warnings = int64(invalidTimes + orphanRefs)
	}
	return stats, nil
}

type legacyApp struct {
	id        string
	name      string
	iconFile  *string
	createdAt time.Time
	updatedAt time.Time
}

type legacyGroup struct {
	id        string
	name      string
	createdAt time.Time
	updatedAt time.Time
}

func readLegacyApps(ctx context.Context, source *sql.DB) ([]legacyApp, error) {
	rows, err := source.QueryContext(ctx,
		`SELECT id, name, icon_file, created_at, updated_at FROM clipboard_apps ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("read legacy applications: %w", err)
	}
	defer rows.Close()

	var apps []legacyApp
	for rows.Next() {
		var (
			app                    legacyApp
			iconFile               sql.NullString
			createdRaw, updatedRaw string
		)
		if err := rows.Scan(&app.id, &app.name, &iconFile, &createdRaw, &updatedRaw); err != nil {
			return nil, fmt.Errorf("scan legacy application: %w", err)
		}
		if iconFile.Valid {
			app.iconFile = &iconFile.String
		}
		app.createdAt = legacyTimeOrNow(createdRaw)
		app.updatedAt = legacyTimeOrFallback(updatedRaw, app.createdAt)
		apps = append(apps, app)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read legacy applications: %w", err)
	}
	return apps, nil
}

func readLegacyGroups(ctx context.Context, source *sql.DB) ([]legacyGroup, error) {
	rows, err := source.QueryContext(ctx,
		`SELECT id, name, created_at, updated_at FROM clipboard_groups ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("read legacy groups: %w", err)
	}
	defer rows.Close()

	var groups []legacyGroup
	for rows.Next() {
		var (
			group                  legacyGroup
			createdRaw, updatedRaw string
		)
		if err := rows.Scan(&group.id, &group.name, &createdRaw, &updatedRaw); err != nil {
			return nil, fmt.Errorf("scan legacy group: %w", err)
		}
		group.createdAt = legacyTimeOrNow(createdRaw)
		group.updatedAt = legacyTimeOrFallback(updatedRaw, group.createdAt)
		groups = append(groups, group)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read legacy groups: %w", err)
	}
	return groups, nil
}

func scanLegacyItem(row scanner, apps, groups map[string]struct{}) (*Item, bool, error) {
	var (
		item                           Item
		kind                           string
		subKind, groupID, sourceAppID  sql.NullString
		searchText, summary, fileTypes sql.NullString
		size, width, height            sql.NullInt64
		useCount                       int64
		favorite, pinned, sensitive    int64
		note                           sql.NullString
		createdRaw, updatedRaw         string
	)
	if err := row.Scan(&item.ID, &kind, &subKind, &groupID, &sourceAppID, &item.Content,
		&item.ContentHash, &searchText, &summary, &fileTypes, &size, &width, &height,
		&useCount, &favorite, &pinned, &sensitive, &note, &createdRaw, &updatedRaw); err != nil {
		return nil, false, fmt.Errorf("scan legacy item: %w", err)
	}
	item.Kind = Kind(kind)
	switch item.Kind {
	case KindText, KindImage, KindFiles:
	default:
		return nil, false, fmt.Errorf("legacy item %q has unsupported kind %q", item.ID, kind)
	}
	if subKind.Valid && validSubKind(SubKind(subKind.String)) {
		value := SubKind(subKind.String)
		item.SubKind = &value
	}
	orphan := false
	if groupID.Valid && groupID.String != "" {
		if _, ok := groups[groupID.String]; ok {
			value := groupID.String
			item.GroupID = &value
		} else {
			orphan = true
		}
	}
	if sourceAppID.Valid && sourceAppID.String != "" {
		if _, ok := apps[sourceAppID.String]; ok {
			value := sourceAppID.String
			item.SourceAppID = &value
		} else {
			orphan = true
		}
	}
	item.SearchText = nullableString(searchText)
	item.Summary = nullableString(summary)
	item.FileTypes = nullableString(fileTypes)
	item.Size = nullableInt64(size)
	item.Width = nullableInt64(width)
	item.Height = nullableInt64(height)
	item.Note = nullableString(note)
	if useCount < 1 {
		useCount = 1
	}
	item.UseCount = useCount
	item.IsFavorite = favorite != 0
	item.IsPinned = pinned != 0
	item.IsSensitive = sensitive != 0
	if item.ContentHash == "" {
		item.ContentHash = Hash(item.Kind, item.Content)
	}
	createdAt, ok := legacyTime(createdRaw)
	if !ok {
		return nil, false, fmt.Errorf("legacy item %q has invalid created_at %q", item.ID, createdRaw)
	}
	updatedAt, ok := legacyTime(updatedRaw)
	if !ok {
		return nil, false, fmt.Errorf("legacy item %q has invalid updated_at %q", item.ID, updatedRaw)
	}
	item.CreatedAt = createdAt
	item.UpdatedAt = updatedAt
	return &item, orphan, nil
}

func importLegacyPermissions(ctx context.Context, tx *sql.Tx, appIDs []string) error {
	statement, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO clipboard_app_permissions
		(app_id, mode, origin, created_at, updated_at) VALUES (?, 'blockCapture', 'user', ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare legacy permission import: %w", err)
	}
	defer statement.Close()
	timestamp := now()
	for _, appID := range appIDs {
		if appID == "" {
			continue
		}
		if _, err := statement.ExecContext(ctx, appID, timestamp, timestamp); err != nil {
			return fmt.Errorf("import legacy permission %q: %w", appID, err)
		}
	}
	return nil
}

func verifyLegacyImport(ctx context.Context, tx *sql.Tx, imported LegacyStats) error {
	checks := []struct {
		table string
		want  int64
	}{
		{"clipboard_items", imported.Items},
		{"clipboard_apps", imported.Apps},
		{"clipboard_groups", imported.Groups},
		{"file_type_icons", imported.FileIcons},
	}
	for _, check := range checks {
		var got int64
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+check.table).Scan(&got); err != nil {
			return fmt.Errorf("verify imported %s: %w", check.table, err)
		}
		if got != check.want {
			return fmt.Errorf("imported %s count is %d, want %d", check.table, got, check.want)
		}
	}
	return nil
}

func countLegacyRows(ctx context.Context, source *sql.DB) (LegacyStats, error) {
	var stats LegacyStats
	counts := []struct {
		query string
		set   *int64
	}{
		{"SELECT COUNT(*) FROM clipboard_items", &stats.Items},
		{"SELECT COUNT(*) FROM clipboard_apps", &stats.Apps},
		{"SELECT COUNT(*) FROM clipboard_groups", &stats.Groups},
		{"SELECT COUNT(DISTINCT cache_key) FROM file_type_icons", &stats.FileIcons},
	}
	for _, count := range counts {
		if err := source.QueryRowContext(ctx, count.query).Scan(count.set); err != nil {
			return stats, fmt.Errorf("count legacy rows: %w", err)
		}
	}
	rows, err := source.QueryContext(ctx,
		`SELECT kind, COUNT(*) FROM clipboard_items GROUP BY kind`)
	if err != nil {
		return stats, fmt.Errorf("count legacy item kinds: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var count int64
		if err := rows.Scan(&kind, &count); err != nil {
			return stats, fmt.Errorf("scan legacy item kind: %w", err)
		}
		switch Kind(kind) {
		case KindImage:
			stats.Images = count
		case KindFiles:
			stats.Files = count
		case KindText:
			stats.Texts = count
		}
	}
	if err := rows.Err(); err != nil {
		return stats, fmt.Errorf("count legacy item kinds: %w", err)
	}
	return stats, nil
}

func hasLegacySchema(ctx context.Context, source *sql.DB) (bool, error) {
	var version int
	if err := source.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return false, fmt.Errorf("read legacy schema version: %w", err)
	}
	if version != 0 {
		return false, nil
	}
	var hasItems int
	if err := source.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sqlite_schema WHERE type = 'table' AND name = 'clipboard_items'").
		Scan(&hasItems); err != nil {
		return false, fmt.Errorf("inspect legacy schema: %w", err)
	}
	if hasItems == 0 {
		return false, nil
	}
	var hasPlatform int
	if err := source.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM pragma_table_info('clipboard_items') WHERE name = 'platform'").
		Scan(&hasPlatform); err != nil {
		return false, fmt.Errorf("inspect legacy item columns: %w", err)
	}
	return hasPlatform > 0, nil
}

func openLegacyDatabase(path string, readOnly bool) (*sql.DB, error) {
	dsn := databaseURI(path) + "?_pragma=busy_timeout(5000)"
	if readOnly {
		dsn += "&mode=ro"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open legacy database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping legacy database: %w", err)
	}
	return db, nil
}

func validSubKind(kind SubKind) bool {
	switch kind {
	case SubRTF, SubHTML, SubURL, SubEmail, SubColor, SubPath:
		return true
	}
	return false
}

func legacyTime(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999",
	} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.UTC(), true
		}
	}
	return time.Time{}, false
}

func legacyTimeOrNow(value string) time.Time {
	parsed, ok := legacyTime(value)
	if !ok {
		return time.Now().UTC()
	}
	return parsed
}

func legacyTimeOrFallback(value string, fallback time.Time) time.Time {
	parsed, ok := legacyTime(value)
	if !ok {
		return fallback
	}
	return parsed
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func nullableInt64(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	result := value.Int64
	return &result
}
