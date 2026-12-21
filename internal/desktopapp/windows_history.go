//go:build windows

package desktopapp

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sound"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func (h *windowsHistory) Updates() <-chan struct{} { return h.changed }

func (h *windowsHistory) PanelOptions() presentation.HistoryPanelOptions {
	cfg := h.store.Snapshot().Clipboard
	mode := cfg.Content.AutoPaste
	return presentation.HistoryPanelOptions{
		Behavior: presentation.PanelBehavior{
			SingleClick: mode == settings.AutoPasteSingleClickCopy || mode == settings.AutoPasteSingleClickPaste,
			DoubleClick: mode == settings.AutoPasteDoubleClickCopy || mode == settings.AutoPasteDoubleClickPaste,
			Paste:       mode == settings.AutoPasteSingleClickPaste || mode == settings.AutoPasteDoubleClickPaste,
		},
		Display: historyDisplay(cfg),
	}
}

// OpenBehavior returns the browsing state restored when the panel opens.
// Clearing filters starts a fresh view, so it also returns to the top.
func (h *windowsHistory) OpenBehavior() presentation.HistoryOpenBehavior {
	window := h.store.Snapshot().Clipboard.Window
	behavior := presentation.HistoryOpenBehavior{
		ScrollTop: window.ScrollToTopOnOpen || window.ClearFiltersOnOpen,
	}
	if window.ClearFiltersOnOpen {
		return behavior
	}
	behavior.Filter = "preserve"
	behavior.GroupID = "preserve"
	return behavior
}

func (h *windowsHistory) Copy(ctx context.Context, id string, plain bool) error {
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return err
	}
	if h.runtime == nil || h.runtime.service == nil {
		return i18n.Error(i18n.ClipboardServiceDown)
	}
	if err := h.runtime.service.WriteItem(ctx, entry, plain); err != nil {
		return err
	}
	h.runtime.triggerSound(sound.Copy)
	if h.store.Snapshot().Clipboard.Content.CopyThenHideWindow && h.onHide != nil {
		h.onHide()
	}
	return nil
}

// CopyText writes plain text to the pasteboard as a self-write so the watcher
// does not record the copied preview fragment as clipboard history.
func (h *windowsHistory) CopyText(_ context.Context, text string) error {
	return h.copyText(text)
}

// copyText writes plain text to the pasteboard as a self-write so the watcher
// does not record the copied diagnostics as clipboard history.
func (h *windowsHistory) copyText(text string) error {
	if h.runtime == nil || h.runtime.service == nil || h.runtime.service.Writer == nil {
		return i18n.Error(i18n.ClipboardServiceDown)
	}
	write := func() (int, bool, error) {
		return h.runtime.service.Writer.Write(clipboard.WritePayload{Text: text})
	}
	if h.runtime.service.Guard != nil {
		return h.runtime.service.Guard.Write(write)
	}
	_, _, err := write()
	return err
}

func (h *windowsHistory) Paste(ctx context.Context, id string) error {
	if h.onPaste == nil {
		return i18n.Error(i18n.ShellUnavailable)
	}
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return err
	}
	if h.runtime == nil || h.runtime.service == nil {
		return i18n.Error(i18n.ClipboardServiceDown)
	}
	plain := entry.Kind == database.KindText && h.policy != nil && h.policy.PastePlain(h.pasteTargetApp())
	if err := h.runtime.service.WriteItem(ctx, entry, plain); err != nil {
		return err
	}
	return h.onPaste(ctx)
}

func (h *windowsHistory) rememberPasteTarget() {
	id, _ := windows.ForegroundApp()
	if id == "" || (h.excluded != nil && h.excluded(id)) {
		return
	}
	h.pasteMu.Lock()
	h.pasteTarget = id
	h.pasteMu.Unlock()
}

func (h *windowsHistory) pasteTargetApp() string {
	h.pasteMu.Lock()
	defer h.pasteMu.Unlock()
	return h.pasteTarget
}

