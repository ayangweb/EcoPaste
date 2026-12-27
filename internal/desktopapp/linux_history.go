//go:build linux

package desktopapp

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/itemshortcut"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sound"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

// linuxHistory backs the shared history panel with the real database,
// settings, X11 clipboard capture/write and XTEST paste injection.
type linuxHistory struct {
	db        *database.DB
	store     *settings.Store
	images    *storage.ImageStore
	appIcons  *storage.AppIconStore
	fileIcons *linuxFileIconCache
	runtime   *linuxClipboardRuntime
	policy    *sourceapp.Policy
	changed   chan struct{}
	drag      dragState

	frontmostApp func() string
	excluded     func(string) bool
	pasteMu      sync.Mutex
	pasteTarget  string

	onHide            func()
	onPaste           func(context.Context) error
	openURL           func(string) error
	openPath          func(string) error
	revealPath        func(string) error
	saveFile          func(context.Context, core.SaveOptions) (bool, error)
	applyItemShortcut itemshortcut.Registrar
	suspendShortcuts  func(bool)
}

func newLinuxHistory(db *database.DB, store *settings.Store, images *storage.ImageStore, appIcons *storage.AppIconStore, fileIcons *linuxFileIconCache) *linuxHistory {
	return &linuxHistory{
		db: db, store: store, images: images, appIcons: appIcons, fileIcons: fileIcons,
		changed: make(chan struct{}, 1),
	}
}

func (h *linuxHistory) signal() {
	select {
	case h.changed <- struct{}{}:
	default:
	}
}

func (h *linuxHistory) Updates() <-chan struct{} { return h.changed }

func (h *linuxHistory) SetShortcutsSuspended(suspended bool) {
	if h.suspendShortcuts != nil {
		h.suspendShortcuts(suspended)
	}
}

func (h *linuxHistory) PanelOptions() presentation.HistoryPanelOptions {
	snapshot := h.store.Snapshot()
	cfg := snapshot.Clipboard
	mode := cfg.Content.AutoPaste
	return presentation.HistoryPanelOptions{
		Behavior: presentation.PanelBehavior{
			SingleClick: mode == settings.AutoPasteSingleClickCopy || mode == settings.AutoPasteSingleClickPaste,
			DoubleClick: mode == settings.AutoPasteDoubleClickCopy || mode == settings.AutoPasteDoubleClickPaste,
			Paste:       mode == settings.AutoPasteSingleClickPaste || mode == settings.AutoPasteDoubleClickPaste,
		},
		Display:   historyDisplay(cfg),
		Shortcuts: presentation.PanelShortcutsFromSettings(snapshot.Shortcuts),
	}
}

