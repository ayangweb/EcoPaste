//go:build windows

package desktopapp

import (
	"context"
	"fmt"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sound"
)

func (h *windowsHistory) Updates() <-chan struct{} { return h.changed }

func (h *windowsHistory) PanelOptions() presentation.HistoryPanelOptions {
	snapshot := h.store.Snapshot()
	cfg := snapshot.Clipboard
	mode := cfg.Content.AutoPaste
	return presentation.HistoryPanelOptions{
		Behavior: presentation.PanelBehavior{
			SingleClick:           mode == settings.AutoPasteSingleClickCopy || mode == settings.AutoPasteSingleClickPaste,
			DoubleClick:           mode == settings.AutoPasteDoubleClickCopy || mode == settings.AutoPasteDoubleClickPaste,
			Paste:                 mode == settings.AutoPasteSingleClickPaste || mode == settings.AutoPasteDoubleClickPaste,
			MiddleClickPastePlain: cfg.Content.MiddleClickAction == settings.MiddleClickPastePlain,
		},
		Display:   historyDisplay(cfg),
		Shortcuts: presentation.PanelShortcutsFromSettings(snapshot.Shortcuts),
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
	updated, err := h.runtime.service.WriteItem(ctx, entry, plain)
	if err != nil {
		return err
	}
	h.refreshAfterReuse(updated)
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
	return h.paste(ctx, id, false)
}

func (h *windowsHistory) PastePlain(ctx context.Context, id string) error {
	return h.paste(ctx, id, true)
}

func (h *windowsHistory) paste(ctx context.Context, id string, forcePlain bool) error {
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
	plain := entry.Kind == database.KindText &&
		(forcePlain || h.policy != nil && h.policy.PastePlain(h.pasteTargetApp()))
	updated, err := h.runtime.service.WriteItem(ctx, entry, plain)
	if err != nil {
		return err
	}
	h.refreshAfterReuse(updated)
	return h.onPaste(ctx)
}

func (h *windowsHistory) refreshAfterReuse(updated bool) {
	if updated && h.store.Snapshot().Clipboard.Content.Sort.RefreshesOnReuse() {
		h.runtime.signal()
	}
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

// EditContent opens the text editor for one history entry.
func (h *windowsHistory) EditContent(ctx context.Context, id string) (presentation.EditContent, error) {
	return editHistoryContent(h.findEntry(ctx, id))
}

// SaveEdit applies edited text to one text history entry.
func (h *windowsHistory) SaveEdit(ctx context.Context, id, text string) error {
	var service *clipboard.Service
	if h.runtime != nil {
		service = h.runtime.service
	}
	return editHistoryText(ctx, service, id, text)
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
	page, err := h.db.Page(ctx, clipboard.HistoryFilter(query, database.Sort(cfg.Content.Sort)))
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
	return historyRow(entry, cfg, display, h.images, h.appIcons, icons,
		func(fileEntry presentation.FileEntry) string { return h.fileIconPath(ctx, fileEntry, icons) },
		h.cachedImageSize)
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

func (h *windowsHistory) Preview(ctx context.Context, id string) (presentation.HistoryPreview, error) {
	entry, err := h.db.FindByID(ctx, id)
	if err != nil {
		return presentation.HistoryPreview{}, err
	}
	if entry == nil {
		return presentation.HistoryPreview{}, i18n.Error(i18n.HistoryItemMissing)
	}
	cfg := h.store.Snapshot().Clipboard
	icons := &historyIconCache{}
	return historyPreview(entry, cfg, h.images,
		func(fileEntry presentation.FileEntry) string { return h.fileIconPath(ctx, fileEntry, icons) },
		h.cachedImageSize), nil
}

func (h *windowsHistory) MatchingItems(ctx context.Context, q presentation.HistoryQuery) ([]presentation.SelectionItem, error) {
	return clipboard.MatchingItems(ctx, h.db, clipboard.HistoryFilter(q, database.Sort(h.store.Snapshot().Clipboard.Content.Sort)))
}
func (h *windowsHistory) Batch(ctx context.Context, r presentation.BatchRequest) (bool, error) {
	if h.runtime == nil || h.runtime.service == nil {
		return false, i18n.Error(i18n.ClipboardServiceDown)
	}
	return runHistoryBatch(ctx, r, h.runtime.service, h.store, h.runtime.triggerSound, h.onHide, h.onPaste)
}