// SaveNote persists a trimmed note, truncates it to the shared 256-rune
// limit and applies auto-favorite when a non-empty note is saved.
func (h *windowsHistory) SaveNote(ctx context.Context, id, value string) error {
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return err
	}
	value = strings.TrimSpace(value)
	var note *string
	if value != "" {
		value = presentation.TruncateRunes(value, windowsNoteMaxChars)
		note = &value
	}
	unchanged := entry.Note == nil && note == nil ||
		entry.Note != nil && note != nil && *entry.Note == *note
	if !unchanged {
		if err := h.db.SetNote(ctx, id, note); err != nil {
			return err
		}
	}
	if note != nil && !entry.IsFavorite && h.store != nil && h.store.Snapshot().Clipboard.Content.AutoFavorite {
		return h.db.MarkFavorite(ctx, id)
	}
	return nil
}

const windowsNoteMaxChars = presentation.NoteMaxChars

func (h *windowsHistory) ToggleFavorite(ctx context.Context, id string) (bool, error) {
	return h.db.ToggleFavorite(ctx, id)
}

func (h *windowsHistory) TogglePinned(ctx context.Context, id string) (bool, error) {
	return h.db.TogglePinned(ctx, id)
}

func (h *windowsHistory) Clear(ctx context.Context, all bool) error {
	if h.runtime == nil || h.runtime.service == nil {
		return i18n.Error(i18n.ClipboardServiceDown)
	}
	if _, err := h.runtime.service.Clear(ctx, all, all); err != nil {
		return err
	}
	select {
	case h.runtime.changed <- struct{}{}:
	default:
	}
	return nil
}

func (h *windowsHistory) Delete(ctx context.Context, id string) error {
	entry, err := h.db.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if entry == nil {
		return nil
	}
	if entry.IsPinned {
		return i18n.Error(i18n.ErrorDeletePinned)
	}
	if entry.IsFavorite {
		return i18n.Error(i18n.ErrorDeleteFavorite)
	}
	if err := h.db.Delete(ctx, id); err != nil {
		return err
	}
	if entry.Kind == database.KindImage {
		if err := h.images.Remove(entry.Content); err != nil {
			return fmt.Errorf(i18n.T(i18n.ErrorDeleteImage), err)
		}
	}
	return nil
}

func (h *windowsHistory) List(ctx context.Context, query presentation.HistoryQuery) (presentation.HistoryPage, error) {
	cfg := h.store.Snapshot().Clipboard
	var favorite *bool
	if query.FavoriteOnly {
		value := true
		favorite = &value
	}
	var groupID *string
	if query.GroupID != "" {
		groupID = &query.GroupID
	}
	page, err := h.db.Page(ctx, database.Query{
		GroupID:  groupID,
		Filter:   query.Filter,
		Favorite: favorite,
		Keyword:  query.Keyword,
		Sort:     database.Sort(cfg.Content.Sort),
		Limit:    query.Limit,
		Offset:   query.Offset,
	})
	if err != nil {
		return presentation.HistoryPage{}, err
	}
	items := make([]presentation.HistoryItem, 0, len(page.Items))
	display := historyDisplay(cfg)
	icons := &historyIconCache{}
	for _, item := range page.Items {
		items = append(items, h.item(ctx, item, cfg, display, icons))
	}
	return presentation.HistoryPage{Items: items, Total: page.Total, HasMore: page.HasMore}, nil
}

