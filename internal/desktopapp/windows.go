//go:build windows

package desktopapp

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/autostart"
	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/logging"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sound"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

type windowsHistory struct {
	db          *database.DB
	store       *settings.Store
	images      *storage.ImageStore
	appIcons    *storage.AppIconStore
	fileIcons   *windowsFileIconCache
	runtime     *windowsClipboardRuntime
	changed     <-chan struct{}
	policy      *sourceapp.Policy
	excluded    func(string) bool
	pasteMu     sync.Mutex
	pasteTarget string
	drag        dragState
	onPaste     func(context.Context) error
	onHide      func()
	openURL     func(string) error
	openPath    func(string) error
	revealPath  func(string) error
	saveFile    func(context.Context, core.SaveOptions) (bool, error)
}

func newPlatformRunner() (*runner, error) {
	paths, err := storage.Default()
	if err != nil {
		return nil, err
	}
	pathBox := newWindowsPathBox(paths)
	store, err := settings.Open(filepath.Join(paths.Config, settings.FileName))
	if err != nil {
		return nil, err
	}
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		return nil, err
	}
	windowState, err := storage.OpenWindowState(paths.State)
	if err != nil {
		db.Close()
		return nil, err
	}
	policy := sourceapp.NewPolicy()
	initCtx := context.Background()
	if err := db.SeedSourceAppPermissions(initCtx, sourceapp.Defaults()); err != nil {
		db.Close()
		return nil, err
	}
	permissions, err := db.ListSourceAppPermissions(initCtx)
	if err != nil {
		db.Close()
		return nil, err
	}
	policy.Replace(permissions)
	images := storage.NewImageStore(paths.Resources)
	appIcons := storage.NewAppIconStore(paths.Resources)
	iconCache := newWindowsAppIconCache(appIcons)
	fileIcons := storage.NewFileIconStore(paths.Resources)
	fileIconCache := newWindowsFileIconCache(db, fileIcons)
	sourceApps := newWindowsSourceApps(db, policy, appIcons, iconCache)
	runtime := newWindowsClipboardRuntime(
		db, images, store, policy,
		windowsClipboardSource{icons: iconCache}, windowsClipboardWriter{}, 0, historyCleanupInterval,
		fileIconCache, appIcons, fileIcons,
	)
	history := &windowsHistory{
		db: db, store: store, images: images, appIcons: appIcons, fileIcons: fileIconCache, runtime: runtime,
		changed: runtime.changed, policy: policy, excluded: sourceApps.Excluded,
	}
	logger, logErr := logging.Open(paths.Logs)
	if logErr != nil {
		slog.Error("open log files", "module", "desktopapp.startup", "error", logErr)
	}
	slog.Info("application storage ready", "module", "desktopapp.startup")
	config := &desktopSettings{
		store: store,
		dataDir: func() string {
			if current := pathBox.Load(); current != nil {
				return current.Root
			}
			return ""
		},
		canRestoreDataDir: func() bool {
			current := pathBox.Load()
			return current != nil && filepath.Clean(current.Root) != filepath.Clean(current.Bootstrap)
		},
		listApps: func() []presentation.SettingsApp {
			apps, err := sourceApps.List(context.Background())
			if err != nil {
				slog.Error("list source apps", "module", "desktopapp.settings", "error", err)
				return nil
			}
			return apps
		},
		setAppMode: sourceApps.SetMode,
		copyDiagnostics: func() error {
			report := windowsDiagnostics(pathBox.Load(), store, db, time.Now())
			if report == "" {
				return i18n.Error(i18n.SettingsCopyFailed)
			}
			return history.copyText(report)
		},
	}
	snapshot := store.Snapshot()
	current := &runner{
		model: desktopui.Model{
			History:      history,
			Settings:     config,
			Version:      core.App().Version,
			AppIcon:      appIconPNG,
			ModifierHeld: windows.ControlHeld,
		},
		theme:           string(snapshot.Appearance.Theme),
		language:        string(snapshot.Appearance.Language),
		startHidden:     true,
		beforeShowPanel: history.rememberPasteTarget,
		placer: newPanelPlacer(windowState, func() string {
			return string(store.Snapshot().Clipboard.Window.Position)
		}),
		closeFunc: func() error {
			runtime.stop()
			err := db.Close()
			if logger != nil {
				if closeErr := logger.Close(); err == nil {
					err = closeErr
				}
			}
			return err
		},
	}
	focusHost := newWindowsPanelFocusHost()
	current.panelNoActivate = true
	current.beforePanelReveal = focusHost.beforeReveal
	current.onPanelShown = focusHost.shown
	current.onPanelReshown = focusHost.reshown
	current.beforePanelHide = focusHost.beforeHide
	current.afterPanelHide = focusHost.afterHide
	current.onApp = func(app *core.Scope, navigate func(string), togglePanel func()) {
		sounds := newWindowsSounds(app, store, pathBox.Load().Resources)
		config.sounds = sounds
		runtime.setSounds(sounds)
		loginItem := autostart.New(app)
		loginItem.SyncAsync(store)
		config.onAutoStart = loginItem.ApplySetting
		config.openDataDir = func() error { return openFolder(app, pathBox.Load().Root) }
		config.checkUpdates = func() (desktopui.UpdateCheck, error) {
			return checkWindowsUpdates(app)
		}
		config.openLogs = func() error {
			return openFolderWithFailure(app, pathBox.Load().Logs, i18n.OpenLogsFailed)
		}
		config.openLink = func(target string) error { return openExternalURL(app, target) }
		config.resizeSettings = func(scope *core.Scope, height float64) {
			resizeSettingsWindow(scope, height)
		}
		history.openURL = func(target string) error { return openExternalURL(app, target) }
		history.openPath = func(path string) error {
			return openFileWithFailure(app, path, i18n.ErrorOpenFile)
		}
		history.revealPath = func(path string) error {
			return revealFileWithFailure(app, path, i18n.NoticeRevealFailed)
		}
		history.saveFile = func(ctx context.Context, options core.SaveOptions) (bool, error) {
			return saveFileWithContext(ctx, app, options)
		}
		var desktopShell *shell
		config.onAppearance = func(theme, language string) {
			app.Post(func() {
				applyTheme(app, theme)
				resolved := i18n.ResolveLanguage(language, "")
				i18n.Publish(resolved)
				if desktopShell != nil {
					desktopShell.applyApplicationMenu(string(resolved))
					desktopShell.applyDockMenu(string(resolved))
				}
			})
		}
		desktopShell = newShell(app, snapshot, navigate, togglePanel)
		desktopShell.paused = runtime.watcher.Paused
		desktopShell.onTogglePause = func() { runtime.watcher.SetPaused(!runtime.watcher.Paused()) }
		desktopShell.onCheckUpdates = func() {
			checkWindowsUpdatesFromShell(app, func() {
				navigate(desktopui.PageSettings)
				if current.requestUpdate != nil {
					current.requestUpdate()
				}
			})
		}
		desktopShell.onRestart = func() { desktop.Restart(app) }
		desktopShell.wakeBlocked = func() bool {
			id, _ := windows.ForegroundApp()
			return policy.BlocksWake(id)
		}
		config.onTrayIcon = func(visible bool) {
			app.Post(func() { desktopShell.setTray(visible) })
		}
		config.onShortcuts = desktopShell.applyShortcuts
		config.onShortcutRecording = desktopShell.setShortcutsSuspended
		desktopShell.applyApplicationMenu(string(i18n.Current()))
		desktopShell.applyDockMenu(string(i18n.Current()))
		backup := &windowsBackup{
			app: app, paths: paths, pathBox: pathBox, store: store, db: db, runtime: runtime,
			policy: policy, images: images, appIcons: appIcons, iconCache: iconCache,
			fileIcons: fileIcons, fileIconCache: fileIconCache,
			sounds: sounds, windowState: windowState, logger: logger,
			syncAutostart: func(ctx context.Context) error {
				return loginItem.SyncStored(ctx, store)
			},
			applyRuntime: func(next settings.Settings) {
				config.onAppearance(string(next.Appearance.Theme), string(next.Appearance.Language))
				config.onTrayIcon(next.General.TrayIcon)
				if err := config.onShortcuts(next.Shortcuts, ""); err != nil {
					slog.Error("apply restored shortcuts", "module", "desktopapp.backup", "error", err)
				}
			},
		}
		config.backup = backup
		config.changeDataDir = backup.ChangeDataDir
		config.restoreDefaultDataDir = backup.RestoreDefaultDataDir
	}
	current.onPanel = func(app *core.Scope, panel *desktop.Window) {
		history.onHide = func() {
			app.Post(func() {
				if panel != nil && !current.model.Pinned.Get() && current.hidePanel != nil {
					current.hidePanel()
				}
			})
		}
		history.onPaste = func(ctx context.Context) error {
			return hideAndPaste(ctx, app, func() {
				if current.hidePanel != nil {
					current.hidePanel()
				}
			}, current.showPanel, func() {
				runtime.triggerSound(sound.Paste)
			})
		}
	}
	return current, nil
}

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
	entry, err := h.db.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if entry == nil {
		return i18n.Error(i18n.HistoryItemMissing)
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
	entry, err := h.db.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if entry == nil {
		return i18n.Error(i18n.HistoryItemMissing)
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

func (h *windowsHistory) setPasteTarget(id string) {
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
	entry, err := h.db.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if entry == nil {
		return i18n.Error(i18n.HistoryItemMissing)
	}
	value = strings.TrimSpace(value)
	var note *string
	if value != "" {
		if runes := []rune(value); len(runes) > windowsNoteMaxChars {
			value = string(runes[:windowsNoteMaxChars])
		}
		note = &value
	}
	if err := h.db.SetNote(ctx, id, note); err != nil {
		return err
	}
	if note != nil && h.store != nil && h.store.Snapshot().Clipboard.Content.AutoFavorite {
		return h.db.MarkFavorite(ctx, id)
	}
	return nil
}

const windowsNoteMaxChars = 256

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
	for _, item := range page.Items {
		items = append(items, h.item(ctx, item, cfg))
	}
	return presentation.HistoryPage{Items: items, Total: page.Total, HasMore: page.HasMore}, nil
}

func (h *windowsHistory) item(ctx context.Context, entry database.Item, cfg settings.Clipboard) presentation.HistoryItem {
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
	if entry.SourceAppIcon != nil && h.appIcons != nil && h.appIcons.Exists(*entry.SourceAppIcon) {
		row.SourceAppIcon = h.appIcons.Path(*entry.SourceAppIcon)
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
		display := historyDisplay(cfg)
		files := clipboard.DecodeFiles(entry.Content)
		row.Title = presentation.FileTitle(files, display.FileMaxCount)
		entries := presentation.DescribeFileEntries(files, entry.FileTypes, display.FileMaxCount)
		row.FileSummary = presentation.FileSummary(entries, len(files))
		row.Files = make([]presentation.HistoryFile, 0, len(entries))
		for _, fileEntry := range entries {
			row.Files = append(row.Files, historyFile(fileEntry, h.fileIconPath(ctx, fileEntry)))
		}
		if len(files) == 1 && len(entries) == 1 && entries[0].IsImage && entries[0].Exists {
			if width, height, ok := storage.ImagePixelSize(entries[0].Path); ok {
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

func (h *windowsHistory) fileIconPath(ctx context.Context, entry presentation.FileEntry) string {
	if h.fileIcons == nil {
		return ""
	}
	return h.fileIcons.Path(ctx, entry.Path, entry.IsDir)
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
		return presentation.HistoryPreview{}, fmt.Errorf("history item %q not found", id)
	}
	cfg := h.store.Snapshot().Clipboard
	redact := entry.IsSensitive && cfg.Sensitive.RedactsSecrets()
	preview := presentation.HistoryPreview{Enabled: true, Kind: string(entry.Kind)}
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
			list.Files = append(list.Files, historyFile(fileEntry, h.fileIconPath(ctx, fileEntry)))
		}
		if len(entries) < len(files) {
			list.Note = i18n.Tf(i18n.FilePreviewTruncated, len(entries), len(files))
		}
		preview.FileList = list
		if len(entries) == 1 && entries[0].IsImage && entries[0].Exists {
			if _, _, ok := storage.ImagePixelSize(entries[0].Path); ok {
				preview.ImagePath = entries[0].Path
			}
		}
	default:
		preview.Title = i18n.T(i18n.PreviewTitleText)
		preview.Meta = previewMeta(entry, "")
		preview.Text = entry.Content
		if entry.SubKind != nil && (*entry.SubKind == database.SubHTML || *entry.SubKind == database.SubRTF) {
			if entry.SearchText != nil {
				preview.Text = *entry.SearchText
			}
			if !redact {
				preview.RichFormat = string(*entry.SubKind)
				preview.RichText = entry.Content
			}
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
	parts := []string{label}
	if item.Size != nil && item.Kind != database.KindImage {
		parts = append(parts, presentation.FormatBytes(*item.Size))
	}
	if item.SourceAppName != nil && *item.SourceAppName != "" {
		parts = append(parts, *item.SourceAppName)
	}
	parts = append(parts, item.CreatedAt.Local().Format(time.DateTime))
	return strings.Join(parts, " · ")
}
