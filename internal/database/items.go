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

// ImageFiles lists the image file names clipboard rows reference.
func (d *DB) ImageFiles(ctx context.Context) (map[string]struct{}, error) {
	files, err := d.queryStringSet(ctx,
		"SELECT content FROM clipboard_items WHERE kind = ?", string(KindImage))
	if err != nil {
		return nil, fmt.Errorf("list image files: %w", err)
	}
	return files, nil
}

// Item is one clipboard history row.
type Item struct {
	ID            string    `json:"id"`
	Kind          Kind      `json:"kind"`
	SubKind       *SubKind  `json:"subKind,omitempty"`
	GroupID       *string   `json:"groupId,omitempty"`
	SourceAppID   *string   `json:"sourceAppId,omitempty"`
	Content       string    `json:"content"`
	ContentHash   string    `json:"contentHash"`
	SearchText    *string   `json:"searchText,omitempty"`
	Summary       *string   `json:"summary,omitempty"`
	FileTypes     *string   `json:"fileTypes,omitempty"`
	Size          *int64    `json:"size,omitempty"`
	Width         *int64    `json:"width,omitempty"`
	Height        *int64    `json:"height,omitempty"`
	UseCount      int64     `json:"useCount"`
	IsFavorite    bool      `json:"isFavorite"`
	IsPinned      bool      `json:"isPinned"`
	IsSensitive   bool      `json:"isSensitive"`
	Note          *string   `json:"note,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	SourceAppName *string   `json:"sourceAppName,omitempty"`
	SourceAppIcon *string   `json:"sourceAppIconFile,omitempty"`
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
// existing row's use count and updated_at. The bool reports a dedupe hit.
func (d *DB) Upsert(ctx context.Context, item *Item) (id string, deduplicated bool, err error) {
	if item.ContentHash == "" {
		item.ContentHash = Hash(item.Kind, item.Content)
	}
	const reuse = `UPDATE clipboard_items SET use_count = use_count + 1, updated_at = ?
		WHERE id = (SELECT id FROM clipboard_items WHERE content_hash = ? ORDER BY created_at DESC LIMIT 1)
		RETURNING id`
	err = d.conn().QueryRowContext(ctx, reuse, now(), item.ContentHash).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, fmt.Errorf("reuse clipboard item: %w", err)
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
	if _, err := d.conn().ExecContext(ctx, insertItemSQL, itemArgs(item)...); err != nil {
		return "", false, fmt.Errorf("insert clipboard item: %w", err)
	}
	return item.ID, false, nil
}

// IncrementUseCount records one reuse of an existing row.
func (d *DB) IncrementUseCount(ctx context.Context, id string) error {
	_, err := d.conn().ExecContext(ctx,
		"UPDATE clipboard_items SET use_count = use_count + 1, updated_at = ? WHERE id = ?",
		now(), id)
	if err != nil {
		return fmt.Errorf("increment item use count: %w", err)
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
	return item, nil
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

	page := Page{Items: make([]Item, 0, min(limit, 128))}
	state := newItemScanState()
	for rows.Next() {
		page.Items = append(page.Items, Item{})
		if err := state.scan(rows, &page.Items[len(page.Items)-1], true); err != nil {
			return Page{}, fmt.Errorf("scan clipboard item: %w", err)
		}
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
	clauses := make([]string, 1, 6)
	clauses[0] = "1 = 1"
	args := make([]any, 0, 6)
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
			pattern := "%" + escapeLike(keyword) + "%"
			clauses = append(clauses, `(clipboard_items.search_text LIKE ? ESCAPE '\' OR clipboard_items.note LIKE ? ESCAPE '\')`)
			args = append(args, pattern, pattern)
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
	if len(tokens) == 1 {
		return `"` + strings.ReplaceAll(tokens[0], `"`, `""`) + `"*`, true
	}
	quoted := make([]string, 0, len(tokens))
	for _, token := range tokens {
		quoted = append(quoted, `"`+strings.ReplaceAll(token, `"`, `""`)+`"*`)
	}
	return strings.Join(quoted, " "), true
}

func escapeLike(keyword string) string {
	if !strings.ContainsAny(keyword, `\%_`) {
		return keyword
	}
	var b strings.Builder
	b.Grow(len(keyword) + 4)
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

// UnindexedImage identifies an image history row whose OCR pass has not
// completed successfully yet.
type UnindexedImage struct {
	RowID int64
	ID    string
}

// UnindexedImages returns a page of image items that still need OCR, newest
// first. Images whose OCR completed without text have ocr_indexed = 1 and are
// excluded, while failed attempts keep ocr_indexed = 0 for a later retry.
// Pass the last returned RowID as beforeRowID to fetch the next page; zero
// starts from the newest row.
func (d *DB) UnindexedImages(ctx context.Context, beforeRowID int64, limit int) ([]UnindexedImage, error) {
	if limit <= 0 {
		limit = 100
	}
	if beforeRowID <= 0 {
		beforeRowID = 1<<62 - 1
	}
	rows, err := d.conn().QueryContext(ctx, `
		SELECT rowid, id FROM clipboard_items
		WHERE rowid < ? AND kind = 'image'
			AND ocr_indexed = 0
			AND (search_text IS NULL OR TRIM(search_text) = '')
		ORDER BY rowid DESC LIMIT ?`, beforeRowID, limit)
	if err != nil {
		return nil, fmt.Errorf("query unindexed images: %w", err)
	}
	defer rows.Close()
	var images []UnindexedImage
	for rows.Next() {
		var image UnindexedImage
		if err := rows.Scan(&image.RowID, &image.ID); err != nil {
			return nil, fmt.Errorf("scan unindexed image: %w", err)
		}
		images = append(images, image)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read unindexed images: %w", err)
	}
	return images, nil
}

// ImageOCRIndexed reports whether an image item's OCR pass has completed
// successfully, including passes that recognized no text.
func (d *DB) ImageOCRIndexed(ctx context.Context, id string) (bool, error) {
	var indexed bool
	err := d.conn().QueryRowContext(ctx,
		"SELECT ocr_indexed <> 0 FROM clipboard_items WHERE id = ? AND kind = 'image'", id).Scan(&indexed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read image OCR state: %w", err)
	}
	return indexed, nil
}

// SetImageSearchText records a completed OCR pass for an image item without
// touching updated_at. text may be nil when OCR succeeded with no recognized
// text; ocr_indexed is still set so backfill does not repeat the work. Failed
// OCR attempts must not call this method. The FTS triggers keep the search
// index in sync.
func (d *DB) SetImageSearchText(ctx context.Context, id string, text *string) error {
	_, err := d.conn().ExecContext(ctx,
		"UPDATE clipboard_items SET search_text = ?, ocr_indexed = 1 WHERE id = ? AND kind = 'image'", text, id)
	if err != nil {
		return fmt.Errorf("update image search text: %w", err)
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
	item := new(Item)
	if err := newItemScanState().scan(row, item, false); err != nil {
		return nil, err
	}
	return item, nil
}

func scanListItem(row scanner) (*Item, error) {
	item := new(Item)
	if err := newItemScanState().scan(row, item, true); err != nil {
		return nil, err
	}
	return item, nil
}

type itemScanValues struct {
	subKind, groupID, sourceAppID  sql.NullString
	searchText, summary, fileTypes sql.NullString
	size, width, height            sql.NullInt64
	note, appName, appIcon         sql.NullString
	createdAt, updatedAt           string
}

// itemNullValues owns the copied nullable values for one scanned item so
// pointers stay valid after the reusable scan buffers move to the next row.
type itemNullValues struct {
	subKind                        SubKind
	groupID, sourceAppID           string
	searchText, summary, fileTypes string
	note, appName, appIcon         string
	size, width, height            int64
}

// itemScanState keeps the Scan destination array and nullable scan buffers
// reusable across rows of one query.
type itemScanState struct {
	values itemScanValues
	dest   [22]any
}

func newItemScanState() *itemScanState {
	state := &itemScanState{}
	state.dest = [...]any{
		nil, nil, &state.values.subKind, &state.values.groupID, &state.values.sourceAppID, nil,
		nil, &state.values.searchText, &state.values.summary, &state.values.fileTypes, &state.values.size, &state.values.width,
		&state.values.height, nil, nil, nil, nil,
		&state.values.note, &state.values.createdAt, &state.values.updatedAt,
		&state.values.appName, &state.values.appIcon,
	}
	return state
}

func (s *itemScanState) scan(row scanner, item *Item, withAppName bool) error {
	s.dest[0] = &item.ID
	s.dest[1] = &item.Kind
	s.dest[5] = &item.Content
	s.dest[6] = &item.ContentHash
	s.dest[13] = &item.UseCount
	s.dest[14] = &item.IsFavorite
	s.dest[15] = &item.IsPinned
	s.dest[16] = &item.IsSensitive
	columnCount := len(s.dest) - 2
	if withAppName {
		columnCount = len(s.dest)
	}
	if err := row.Scan(s.dest[:columnCount]...); err != nil {
		return err
	}
	s.values.assign(item, withAppName)
	return nil
}

func ensureNullValues(box **itemNullValues) *itemNullValues {
	if *box == nil {
		*box = new(itemNullValues)
	}
	return *box
}

func (v *itemScanValues) assign(item *Item, withAppName bool) {
	var box *itemNullValues
	if v.subKind.Valid {
		storage := ensureNullValues(&box)
		storage.subKind = SubKind(v.subKind.String)
		item.SubKind = &storage.subKind
	}
	if v.groupID.Valid {
		storage := ensureNullValues(&box)
		storage.groupID = v.groupID.String
		item.GroupID = &storage.groupID
	}
	if v.sourceAppID.Valid {
		storage := ensureNullValues(&box)
		storage.sourceAppID = v.sourceAppID.String
		item.SourceAppID = &storage.sourceAppID
	}
	if v.searchText.Valid {
		storage := ensureNullValues(&box)
		storage.searchText = v.searchText.String
		item.SearchText = &storage.searchText
	}
	if v.summary.Valid {
		storage := ensureNullValues(&box)
		storage.summary = v.summary.String
		item.Summary = &storage.summary
	}
	if v.fileTypes.Valid {
		storage := ensureNullValues(&box)
		storage.fileTypes = v.fileTypes.String
		item.FileTypes = &storage.fileTypes
	}
	if v.note.Valid {
		storage := ensureNullValues(&box)
		storage.note = v.note.String
		item.Note = &storage.note
	}
	if withAppName {
		if v.appName.Valid {
			storage := ensureNullValues(&box)
			storage.appName = v.appName.String
			item.SourceAppName = &storage.appName
		}
		if v.appIcon.Valid {
			storage := ensureNullValues(&box)
			storage.appIcon = v.appIcon.String
			item.SourceAppIcon = &storage.appIcon
		}
	}
	if v.size.Valid {
		storage := ensureNullValues(&box)
		storage.size = v.size.Int64
		item.Size = &storage.size
	}
	if v.width.Valid {
		storage := ensureNullValues(&box)
		storage.width = v.width.Int64
		item.Width = &storage.width
	}
	if v.height.Valid {
		storage := ensureNullValues(&box)
		storage.height = v.height.Int64
		item.Height = &storage.height
	}
	item.CreatedAt = parseTime(v.createdAt)
	item.UpdatedAt = parseTime(v.updatedAt)
}
