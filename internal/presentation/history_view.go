package presentation

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

// HideAfterAction keeps a pinned panel visible even when an action asks
// to close the window after copy or paste.
func HideAfterAction(pinned, requested bool) bool {
	return requested && !pinned
}

// GroupExists reports whether groups contains id.
func GroupExists(groups []GroupOption, id string) bool {
	for _, group := range groups {
		if group.ID == id {
			return true
		}
	}
	return false
}

// OpenSelection resolves the content category and collection the panel
// selects when it opens. The two dimensions are independent: restoring a
// group must not discard the category, and clearing the group must not clear
// the category either.
func OpenSelection(opening HistoryOpenBehavior, filter, group string) (string, string) {
	nextFilter, nextGroup := filter, group
	if opening.Filter != "preserve" {
		nextFilter = opening.Filter
	}
	if opening.GroupID != "preserve" {
		nextGroup = opening.GroupID
	}
	return nextFilter, nextGroup
}

// HistoryRowAt builds one row at now.
func HistoryRowAt(item HistoryItem, now time.Time) HistoryRow {
	title, preview := HistoryRowTitlePreview(item)
	if title == "" {
		title = kindName(item.Kind)
	}
	// The metadata line under the content shows only the type and the
	// timestamp; everything else stays out of the row.
	detail := TypeName(item.Kind, item.SubKind)
	if !item.CreatedAt.IsZero() {
		timestamp := RelativeTime(now, item.CreatedAt)
		if item.TimeFormat == settings.TimeFormatAbsolute {
			timestamp = item.CreatedAt.Local().Format(time.DateTime)
		}
		var builder strings.Builder
		builder.Grow(len(detail) + len(timestamp) + 3)
		builder.WriteString(detail)
		builder.WriteString(" · ")
		builder.WriteString(timestamp)
		detail = builder.String()
	}
	return HistoryRow{
		ID:             item.ID,
		GroupID:        item.GroupID,
		Kind:           item.Kind,
		SubKind:        item.SubKind,
		Title:          title,
		Preview:        preview,
		Detail:         detail,
		ImagePath:      item.ImagePath,
		ImageWidth:     item.ImageWidth,
		ImageHeight:    item.ImageHeight,
		Files:          item.Files,
		SourceIconPath: item.SourceAppIcon,
		Note:           item.Note,
		Favorite:       item.Favorite,
		Pinned:         item.Pinned,
		CanDelete:      item.CanDelete,
		DeleteConfirm:  item.DeleteConfirm,
	}
}

// HistoryRows builds one page of rows with a single clock.
func HistoryRows(items []HistoryItem) []HistoryRow {
	rows := make([]HistoryRow, len(items))
	now := time.Now()
	for i, item := range items {
		rows[i] = HistoryRowAt(item, now)
	}
	return rows
}

// HistoryNoteReplacesContent applies the same note visibility rule to every
// content kind and platform.
func HistoryNoteReplacesContent(note string, mode settings.NoteDisplay, reveal bool) bool {
	return strings.TrimSpace(note) != "" && mode != settings.NoteDisplayBoth &&
		!(mode == settings.NoteDisplayHover && reveal)
}

// HistoryNotePreview keeps a separate note line compact without changing the
// saved note or the original clipboard content.
func HistoryNotePreview(note string) string {
	text := strings.Join(strings.Fields(note), " ")
	if text == "" {
		return ""
	}
	return i18n.T(i18n.NoteDetailPrefix) + text
}

// HistoryRowTitlePreview splits a text summary into a headline and the
// remaining body, so cards show a clear hierarchy instead of one dense
// block of copied text.
func HistoryRowTitlePreview(item HistoryItem) (string, string) {
	if item.Kind == "text" && IsWhitespaceOnly(item.Title) {
		return VisibleWhitespace(item.Title), ""
	}
	title := strings.TrimSpace(item.Title)
	if item.Kind != "text" || title == "" || strings.TrimSpace(item.Note) != "" {
		return title, ""
	}
	lineBreak := strings.IndexByte(title, '\n')
	if lineBreak < 0 {
		return title, ""
	}
	headline := strings.TrimSpace(title[:lineBreak])
	body := strings.TrimSpace(title[lineBreak+1:])
	if body == "" {
		return title, ""
	}
	if headline == "" {
		return body, ""
	}
	return headline, body
}

func kindName(kind string) string {
	switch kind {
	case "image":
		return i18n.T(i18n.KindImage)
	case "files":
		return i18n.T(i18n.KindFiles)
	default:
		return i18n.T(i18n.KindText)
	}
}

// TypeName labels a row's content type, preferring a text sub-kind such as
// HTML or a URL over the coarse kind name.
func TypeName(kind, subKind string) string {
	switch subKind {
	case "html":
		return "HTML"
	case "rtf":
		return "RTF"
	case "url":
		return i18n.T(i18n.SubKindURL)
	case "email":
		return i18n.T(i18n.SubKindEmail)
	case "color":
		return i18n.T(i18n.SubKindColor)
	case "path":
		return i18n.T(i18n.SubKindPath)
	}
	return kindName(kind)
}

// RelativeTime formats then relative to now for a list metadata line.
func RelativeTime(now, then time.Time) string {
	if then.IsZero() {
		return ""
	}
	diff := now.Sub(then)
	switch {
	case diff < time.Minute:
		return i18n.T(i18n.TimeNow)
	case diff < time.Hour:
		return i18n.Tf(i18n.TimeMinutesAgo, int(diff/time.Minute))
	case diff < 24*time.Hour:
		return i18n.Tf(i18n.TimeHoursAgo, int(diff/time.Hour))
	case diff < 48*time.Hour:
		return i18n.T(i18n.TimeYesterday)
	case diff < 7*24*time.Hour:
		return i18n.Tf(i18n.TimeDaysAgo, int(diff/(24*time.Hour)))
	default:
		return then.Local().Format("01-02")
	}
}

// FileTitle summarizes paths by their base names, as the list shows
// them.
func FileTitle(paths []string, max int) string {
	if len(paths) == 0 {
		return ""
	}
	limit := len(paths)
	if max > 0 && limit > max {
		limit = max
	}
	separator := i18n.T(i18n.FilesSeparator)
	var title strings.Builder
	for i := 0; i < limit; i++ {
		if i > 0 {
			title.WriteString(separator)
		}
		title.WriteString(filepath.Base(paths[i]))
	}
	if max > 0 && len(paths) > max {
		title.WriteString(i18n.Tf(i18n.FilesMore, len(paths)))
	}
	return title.String()
}