func (h *linuxHistory) OpenBehavior() presentation.HistoryOpenBehavior {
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

func (h *linuxHistory) List(ctx context.Context, query presentation.HistoryQuery) (presentation.HistoryPage, error) {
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
	var fileIcon func(presentation.FileEntry) string
	if h.fileIcons != nil {
		fileIcon = func(entry presentation.FileEntry) string {
			return h.fileIcons.Path(ctx, entry.Path, entry.IsDir)
		}
	}
	for _, item := range page.Items {
		items = append(items, historyRow(item, cfg, display, h.images, h.appIcons, icons, fileIcon, storage.ImagePixelSize))
	}
	return presentation.HistoryPage{Items: items, Total: page.Total, HasMore: page.HasMore}, nil
}

func (h *linuxHistory) Preview(ctx context.Context, id string) (presentation.HistoryPreview, error) {
	entry, err := h.db.FindByID(ctx, id)
	if err != nil {
		return presentation.HistoryPreview{}, err
	}
	if entry == nil {
		return presentation.HistoryPreview{}, i18n.Error(i18n.HistoryItemMissing)
	}
	var fileIcon func(presentation.FileEntry) string
	if h.fileIcons != nil {
		fileIcon = func(fileEntry presentation.FileEntry) string {
			return h.fileIcons.Path(ctx, fileEntry.Path, fileEntry.IsDir)
		}
	}
	return historyPreview(entry, h.store.Snapshot().Clipboard, h.images, fileIcon, storage.ImagePixelSize), nil
}

func (h *linuxHistory) Copy(ctx context.Context, id string, plain bool) error {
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
// does not record the copied diagnostics or preview fragment as history.
func (h *linuxHistory) CopyText(_ context.Context, text string) error {
	if h.runtime == nil || h.runtime.service == nil || h.runtime.service.Writer == nil {
		return i18n.Error(i18n.ClipboardServiceDown)
	}
	_, _, err := h.runtime.service.Writer.Write(clipboard.WritePayload{Text: text})
	return err
}

func (h *linuxHistory) Paste(ctx context.Context, id string) error {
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
	updated, err := h.runtime.service.WriteItem(ctx, entry, plain)
	if err != nil {
		return err
	}
	h.refreshAfterReuse(updated)
	return h.onPaste(ctx)
}

func (h *linuxHistory) refreshAfterReuse(updated bool) {
	if updated && h.store.Snapshot().Clipboard.Content.Sort.RefreshesOnReuse() {
		h.signal()
	}
}

// rememberPasteTarget records the application in front before the panel takes
// focus, so a Paste-Plain rule applies to the app receiving the paste.
func (h *linuxHistory) rememberPasteTarget() {
	if h.frontmostApp == nil {
		return
	}
	id := h.frontmostApp()
	if id == "" || (h.excluded != nil && h.excluded(id)) {
		return
	}
	h.pasteMu.Lock()
	h.pasteTarget = id
	h.pasteMu.Unlock()
}

func (h *linuxHistory) pasteTargetApp() string {
	h.pasteMu.Lock()
	defer h.pasteMu.Unlock()
	return h.pasteTarget
}

func (h *linuxHistory) Open(ctx context.Context, id string) error {
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return err
	}
	if entry.Kind == database.KindText && entry.SubKind != nil {
		value := strings.TrimSpace(entry.Content)
		switch *entry.SubKind {
		case database.SubURL:
			if hasLeadingWww(value) {
				value = "https://" + value
			}
			if h.openURL == nil {
				return i18n.Error(i18n.ErrorOpenUnsupported)
			}
			return h.openURL(value)
		case database.SubEmail:
			if h.openURL == nil {
				return i18n.Error(i18n.ErrorOpenUnsupported)
			}
			return h.openURL("mailto:" + value)
		case database.SubPath:
			if h.openPath == nil {
				return i18n.Error(i18n.ErrorOpenFile)
			}
			return h.openPath(presentation.PathValue(entry.Content))
		}
	}
	return i18n.Error(i18n.ErrorOpenUnsupported)
}

func (h *linuxHistory) Reveal(ctx context.Context, id string) error {
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return err
	}
	var path string
	switch {
	case entry.Kind == database.KindFiles:
		path = firstExistingPath(clipboard.DecodeFiles(entry.Content))
	case entry.Kind == database.KindText && entry.SubKind != nil && *entry.SubKind == database.SubPath:
		path = presentation.PathValue(entry.Content)
	default:
		return i18n.Error(i18n.ErrorRevealUnsupported)
	}
	if h.revealPath == nil || path == "" {
		return i18n.Error(i18n.ErrorRevealUnsupported)
	}
	return h.revealPath(path)
}

func (h *linuxHistory) SaveImage(ctx context.Context, id string) error {
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return err
	}
	if entry.Kind != database.KindImage {
		return i18n.Error(i18n.ErrorNotImage)
	}
	if h.images == nil || h.saveFile == nil {
		return i18n.Error(i18n.NoticeImageSaveFailed)
	}
	data, err := h.images.Read(entry.Content)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorReadImage), err)
	}
	defaultName := fmt.Sprintf("EcoPaste-%s.png", entry.CreatedAt.Local().Format("20060102-150405"))
	if _, err := h.saveFile(ctx, core.SaveOptions{Name: defaultName, MIME: "image/png", Data: data}); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf(i18n.T(i18n.ErrorSaveImage), err)
	}
	return nil
}

