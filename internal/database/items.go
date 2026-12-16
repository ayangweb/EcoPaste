package database

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/zeebo/blake3"
)

// Kind is the main content type of a clipboard item.
type Kind string

const (
	KindText  Kind = "text"
	KindImage Kind = "image"
	KindFiles Kind = "files"
)

// SubKind refines a text item.
type SubKind string

const (
	SubRTF   SubKind = "rtf"
	SubHTML  SubKind = "html"
	SubURL   SubKind = "url"
	SubEmail SubKind = "email"
	SubColor SubKind = "color"
	SubPath  SubKind = "path"
)

// Format is an additional representation kept alongside an item's main kind.
type Format string

const (
	FormatText  Format = "text"
	FormatHTML  Format = "html"
	FormatRTF   Format = "rtf"
	FormatImage Format = "image"
	FormatFiles Format = "files"
)

// ItemFormat is one stored alternate representation.
type ItemFormat struct {
	Kind    Format `json:"kind"`
	Content string `json:"content"`
}

// ImageFiles lists the image file names clipboard rows reference.
func (d *DB) ImageFiles(ctx context.Context) (map[string]struct{}, error) {
	files, err := d.queryStringSet(ctx,
		`SELECT content FROM clipboard_items WHERE kind = ?
		 UNION
		 SELECT content FROM clipboard_item_formats WHERE format = ?`,
		string(KindImage), string(FormatImage))
	if err != nil {
		return nil, fmt.Errorf("list image files: %w", err)
	}
	return files, nil
}

// Item is one clipboard history row.
type Item struct {
	ID            string       `json:"id"`
	Kind          Kind         `json:"kind"`
	SubKind       *SubKind     `json:"subKind,omitempty"`
	GroupID       *string      `json:"groupId,omitempty"`
	SourceAppID   *string      `json:"sourceAppId,omitempty"`
	Content       string       `json:"content"`
	ContentHash   string       `json:"contentHash"`
	SearchText    *string      `json:"searchText,omitempty"`
	Summary       *string      `json:"summary,omitempty"`
	FileTypes     *string      `json:"fileTypes,omitempty"`
	Size          *int64       `json:"size,omitempty"`
	Width         *int64       `json:"width,omitempty"`
	Height        *int64       `json:"height,omitempty"`
	UseCount      int64        `json:"useCount"`
	IsFavorite    bool         `json:"isFavorite"`
	IsPinned      bool         `json:"isPinned"`
	IsSensitive   bool         `json:"isSensitive"`
	Note          *string      `json:"note,omitempty"`
	CreatedAt     time.Time    `json:"createdAt"`
	UpdatedAt     time.Time    `json:"updatedAt"`
	SourceAppName *string      `json:"sourceAppName,omitempty"`
	SourceAppIcon *string      `json:"sourceAppIconFile,omitempty"`
	Formats       []ItemFormat `json:"formats,omitempty"`
}

// ImageRefs returns every stored image file referenced by the item.
func (item *Item) ImageRefs() []string {
	if item == nil {
		return nil
	}
	var refs []string
	seen := map[string]struct{}{}
	add := func(name string) {
		if name == "" {
			return
		}
		if _, ok := seen[name]; ok {
			return
		}
		seen[name] = struct{}{}
		refs = append(refs, name)
	}
	if item.Kind == KindImage {
		add(item.Content)
	}
	for _, format := range item.Formats {
		if format.Kind == FormatImage {
			add(format.Content)
		}
	}
	return refs
}

