package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/itemshortcut"
	"github.com/ayangweb/EcoPaste/internal/keystroke"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

// dragFileLifetime is how long a staged drag file survives. It only has to
// outlive the drop that copies it, so leftovers from earlier sessions can go.
const dragFileLifetime = time.Hour

type historyModel struct {
	permissions       *permissionManager
	runtime           *clipboardRuntime
	store             *settings.Store
	openSettings      func(string)
	applyItemShortcut itemshortcut.Registrar
	suspendShortcuts  func(bool)
	panelPinned       atomic.Bool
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
	if err := m.write(ctx, item, forcePlain); err != nil {
		return false, err
	}
	m.runtime.sounds.trigger(copySound)
	return cfg.Content.CopyThenHideWindow, nil
}

func (m *historyModel) Updates() <-chan struct{} { return m.runtime.changed }

func (m *historyModel) PanelOptions() presentation.HistoryPanelOptions {
	snapshot := m.snapshot()
	cfg := snapshot.Clipboard
	mode := cfg.Content.AutoPaste
	return presentation.HistoryPanelOptions{
		Behavior: presentation.PanelBehavior{
			SingleClick: mode == settings.AutoPasteSingleClickCopy || mode == settings.AutoPasteSingleClickPaste,
			DoubleClick: mode == settings.AutoPasteDoubleClickCopy || mode == settings.AutoPasteDoubleClickPaste,
			Paste:       mode == settings.AutoPasteSingleClickPaste || mode == settings.AutoPasteDoubleClickPaste,
		},
		Display:   displayOf(cfg),
		Shortcuts: presentation.PanelShortcutsFromSettings(snapshot.Shortcuts),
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

// OpenBehavior resolves whether the panel restores the collection, content
// category, group and search selected when it was last closed. Clearing
// filters starts a fresh view, so it returns to the top of the list as well.
func (m *historyModel) OpenBehavior() presentation.HistoryOpenBehavior {
	window := m.clipboardConfig().Window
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
	if item.Kind == database.KindText && paste {
		plain = m.pastePlainText()
	}
	if err := m.write(ctx, item, plain); err != nil {
		return false, false, err
	}
	if !paste {
		m.runtime.sounds.trigger(copySound)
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

// SuspendShortcuts releases global shortcuts while the panel's item shortcut
// recorder is capturing keys.
func (m *historyModel) SuspendShortcuts(suspend bool) {
	if m.suspendShortcuts != nil {
		m.suspendShortcuts(suspend)
	}
}

// PanelPinnedChanged records whether the open panel is pinned, so a global
// item shortcut can keep a pinned panel visible while pasting.
func (m *historyModel) PanelPinnedChanged(pinned bool) {
	m.panelPinned.Store(pinned)
}

// PasteShortcut writes item id to the clipboard for a global item shortcut.
// The caller injects the paste after closing or suspending the panel.
func (m *historyModel) PasteShortcut(ctx context.Context, id string) error {
	if _, _, err := m.activateItem(ctx, id, true); err != nil {
		return err
	}
	return nil
}

// SetShortcut validates and persists one item's global shortcut, rebinding
// the platform and rolling back when registration fails.
func (m *historyModel) SetShortcut(ctx context.Context, id, value string) (string, error) {
	canonical, err := itemshortcut.Set(ctx, m.runtime.db, m.store, m.applyItemShortcut, id, value)
	if err != nil {
		return "", err
	}
	m.runtime.Signal()
	return canonical, nil
}

func (m *historyModel) reconcileItemShortcuts(ctx context.Context) {
	if m.applyItemShortcut == nil {
		return
	}
	if err := m.applyItemShortcut(ctx, ""); err != nil {
		slog.Error("reload item shortcuts", "module", "app.hotkey", "error", err)
	}
}

func (m *historyModel) SendPaste() error {
	if !inputTrusted() {
		return keystroke.ErrPermission
	}
	if err := postPaste(); err != nil {
		return err
	}
	if m.runtime != nil {
		m.runtime.sounds.trigger(pasteSound)
	}
	return nil
}

// Drag builds the pasteboard representation a row offers when it is
// dragged out of the panel.
func (m *historyModel) Drag(ctx context.Context, id string) (presentation.DragPayload, error) {
	item, err := m.item(ctx, id)
	if err != nil {
		return presentation.DragPayload{}, err
	}
	write, err := m.runtime.service.BuildWrite(item, false)
	if err != nil {
		return presentation.DragPayload{}, err
	}
	payload := presentation.DragPayload{
		Text:      write.Text,
		HTML:      write.HTML,
		RTF:       write.RTF,
		ImageData: write.PNG,
		Files:     existingFiles(write.Files),
	}
	if item.Kind == database.KindText {
		payload.URL = linkURL(write.Text)
	}
	if len(write.PNG) > 0 {
		payload.ImageFile = m.stageDragImage(write.PNG)
	}
	return payload, nil
}

// stageDragImage writes the image to a staged file so the drag also carries a
// file URL. Targets that resolve drops as files see a real .png; failure only
// costs that representation, so the image bytes stay available.
func (m *historyModel) stageDragImage(png []byte) string {
	if m.runtime == nil || m.runtime.drag == nil {
		return ""
	}
	now := time.Now()
	if _, err := m.runtime.drag.RemoveStale(now, dragFileLifetime); err != nil {
		slog.Warn("clean staged drag files", "module", "app.history", "error", err)
	}
	name := fmt.Sprintf("%s %s.png", i18n.T(i18n.KindImage), now.Format("2006-01-02 15.04.05"))
	path, err := m.runtime.drag.Write(name, png)
	if err != nil {
		slog.Warn("stage drag image", "module", "app.history", "error", err)
		return ""
	}
	return path
}

// existingFiles keeps the paths a drop target can actually read. A missing
// path makes Finder abort the part of the transfer it belongs to, so dropping
// the rest of the row is better than failing the whole drag.
func existingFiles(files []string) []string {
	if len(files) == 0 {
		return nil
	}
	existing := make([]string, 0, len(files))
	for _, file := range files {
		if file == "" {
			continue
		}
		if _, err := os.Stat(file); err != nil {
			continue
		}
		existing = append(existing, file)
	}
	return existing
}

// linkURL reports the address a text item stands for, so browsers and chat
// apps create a link instead of a text run. Only a bare http(s) address
// qualifies: a sentence that happens to contain one stays text.
func linkURL(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsAny(text, " \t\r\n") {
		return ""
	}
	parsed, err := url.Parse(text)
	if err != nil || parsed.Host == "" {
		return ""
	}
	switch parsed.Scheme {
	case "http", "https":
		return text
	}
	return ""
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
	m.reconcileItemShortcuts(ctx)
	return nil
}

// ClearHistory asks which protected rows to keep and removes the rest.
func (m *historyModel) ClearHistory(ctx context.Context) error {
	choice := macos.ConfirmClearHistory()
	if choice == macos.ClearHistoryCancel || m.runtime == nil {
		return nil
	}
	all := choice == macos.ClearHistoryAll
	if err := m.runtime.clearHistory(ctx, all); err != nil {
		return err
	}
	m.reconcileItemShortcuts(ctx)
	return nil
}

func (m *historyModel) write(ctx context.Context, item *database.Item, plain bool) error {
	updated, err := m.runtime.service.WriteItem(ctx, item, plain)
	if err != nil {
		return err
	}
	if updated && m.clipboardConfig().Content.Sort.RefreshesOnReuse() {
		m.runtime.Signal()
	}
	return nil
}

func shouldRefreshHistory(sort settings.Sort, deduplicated bool) bool {
	if !deduplicated {
		return true
	}
	return sort.RefreshesOnReuse()
}