func (h *linuxHistory) SaveNote(ctx context.Context, id, value string) error {
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return err
	}
	value = strings.TrimSpace(value)
	var note *string
	if value != "" {
		value = presentation.TruncateRunes(value, presentation.NoteMaxChars)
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

func (h *linuxHistory) ToggleFavorite(ctx context.Context, id string) (bool, error) {
	return h.db.ToggleFavorite(ctx, id)
}

func (h *linuxHistory) TogglePinned(ctx context.Context, id string) (bool, error) {
	return h.db.TogglePinned(ctx, id)
}

func (h *linuxHistory) Delete(ctx context.Context, id string) error {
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
	if h.applyItemShortcut != nil {
		if err := h.applyItemShortcut(ctx, ""); err != nil {
			slog.Warn("reload item shortcuts after deleting item", "module", "desktopapp.hotkey", "error", err)
		}
	}
	if entry.Kind == database.KindImage {
		if err := h.images.Remove(entry.Content); err != nil {
			return fmt.Errorf(i18n.T(i18n.ErrorDeleteImage), err)
		}
	}
	h.signal()
	return nil
}

func (h *linuxHistory) SetShortcut(ctx context.Context, id, value string) (string, error) {
	saved, err := itemshortcut.Set(ctx, h.db, h.store, h.applyItemShortcut, id, value)
	if err != nil {
		return "", err
	}
	h.signal()
	return saved, nil
}

func (h *linuxHistory) Clear(ctx context.Context, all bool) error {
	if h.runtime != nil && h.runtime.service != nil {
		if _, err := h.runtime.service.Clear(ctx, all, all); err != nil {
			return err
		}
		if h.applyItemShortcut != nil {
			if err := h.applyItemShortcut(ctx, ""); err != nil {
				slog.Warn("reload item shortcuts after clearing history", "module", "desktopapp.hotkey", "error", err)
			}
		}
		h.signal()
		return nil
	}
	result, err := h.db.ClearHistory(ctx, all, all)
	if err != nil {
		return err
	}
	if h.applyItemShortcut != nil {
		if err := h.applyItemShortcut(ctx, ""); err != nil {
			slog.Warn("reload item shortcuts after clearing history", "module", "desktopapp.hotkey", "error", err)
		}
	}
	for _, file := range result.ImageFiles {
		if err := h.images.Remove(file); err != nil {
			return fmt.Errorf(i18n.T(i18n.ErrorDeleteImage), err)
		}
	}
	h.signal()
	return nil
}

func (h *linuxHistory) Groups(ctx context.Context) ([]presentation.GroupOption, error) {
	groups, err := h.db.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	options := make([]presentation.GroupOption, 0, len(groups))
	for _, group := range groups {
		options = append(options, presentation.GroupOption{ID: group.ID, Name: group.Name})
	}
	return options, nil
}

func (h *linuxHistory) CreateGroup(ctx context.Context, value string) (*presentation.GroupOption, error) {
	name, err := presentation.NormalizeGroupName(value)
	if err != nil {
		return nil, err
	}
	if err := h.ensureUniqueGroupName(ctx, name, ""); err != nil {
		return nil, err
	}
	group, err := h.db.CreateGroup(ctx, name)
	if err != nil {
		return nil, err
	}
	option := presentation.GroupOption{ID: group.ID, Name: group.Name}
	return &option, nil
}

func (h *linuxHistory) RenameGroup(ctx context.Context, id, value string) (bool, error) {
	group, err := h.db.FindGroup(ctx, id)
	if err != nil {
		return false, err
	}
	if group == nil {
		return false, i18n.Error(i18n.ErrorGroupMissing)
	}
	name, err := presentation.NormalizeGroupName(value)
	if err != nil {
		return false, err
	}
	if name == group.Name {
		return false, nil
	}
	if err := h.ensureUniqueGroupName(ctx, name, id); err != nil {
		return false, err
	}
	if err := h.db.RenameGroup(ctx, id, name); err != nil {
		return false, err
	}
	return true, nil
}

func (h *linuxHistory) DeleteGroup(ctx context.Context, id string) (bool, error) {
	group, err := h.db.FindGroup(ctx, id)
	if err != nil {
		return false, err
	}
	if group == nil {
		return false, i18n.Error(i18n.ErrorGroupMissing)
	}
	if err := h.db.DeleteGroup(ctx, id); err != nil {
		return false, err
	}
	return true, nil
}

func (h *linuxHistory) MoveToGroup(ctx context.Context, itemID, groupID string) error {
	var value *string
	if groupID != "" {
		group, err := h.db.FindGroup(ctx, groupID)
		if err != nil {
			return err
		}
		if group == nil {
			return i18n.Error(i18n.ErrorGroupMissing)
		}
		value = &groupID
	}
	if err := h.db.SetGroup(ctx, itemID, value); err != nil {
		return err
	}
	h.signal()
	return nil
}

func (h *linuxHistory) ensureUniqueGroupName(ctx context.Context, name, exceptID string) error {
	groups, err := h.db.ListGroups(ctx)
	if err != nil {
		return err
	}
	for _, group := range groups {
		if group.ID != exceptID && strings.EqualFold(group.Name, name) {
			return i18n.Error(i18n.ErrorGroupNameDuplicate)
		}
	}
	return nil
}

func (h *linuxHistory) findEntry(ctx context.Context, id string) (*database.Item, error) {
	entry, err := h.db.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if entry == nil {
		return nil, i18n.Error(i18n.HistoryItemMissing)
	}
	return entry, nil
}
