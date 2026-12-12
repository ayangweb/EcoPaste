package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/keystroke"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

type historyModel struct {
	permissions  *permissionManager
	runtime      *clipboardRuntime
	store        *settings.Store
	openSettings func(string)
}

var (
	inputTrusted = macos.AccessibilityGranted
	postPaste    = keystroke.SendPaste
	frontmostApp = macos.FrontmostApp
)

func newHistoryModel(runtime *clipboardRuntime, store *settings.Store) *historyModel {
	return &historyModel{
		runtime: runtime, store: store,
	}
}

// snapshot returns the published settings, falling back to defaults when the
// store failed to open.
func (m *historyModel) snapshot() settings.Settings {
	if m.store == nil {
		return settings.Default()
	}
	return m.store.Snapshot()
}

// clipboardConfig returns the published clipboard settings, falling back to
// the defaults when settings failed to open.
func (m *historyModel) clipboardConfig() settings.Clipboard {
	return m.snapshot().Clipboard
}

// item loads one history item, reporting a user-facing error when it is gone.
func (m *historyModel) item(ctx context.Context, id string) (*database.Item, error) {
	item, err := m.runtime.db.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, i18n.Error(i18n.HistoryItemMissing)
	}
	return item, nil
}

func (m *historyModel) List(ctx context.Context, q presentation.HistoryQuery) (presentation.HistoryPage, error) {
	cfg := m.clipboardConfig()
	var groupID *string
	if q.GroupID != "" {
		groupID = &q.GroupID
	}
	favoriteOnly := q.FavoriteOnly
	var favorite *bool
	if favoriteOnly {
		favorite = &favoriteOnly
	}
	page, err := m.runtime.db.Page(ctx, database.Query{
		Keyword:  q.Keyword,
		Filter:   q.Filter,
		Favorite: favorite,
		GroupID:  groupID,
		Sort:     database.Sort(cfg.Content.Sort),
		Limit:    q.Limit,
		Offset:   q.Offset,
	})
	if err != nil {
		return presentation.HistoryPage{}, err
	}
	items := make([]presentation.HistoryItem, 0, len(page.Items))
	for _, item := range page.Items {
		if err := ctx.Err(); err != nil {
			return presentation.HistoryPage{}, err
		}
		row := m.historyItem(ctx, item, cfg)
		row.CanDelete, row.DeleteConfirm = deletePolicy(item, cfg.Content)
		items = append(items, row)
	}
	return presentation.HistoryPage{Items: items, Total: page.Total, HasMore: page.HasMore}, nil
}

// deletePolicy protects favorites and pinned items; other rows follow the
// single delete-confirmation preference.
func deletePolicy(item database.Item, content settings.Content) (bool, bool) {
	if item.IsPinned || item.IsFavorite {
		return false, false
	}
	return true, content.ConfirmDelete
}

func (m *historyModel) Copy(ctx context.Context, id string) (bool, error) {
	return m.copyItem(ctx, id, false)
}

func (m *historyModel) CopyPlain(ctx context.Context, id string) (bool, error) {
	return m.copyItem(ctx, id, true)
}

func (m *historyModel) copyItem(ctx context.Context, id string, forcePlain bool) (bool, error) {
	item, err := m.item(ctx, id)
	if err != nil {
		return false, err
	}
	cfg := m.clipboardConfig()
	plain := forcePlain || item.Kind == database.KindText && cfg.Content.CopyPlain
	if err := m.write(ctx, item, plain); err != nil {
		return false, err
	}
	return cfg.Content.CopyThenHideWindow, nil
}

func (m *historyModel) Updates() <-chan struct{} { return m.runtime.changed }

func (m *historyModel) PanelOptions() presentation.HistoryPanelOptions {
	cfg := m.clipboardConfig()
	mode := cfg.Content.AutoPaste
	return presentation.HistoryPanelOptions{
		Behavior: presentation.PanelBehavior{
			SingleClick: mode == settings.AutoPasteSingleClickCopy || mode == settings.AutoPasteSingleClickPaste,
			DoubleClick: mode == settings.AutoPasteDoubleClickCopy || mode == settings.AutoPasteDoubleClickPaste,
			Paste:       mode == settings.AutoPasteSingleClickPaste || mode == settings.AutoPasteDoubleClickPaste,
			ClearOnHide: cfg.Search.ClearOnHide,
		},
		Display: displayOf(cfg),
	}
}

func displayOf(cfg settings.Clipboard) presentation.PanelDisplay {
	textLines, imageHeight, fileCount := cfg.Display.Density.Metrics()
	return presentation.PanelDisplay{
		TextMaxLines:   int(textLines),
		ImageMaxHeight: int(imageHeight),
		FileMaxCount:   int(fileCount),
		ShowOriginal:   cfg.Content.ShowOriginalPreview,
	}
}