func (h *windowsHistory) item(ctx context.Context, entry database.Item, cfg settings.Clipboard, display presentation.PanelDisplay, icons *historyIconCache) presentation.HistoryItem {
	row := presentation.HistoryItem{
		ID:            entry.ID,
		Kind:          string(entry.Kind),
		CreatedAt:     entry.CreatedAt,
		Favorite:      entry.IsFavorite,
		Pinned:        entry.IsPinned,
		CanDelete:     !entry.IsFavorite && !entry.IsPinned,
		DeleteConfirm: cfg.Content.ConfirmDelete,
	}
	if entry.GroupID != nil {
		row.GroupID = *entry.GroupID
	}
	if entry.SubKind != nil {
		row.SubKind = string(*entry.SubKind)
	}
	if entry.SourceAppName != nil {
		row.SourceApp = *entry.SourceAppName
	}
	if entry.SourceAppIcon != nil && h.appIcons != nil {
		row.SourceAppIcon = icons.sourceApp(h.appIcons, *entry.SourceAppIcon)
	}
	if entry.Note != nil {
		row.Note = *entry.Note
	}
	switch entry.Kind {
	case database.KindText:
		if entry.Summary != nil {
			row.Title = *entry.Summary
		}
		if entry.IsSensitive && cfg.Sensitive.RedactsSecrets() {
			row.Title = clipboard.MaskSecret(row.Title)
		}
	case database.KindImage:
		if entry.Width != nil && entry.Height != nil {
			row.Title = i18n.Tf(i18n.ImageSizeTitle, *entry.Width, *entry.Height)
			row.ImageWidth = int(*entry.Width)
			row.ImageHeight = int(*entry.Height)
		} else {
			row.Title = i18n.T(i18n.KindImage)
		}
		thumb := h.images.ThumbPath(entry.Content)
		if _, err := os.Stat(thumb); err == nil {
			row.ImagePath = thumb
		} else {
			row.ImagePath = h.images.OriginPath(entry.Content)
		}
	case database.KindFiles:
		files := clipboard.DecodeFiles(entry.Content)
		row.Title = presentation.FileTitle(files, display.FileMaxCount)
		entries := presentation.DescribeFileEntries(files, entry.FileTypes, display.FileMaxCount)
		row.FileSummary = presentation.FileSummary(entries, len(files))
		row.Files = make([]presentation.HistoryFile, 0, len(entries))
		for _, fileEntry := range entries {
			row.Files = append(row.Files, historyFile(fileEntry, h.fileIconPath(ctx, fileEntry, icons)))
		}
		if len(files) == 1 && len(entries) == 1 && entries[0].IsImage && entries[0].Exists {
			if width, height, ok := h.cachedImageSize(entries[0].Path); ok {
				row.ImageWidth = width
				row.ImageHeight = height
				row.ImagePath = entries[0].Path
			}
		}
	}
	return row
}

func historyDisplay(cfg settings.Clipboard) presentation.PanelDisplay {
	textLines, imageHeight, fileCount := cfg.Display.Density.Metrics()
	return presentation.PanelDisplay{
		TextMaxLines:   int(textLines),
		ImageMaxHeight: int(imageHeight),
		FileMaxCount:   int(fileCount),
		ShowOriginal:   cfg.Content.ShowOriginalPreview,
	}
}

type historyFileIconKey struct {
	cacheKey string
	exists   bool
}

// historyIconCache shares icon existence lookups between rows of one page.
type historyIconCache struct {
	sourceApps map[string]string
	fileTypes  map[historyFileIconKey]string
}

func (c *historyIconCache) sourceApp(store *storage.AppIconStore, name string) string {
	if path, ok := c.sourceApps[name]; ok {
		return path
	}
	if c.sourceApps == nil {
		c.sourceApps = make(map[string]string)
	}
	path := store.ExistingPath(name)
	c.sourceApps[name] = path
	return path
}

func (h *windowsHistory) fileIconPath(ctx context.Context, entry presentation.FileEntry, icons *historyIconCache) string {
	if h.fileIcons == nil {
		return ""
	}
	key := historyFileIconKey{cacheKey: windowsFileIconCacheKey(entry.Path, entry.IsDir), exists: entry.Exists}
	if path, ok := icons.fileTypes[key]; ok {
		return path
	}
	if icons.fileTypes == nil {
		icons.fileTypes = make(map[historyFileIconKey]string)
	}
	var path string
	if entry.Exists {
		path = h.fileIcons.path(ctx, entry.Path, entry.IsDir, true)
	} else {
		path = h.fileIcons.Path(ctx, entry.Path, entry.IsDir)
	}
	icons.fileTypes[key] = path
	return path
}