const insertItemSQL = `INSERT INTO clipboard_items
	(id, kind, sub_kind, group_id, source_app_id, content, content_hash, search_text,
	 summary, file_types, size, width, height, use_count, is_favorite, is_pinned,
	 is_sensitive, note, created_at, updated_at)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

// Sort selects the history order. Pinned items always come first.
type Sort string

const (
	SortCreatedAt Sort = "createdAtDesc"
	SortUpdatedAt Sort = "updatedAtDesc"
	SortUseCount  Sort = "useCountDesc"
)

// Query filters one page of history.
type Query struct {
	GroupID  *string
	Filter   string
	Favorite *bool
	Pinned   *bool
	Keyword  string
	Sort     Sort
	Limit    int
	Offset   int
}

// Page is one history page with the total matching the same filters.
type Page struct {
	Items   []Item `json:"items"`
	Total   int64  `json:"total"`
	HasMore bool   `json:"hasMore"`
}

// Hash returns the dedupe key, blake3("<kind>:<content>").
func Hash(kind Kind, content string) string {
	hasher := blake3.New()
	_, _ = hasher.WriteString(string(kind))
	_, _ = hasher.WriteString(":")
	_, _ = hasher.WriteString(content)
	var digest [32]byte
	hasher.Sum(digest[:0])
	var encoded [64]byte
	hex.Encode(encoded[:], digest[:])
	return string(encoded[:])
}

// NewID returns a UUID v4 string.
func NewID() string {
	return uuid.NewString()
}

// Upsert inserts item, or when its content hash already exists bumps the
// existing row's use count and updated_at. Alternate formats are merged into
// the stored item so a later capture cannot drop an existing representation.
// The bool reports a dedupe hit.
func (d *DB) Upsert(ctx context.Context, item *Item) (id string, deduplicated bool, err error) {
	if item.ContentHash == "" {
		item.ContentHash = Hash(item.Kind, item.Content)
	}
	tx, err := d.conn().BeginTx(ctx, nil)
	if err != nil {
		return "", false, fmt.Errorf("begin clipboard item upsert: %w", err)
	}
	defer tx.Rollback()
	const lookup = `SELECT id FROM clipboard_items WHERE content_hash = ? ORDER BY created_at DESC LIMIT 1`
	err = tx.QueryRowContext(ctx, lookup, item.ContentHash).Scan(&id)
	if err == nil {
		if _, err := tx.ExecContext(ctx,
			"UPDATE clipboard_items SET use_count = use_count + 1, updated_at = ? WHERE id = ?", now(), id); err != nil {
			return "", false, fmt.Errorf("reuse clipboard item: %w", err)
		}
		if err := writeFormats(ctx, tx, id, item.Formats); err != nil {
			return "", false, err
		}
		if err := tx.Commit(); err != nil {
			return "", false, fmt.Errorf("commit reused clipboard item: %w", err)
		}
		return id, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, fmt.Errorf("find matching clipboard item: %w", err)
	}
	if item.ID == "" {
		item.ID = NewID()
	}
	if item.UseCount == 0 {
		item.UseCount = 1
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	if item.UpdatedAt.IsZero() {
		item.UpdatedAt = item.CreatedAt
	}
	if _, err := tx.ExecContext(ctx, insertItemSQL, itemArgs(item)...); err != nil {
		return "", false, fmt.Errorf("insert clipboard item: %w", err)
	}
	if err := writeFormats(ctx, tx, item.ID, item.Formats); err != nil {
		return "", false, err
	}
	if err := tx.Commit(); err != nil {
		return "", false, fmt.Errorf("commit clipboard item: %w", err)
	}
	return item.ID, false, nil
}

const upsertFormatSQL = `INSERT INTO clipboard_item_formats (item_id, format, content)
	VALUES (?, ?, ?)
	ON CONFLICT(item_id, format) DO UPDATE SET content = excluded.content`

func writeFormats(ctx context.Context, tx *sql.Tx, itemID string, formats []ItemFormat) error {
	for _, format := range formats {
		if format.Kind == "" || format.Content == "" {
			return errors.New("invalid clipboard item format")
		}
		if _, err := tx.ExecContext(ctx, upsertFormatSQL, itemID, string(format.Kind), format.Content); err != nil {
			return fmt.Errorf("store clipboard item format: %w", err)
		}
	}
	return nil
}

const itemColumns = `id, kind, sub_kind, group_id, source_app_id, content, content_hash,
	search_text, summary, file_types, size, width, height, use_count, is_favorite,
	is_pinned, is_sensitive, note, created_at, updated_at`

func itemArgs(item *Item) []any {
	return appendItemArgs(make([]any, 0, 20), item)
}

func appendItemArgs(args []any, item *Item) []any {
	return append(args,
		item.ID, item.Kind, item.SubKind, item.GroupID, item.SourceAppID, item.Content,
		item.ContentHash, item.SearchText, item.Summary, item.FileTypes, item.Size,
		item.Width, item.Height, item.UseCount, item.IsFavorite, item.IsPinned,
		item.IsSensitive, item.Note, formatTime(item.CreatedAt), formatTime(item.UpdatedAt),
	)
}

const listColumns = `clipboard_items.id, clipboard_items.kind, clipboard_items.sub_kind,
	clipboard_items.group_id, clipboard_items.source_app_id,
	CASE WHEN clipboard_items.kind = 'text' THEN '' ELSE clipboard_items.content END,
	clipboard_items.content_hash,
	CASE WHEN clipboard_items.kind = 'text' THEN NULL ELSE clipboard_items.search_text END,
	clipboard_items.summary, clipboard_items.file_types, clipboard_items.size,
	clipboard_items.width, clipboard_items.height, clipboard_items.use_count,
	clipboard_items.is_favorite, clipboard_items.is_pinned, clipboard_items.is_sensitive,
	clipboard_items.note, clipboard_items.created_at,
	clipboard_items.updated_at`

// FindByID returns the complete row, including content and search text.
func (d *DB) FindByID(ctx context.Context, id string) (*Item, error) {
	row := d.conn().QueryRowContext(ctx, "SELECT "+itemColumns+" FROM clipboard_items WHERE id = ?", id)
	item, err := scanItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find clipboard item: %w", err)
	}
	formats, err := d.loadFormats(ctx, id)
	if err != nil {
		return nil, err
	}
	item.Formats = formats
	return item, nil
}

func (d *DB) loadFormats(ctx context.Context, id string) ([]ItemFormat, error) {
	rows, err := d.conn().QueryContext(ctx,
		"SELECT format, content FROM clipboard_item_formats WHERE item_id = ? ORDER BY format", id)
	if err != nil {
		return nil, fmt.Errorf("load clipboard item formats: %w", err)
	}
	defer rows.Close()
	var formats []ItemFormat
	for rows.Next() {
		var kind, content string
		if err := rows.Scan(&kind, &content); err != nil {
			return nil, fmt.Errorf("scan clipboard item format: %w", err)
		}
		formats = append(formats, ItemFormat{Kind: Format(kind), Content: content})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read clipboard item formats: %w", err)
	}
	return formats, nil
}

// Page returns one page and the total that matches its filters. Text
// content is omitted from list rows; use FindByID for the full value.
func (d *DB) Page(ctx context.Context, q Query) (Page, error) {
	where, args := filterSQL(q)
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}

	order := "clipboard_items.is_pinned DESC, "
	switch q.Sort {
	case SortCreatedAt:
		order += "clipboard_items.created_at DESC"
	case SortUseCount:
		order += "clipboard_items.use_count DESC, clipboard_items.created_at DESC"
	default:
		order += "clipboard_items.updated_at DESC, clipboard_items.created_at DESC"
	}
	query := "SELECT " + listColumns + ", clipboard_apps.name, clipboard_apps.icon_file FROM clipboard_items" +
		" LEFT JOIN clipboard_apps ON clipboard_apps.id = clipboard_items.source_app_id" +
		where + " ORDER BY " + order + " LIMIT ? OFFSET ?"
	rows, err := d.conn().QueryContext(ctx, query, append(args, limit, q.Offset)...)
	if err != nil {
		return Page{}, fmt.Errorf("query clipboard items: %w", err)
	}
	defer rows.Close()

	var page Page
	for rows.Next() {
		item, err := scanListItem(rows)
		if err != nil {
			return Page{}, fmt.Errorf("scan clipboard item: %w", err)
		}
		page.Items = append(page.Items, *item)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("read clipboard items: %w", err)
	}

	countQuery := "SELECT COUNT(*) FROM clipboard_items" + where
	if err := d.conn().QueryRowContext(ctx, countQuery, args...).Scan(&page.Total); err != nil {
		return Page{}, fmt.Errorf("count clipboard items: %w", err)
	}
	page.HasMore = int64(q.Offset+len(page.Items)) < page.Total
	return page, nil
}

func filterSQL(q Query) (string, []any) {
	clauses := []string{"1 = 1"}
	var args []any
	keyword := strings.TrimSpace(q.Keyword)

	switch q.Filter {
	case "text", "image", "files":
		clauses = append(clauses, "clipboard_items.kind = ?")
		args = append(args, q.Filter)
	case "url", "email", "color", "path":
		clauses = append(clauses, "clipboard_items.kind = ? AND clipboard_items.sub_kind = ?")
		args = append(args, string(KindText), q.Filter)
	}
	if q.GroupID != nil {
		clauses = append(clauses, "clipboard_items.group_id = ?")
		args = append(args, *q.GroupID)
	}
	if q.Favorite != nil {
		clauses = append(clauses, "clipboard_items.is_favorite = ?")
		args = append(args, *q.Favorite)
	}
	if q.Pinned != nil {
		clauses = append(clauses, "clipboard_items.is_pinned = ?")
		args = append(args, *q.Pinned)
	}
	if keyword != "" {
		if expr, ok := ftsExpr(keyword); ok {
			clauses = append(clauses, "clipboard_items.rowid IN (SELECT rowid FROM clipboard_items_fts WHERE clipboard_items_fts MATCH ?)")
			args = append(args, expr)
		} else {
			escaped := escapeLike(keyword)
			clauses = append(clauses, `(clipboard_items.search_text LIKE ? ESCAPE '\' OR clipboard_items.note LIKE ? ESCAPE '\')`)
			args = append(args, "%"+escaped+"%", "%"+escaped+"%")
		}
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