// OpenBehavior resolves whether the panel restores the collection and content
// category selected when it was last closed.
func (m *historyModel) OpenBehavior() presentation.HistoryOpenBehavior {
	window := m.clipboardConfig().Window
	if !window.RestoreSelection {
		return presentation.HistoryOpenBehavior{ScrollTop: window.ScrollToTopOnOpen}
	}
	return presentation.HistoryOpenBehavior{
		ScrollTop: window.ScrollToTopOnOpen,
		Filter:    "preserve",
		GroupID:   "preserve",
	}
}

func (m *historyModel) OpenSettings(tab string) {
	if m.openSettings != nil {
		m.openSettings(tab)
	}
}

func (m *historyModel) Activate(ctx context.Context, id string) (bool, bool, error) {
	return m.activateItem(ctx, id, true)
}

func (m *historyModel) ActivateSingleClick(ctx context.Context, id string) (bool, bool, error) {
	return m.activateByMode(ctx, id, settings.AutoPasteSingleClickPaste, settings.AutoPasteSingleClickCopy)
}

func (m *historyModel) ActivateDoubleClick(ctx context.Context, id string) (bool, bool, error) {
	return m.activateByMode(ctx, id, settings.AutoPasteDoubleClickPaste, settings.AutoPasteDoubleClickCopy)
}

func (m *historyModel) activateByMode(ctx context.Context, id string, pasteMode, copyMode settings.AutoPaste) (bool, bool, error) {
	mode := m.clipboardConfig().Content.AutoPaste
	switch mode {
	case pasteMode:
		return m.activateItem(ctx, id, true)
	case copyMode:
		return m.activateItem(ctx, id, false)
	}
	return false, false, nil
}

func (m *historyModel) activateItem(ctx context.Context, id string, paste bool) (bool, bool, error) {
	item, err := m.item(ctx, id)
	if err != nil {
		return false, false, err
	}
	cfg := m.clipboardConfig()
	if paste && !inputTrusted() {
		return false, false, keystroke.ErrPermission
	}
	plain := false
	if item.Kind == database.KindText {
		if paste {
			plain = m.pastePlainText()
		} else {
			plain = cfg.Content.CopyPlain
		}
	}
	if err := m.write(ctx, item, plain); err != nil {
		return false, false, err
	}
	return paste, paste || cfg.Content.CopyThenHideWindow, nil
}

// pastePlainText reports whether the application receiving this paste is
// configured to receive plain text only. The panel is nonactivating, so the
// frontmost application is still the paste target.
func (m *historyModel) pastePlainText() bool {
	if m.runtime == nil || m.runtime.sourceApps == nil {
		return false
	}
	return m.runtime.sourceApps.PastePlain(frontmostApp().BundleID)
}

func (m *historyModel) SendPaste() error {
	if !inputTrusted() {
		return keystroke.ErrPermission
	}
	return postPaste()
}

// Drag builds the pasteboard representation a row offers when it is
// dragged out of the panel.
func (m *historyModel) Drag(ctx context.Context, id string) (presentation.DragPayload, error) {
	item, err := m.item(ctx, id)
	if err != nil {
		return presentation.DragPayload{}, err
	}
	payload, err := m.runtime.service.BuildWrite(item, false)
	if err != nil {
		return presentation.DragPayload{}, err
	}
	return presentation.DragPayload{
		Text:      payload.Text,
		HTML:      payload.HTML,
		RTF:       payload.RTF,
		ImageData: payload.PNG,
		Files:     payload.Files,
	}, nil
}

func (m *historyModel) NeedsAccessibility(err error) bool {
	return errors.Is(err, keystroke.ErrPermission)
}

func (m *historyModel) ToggleFavorite(ctx context.Context, id string) (bool, error) {
	return m.runtime.db.ToggleFavorite(ctx, id)
}

func (m *historyModel) TogglePinned(ctx context.Context, id string) (bool, error) {
	return m.runtime.db.TogglePinned(ctx, id)
}

func (m *historyModel) Delete(ctx context.Context, id string) error {
	item, err := m.runtime.db.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if item == nil {
		return nil
	}
	if item.IsPinned {
		return i18n.Error(i18n.ErrorDeletePinned)
	}
	if item.IsFavorite {
		return i18n.Error(i18n.ErrorDeleteFavorite)
	}
	if err := m.runtime.db.Delete(ctx, id); err != nil {
		return err
	}
	if item.Kind == database.KindImage {
		if err := m.runtime.images.Remove(item.Content); err != nil {
			return fmt.Errorf(i18n.T(i18n.ErrorDeleteImage), err)
		}
	}
	return nil
}

// ClearHistory asks which protected rows to keep and removes the rest.
func (m *historyModel) ClearHistory(ctx context.Context) error {
	choice := macos.ConfirmClearHistory()
	if choice == macos.ClearHistoryCancel || m.runtime == nil {
		return nil
	}
	all := choice == macos.ClearHistoryAll
	return m.runtime.clearHistory(ctx, all)
}

func (m *historyModel) write(ctx context.Context, item *database.Item, plain bool) error {
	return m.runtime.service.WriteItem(ctx, item, plain)
}

func shouldRefreshHistory(sort settings.Sort, deduplicated bool) bool {
	if !deduplicated {
		return true
	}
	return sort == settings.SortUpdatedAt || sort == settings.SortUseCount
}