func historyFile(entry presentation.FileEntry, iconPath string) presentation.HistoryFile {
	return presentation.HistoryFile{
		Name:     entry.Name,
		Path:     entry.Path,
		Detail:   presentation.FileEntryDetail(entry),
		IconPath: iconPath,
		IsDir:    entry.IsDir,
		IsImage:  entry.IsImage,
		Missing:  !entry.Exists,
	}
}

func (h *windowsHistory) Preview(ctx context.Context, id string) (presentation.HistoryPreview, error) {
	entry, err := h.db.FindByID(ctx, id)
	if err != nil {
		return presentation.HistoryPreview{}, err
	}
	if entry == nil {
		return presentation.HistoryPreview{}, i18n.Error(i18n.HistoryItemMissing)
	}
	cfg := h.store.Snapshot().Clipboard
	redact := entry.IsSensitive && cfg.Sensitive.RedactsSecrets()
	preview := presentation.HistoryPreview{Enabled: true, Kind: string(entry.Kind)}
	icons := &historyIconCache{}
	switch entry.Kind {
	case database.KindImage:
		preview.Title = i18n.T(i18n.PreviewTitleImage)
		leading := ""
		if entry.Width != nil && entry.Height != nil {
			leading = i18n.Tf(i18n.ImageSizeTitle, *entry.Width, *entry.Height)
		}
		preview.Meta = previewMeta(entry, leading)
		preview.ImagePath = h.images.OriginPath(entry.Content)
	case database.KindFiles:
		files := clipboard.DecodeFiles(entry.Content)
		entries := presentation.DescribeFileEntries(files, entry.FileTypes, presentation.FilePreviewEntryLimit)
		preview.Title = i18n.T(i18n.PreviewTitleFiles)
		preview.Meta = previewMeta(entry, presentation.FileSummary(entries, len(files)))
		preview.Text = presentation.FilePreviewText(entries, len(files))
		list := &presentation.FilePreviewList{Files: make([]presentation.HistoryFile, 0, len(entries))}
		for _, fileEntry := range entries {
			list.Files = append(list.Files, historyFile(fileEntry, h.fileIconPath(ctx, fileEntry, icons)))
		}
		if len(entries) < len(files) {
			list.Note = i18n.Tf(i18n.FilePreviewTruncated, len(entries), len(files))
		}
		preview.FileList = list
		if len(entries) == 1 && entries[0].IsImage && entries[0].Exists {
			if _, _, ok := h.cachedImageSize(entries[0].Path); ok {
				preview.ImagePath = entries[0].Path
			}
		}
	default:
		preview.Title = i18n.T(i18n.PreviewTitleText)
		preview.Meta = previewMeta(entry, "")
		preview.Text = entry.Content
		richSubKind := entry.SubKind != nil && (*entry.SubKind == database.SubHTML || *entry.SubKind == database.SubRTF)
		if richSubKind && entry.SearchText != nil {
			preview.Text = *entry.SearchText
		}
		whitespace := presentation.IsWhitespaceOnly(preview.Text)
		if whitespace && entry.Summary != nil {
			preview.Title = presentation.VisibleWhitespace(*entry.Summary)
		}
		if richSubKind && !redact && !whitespace {
			preview.RichFormat = string(*entry.SubKind)
			preview.RichText = entry.Content
		}
		if redact {
			preview.Text = clipboard.MaskSecret(preview.Text)
		}
	}
	return preview, nil
}

func previewMeta(item *database.Item, leading string) string {
	subKind := ""
	if item.SubKind != nil {
		subKind = string(*item.SubKind)
	}
	label := leading
	if label == "" || subKind != "" {
		label = presentation.TypeName(string(item.Kind), subKind)
	}
	var meta strings.Builder
	meta.Grow(len(label) + 48)
	meta.WriteString(label)
	if item.Size != nil && item.Kind != database.KindImage {
		meta.WriteString(" · ")
		meta.WriteString(presentation.FormatBytes(*item.Size))
	}
	if item.SourceAppName != nil && *item.SourceAppName != "" {
		meta.WriteString(" · ")
		meta.WriteString(*item.SourceAppName)
	}
	meta.WriteString(" · ")
	meta.WriteString(item.CreatedAt.Local().Format(time.DateTime))
	return meta.String()
}