// ftsExpr builds a quoted prefix expression when every whitespace token
// is at least three characters, the trigram index's minimum.
func ftsExpr(keyword string) (string, bool) {
	tokens := strings.Fields(keyword)
	if len(tokens) == 0 {
		return "", false
	}
	for _, token := range tokens {
		if utf8.RuneCountInString(token) < 3 {
			return "", false
		}
	}
	quoted := make([]string, 0, len(tokens))
	for _, token := range tokens {
		quoted = append(quoted, `"`+strings.ReplaceAll(token, `"`, `""`)+`"*`)
	}
	return strings.Join(quoted, " "), true
}

func escapeLike(keyword string) string {
	var b strings.Builder
	for _, r := range keyword {
		if r == '\\' || r == '%' || r == '_' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// ToggleFavorite flips the favorite flag without touching updated_at.
func (d *DB) ToggleFavorite(ctx context.Context, id string) (bool, error) {
	var value bool
	err := d.conn().QueryRowContext(ctx,
		"UPDATE clipboard_items SET is_favorite = NOT is_favorite WHERE id = ? RETURNING is_favorite", id).Scan(&value)
	if err != nil {
		return false, fmt.Errorf("toggle item favorite: %w", err)
	}
	return value, nil
}

// TogglePinned flips the pinned flag without touching updated_at.
func (d *DB) TogglePinned(ctx context.Context, id string) (bool, error) {
	var value bool
	err := d.conn().QueryRowContext(ctx,
		"UPDATE clipboard_items SET is_pinned = NOT is_pinned WHERE id = ? RETURNING is_pinned", id).Scan(&value)
	if err != nil {
		return false, fmt.Errorf("toggle item pinned: %w", err)
	}
	return value, nil
}

// SetNote replaces an item's note without touching updated_at.
func (d *DB) SetNote(ctx context.Context, id string, note *string) error {
	_, err := d.conn().ExecContext(ctx, "UPDATE clipboard_items SET note = ? WHERE id = ?", note, id)
	if err != nil {
		return fmt.Errorf("update item note: %w", err)
	}
	return nil
}

// MarkFavorite sets the favorite flag without touching updated_at.
func (d *DB) MarkFavorite(ctx context.Context, id string) error {
	if _, err := d.conn().ExecContext(ctx,
		"UPDATE clipboard_items SET is_favorite = 1 WHERE id = ?", id); err != nil {
		return fmt.Errorf("mark item favorite: %w", err)
	}
	return nil
}

// SetGroup moves an item into a group without touching updated_at.
func (d *DB) SetGroup(ctx context.Context, id string, groupID *string) error {
	_, err := d.conn().ExecContext(ctx, "UPDATE clipboard_items SET group_id = ? WHERE id = ?", groupID, id)
	if err != nil {
		return fmt.Errorf("update item group: %w", err)
	}
	return nil
}

// Delete removes one item.
func (d *DB) Delete(ctx context.Context, id string) error {
	if _, err := d.conn().ExecContext(ctx, "DELETE FROM clipboard_items WHERE id = ?", id); err != nil {
		return fmt.Errorf("delete clipboard item: %w", err)
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanItem(row scanner) (*Item, error) {
	return scanItemRow(row, false)
}

func scanListItem(row scanner) (*Item, error) {
	return scanItemRow(row, true)
}

func scanItemRow(row scanner, withAppName bool) (*Item, error) {
	var (
		item                           Item
		subKind, groupID, sourceAppID  sql.NullString
		searchText, summary, fileTypes sql.NullString
		size, width, height            sql.NullInt64
		note, appName, appIcon         sql.NullString
		createdAt, updatedAt           string
	)
	dest := [...]any{
		&item.ID, &item.Kind, &subKind, &groupID, &sourceAppID, &item.Content,
		&item.ContentHash, &searchText, &summary, &fileTypes, &size, &width,
		&height, &item.UseCount, &item.IsFavorite, &item.IsPinned, &item.IsSensitive,
		&note, &createdAt, &updatedAt,
		&appName, &appIcon,
	}
	columnCount := len(dest) - 2
	if withAppName {
		columnCount = len(dest)
	}
	if err := row.Scan(dest[:columnCount]...); err != nil {
		return nil, err
	}
	if subKind.Valid {
		value := SubKind(subKind.String)
		item.SubKind = &value
	}
	item.GroupID = nullable(&groupID)
	item.SourceAppID = nullable(&sourceAppID)
	item.SearchText = nullable(&searchText)
	item.Summary = nullable(&summary)
	item.FileTypes = nullable(&fileTypes)
	item.Note = nullable(&note)
	item.SourceAppName = nullable(&appName)
	item.SourceAppIcon = nullable(&appIcon)
	item.Size = nullableInt(&size)
	item.Width = nullableInt(&width)
	item.Height = nullableInt(&height)
	item.CreatedAt = parseTime(createdAt)
	item.UpdatedAt = parseTime(updatedAt)
	return &item, nil
}

func nullable(v *sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	return &v.String
}

func nullableInt(v *sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	return &v.Int64
}
