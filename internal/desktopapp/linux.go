//go:build linux

package desktopapp

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/ayangweb/EcoPaste/internal/autostart"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/legacyimport"
	"github.com/ayangweb/EcoPaste/internal/logging"
	"github.com/ayangweb/EcoPaste/internal/native/linux"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sound"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/jezek/xgb/xproto"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

func newPlatformRunner() (*runner, error) {
	// Ubuntu 26.04's glycin 2.1.5 aborts with a GLib thread-guard panic when
	// NSGo decodes image rows through it; NSGo's Go decoders handle PNG, JPEG,
	// GIF and WebP and the official NSGO_GLYCIN=0 switch selects them.
	if os.Getenv("NSGO_GLYCIN") == "" {
		_ = os.Setenv("NSGO_GLYCIN", "0")
	}
	paths, err := storage.Default()
	if err != nil {
		return nil, err
	}
	logger, logErr := logging.Open(paths.Logs)
	if logErr != nil {
		slog.Error("open log files", "module", "desktopapp.startup", "error", logErr)
	}
	closeLogger := func() {
		if logger != nil {
			_ = logger.Close()
		}
	}
	applyStartupPendingImport(context.Background(), paths)
	legacyimport.Prepare(context.Background(), paths)
	store, err := settings.Open(filepath.Join(paths.Config, settings.FileName))
	if err != nil {
		closeLogger()
		return nil, err
	}
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		closeLogger()
		return nil, err
	}
	windowState, err := storage.OpenWindowState(paths.State)
	if err != nil {
		db.Close()
		closeLogger()
		return nil, err
	}
	policy := sourceapp.NewPolicy()
	initCtx := context.Background()
	if err := db.SeedSourceAppPermissions(initCtx, sourceapp.Defaults()); err != nil {
		db.Close()
		closeLogger()
		return nil, err
	}
	permissions, err := db.ListSourceAppPermissions(initCtx)
	if err != nil {
		db.Close()
		closeLogger()
		return nil, err
	}
	policy.Replace(permissions)
	images := storage.NewImageStore(paths.Resources)
	appIcons := storage.NewAppIconStore(paths.Resources)
	fileIcons := storage.NewFileIconStore(paths.Resources)
	iconResolver := newLinuxIconResolver()
	appIconCache := newLinuxAppIconCache(appIcons, iconResolver)
	fileIconCache := newLinuxFileIconCache(db, fileIcons, iconResolver)
	history := newLinuxHistory(db, store, images, appIcons, fileIconCache)
	sourceApps := newLinuxSourceApps(db, policy, appIcons, appIconCache, iconResolver)
	history.policy = policy
	history.excluded = sourceApps.Excluded
	pathBox := newDataPathBox(paths)
	var runtime *linuxClipboardRuntime
	var desktopShell *shell
	var mainScope *core.Scope
	slog.Info("application storage ready", "module", "desktopapp.startup")
	config := &desktopSettings{
		store:     store,
		onChanged: history.signal,
		dataDir: func() string {
			return pathBox.Load().Root
		},
		canRestoreDataDir: func() bool {
			active := pathBox.Load()
			return filepath.Clean(active.Root) != filepath.Clean(active.Bootstrap)
		},
		copyDiagnostics: func() error {
			report := linuxDiagnostics(pathBox.Load(), store, db, time.Now())
			if report == "" {
				return i18n.Error(i18n.SettingsCopyFailed)
			}
			return history.CopyText(context.Background(), report)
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
	}
	snapshot := store.Snapshot()
	current := &runner{
		model: desktopui.Model{
			History:  history,
			Settings: config,
			Version:  core.App().Version,
			AppIcon:  appIconPNG,
		},
		theme:    string(snapshot.Appearance.Theme),
		language: string(snapshot.Appearance.Language),
		// Like Windows, the app starts in the tray; the panel and settings open
		// from the tray menu, global shortcuts or the development env switches.
		startHidden: true,
		placer: newPanelPlacer(windowState, func() string {
			return string(store.Snapshot().Clipboard.Window.Position)
		}),
		closeFunc: func() error {
			if runtime != nil {
				runtime.stop()
			}
			err := db.Close()
			if logger != nil {
				if closeErr := logger.Close(); err == nil {
					err = closeErr
				}
			}
			return err
		},
	}
	current.panelFocusTracking = true
	current.preparePanelActivation = func() {
		token := current.panelActivationToken
		current.panelActivationToken = ""
		if token == "" {
			return
		}
		linux.PrepareToplevelActivation(i18n.T(i18n.PanelHistoryLabel), token)
	}
	{
		var focusWatchSeq uint64
		current.panelFocusWatch = func(app *core.Scope, active *core.Signal[bool]) {
			focusWatchSeq++
			seq := focusWatchSeq
			title := i18n.T(i18n.PanelHistoryLabel)
			active.Set(false)
			var poll func()
			poll = func() {
				if seq != focusWatchSeq || current.model.PanelVisible == nil || !current.model.PanelVisible.Get() {
					return
				}
				linux.QueryToplevelActive(title, func(focused bool) {
					app.Post(func() {
						if seq != focusWatchSeq || current.model.PanelVisible == nil || !current.model.PanelVisible.Get() {
							return
						}
						active.Set(focused)
						app.AfterFunc(50*time.Millisecond, poll)
					})
				})
			}
			app.AfterFunc(20*time.Millisecond, poll)
		}
	}
	current.onMainScope = func(scope *core.Scope) {
		mainScope = scope
		if desktopShell != nil {
			desktopShell.setMenuScope(scope)
			desktopShell.applyApplicationMenu(string(i18n.Current()))
		}
	}
	current.onApp = func(app *core.Scope, navigate func(string), togglePanel func()) {
		sounds := newDesktopSounds(app, store, pathBox.Load().Resources)
		config.sounds = sounds
		display := detectLinuxDisplay(app.Env().DisplayServer(), os.Getenv)
		slog.Info("Linux display backend", "module", "desktopapp.startup", "display", string(display))
		var selection *linux.SelectionWatcher
		var waylandClipboard *linux.WaylandClipboard
		startClipboard := !display.nativeX11()
		if display.nativeX11() {
			watcher, selectionErr := linux.NewSelectionWatcher(context.Background())
			if selectionErr != nil {
				slog.Error("start X11 clipboard watcher", "module", "desktopapp.clipboard", "error", selectionErr)
			} else {
				selection = watcher
				startClipboard = true
			}
		} else {
			watcher, watcherErr := linux.NewWaylandClipboard(context.Background())
			if watcherErr != nil {
				slog.Error("start Wayland clipboard watcher", "module", "desktopapp.clipboard", "error", watcherErr)
				fallback, fallbackErr := linux.NewSelectionWatcher(context.Background())
				if fallbackErr != nil {
					slog.Info("start Xwayland clipboard fallback", "module", "desktopapp.clipboard", "error", fallbackErr)
				} else {
					selection = fallback
					slog.Info("using Xwayland clipboard bridge", "module", "desktopapp.clipboard")
				}
			} else {
				waylandClipboard = watcher
			}
		}
		if startClipboard {
			runtime = newLinuxClipboardRuntime(context.Background(), app, db, images, appIcons, fileIcons, store, policy, display, selection, waylandClipboard, appIconCache, fileIconCache, history.signal)
			runtime.setSounds(sounds)
			history.runtime = runtime
		}
		history.onPaste = func(ctx context.Context) error {
			if !display.nativeX11() {
				// Wayland has no desktop-wide key injection; the item is already
				// on the clipboard, so close like a copy and let the user paste.
				if runtime != nil {
					runtime.triggerSound(sound.Copy)
				}
				if history.onHide != nil {
					history.onHide()
				}
				return nil
			}
			panelVisible := current.model.PanelVisible != nil && current.model.PanelVisible.Get()
			return pasteIntoForeground(ctx, app, func() func(bool) {
				if isItemShortcutPaste(ctx) && !panelVisible {
					return nil
				}
				return preparePanelPaste(
					current.model.Pinned.Get(),
					func() {
						if current.hidePanel != nil {
							current.hidePanel()
						}
					},
					func() {
						if current.showPanel != nil {
							current.showPanel()
						}
					},
					nil,
					nil,
				)
			}, func() {
				if runtime != nil {
					runtime.triggerSound(sound.Paste)
				}
			})
		}
		loginItem := autostart.New(app)
		loginItem.SyncAsync(store)
		config.onAutoStart = loginItem.ApplySetting
		settingsResize := newSettingsWindowResizer()
		// Wayland compositors place toplevels themselves and ignore move
		// requests, so growing Settings must fit below its current top edge.
		settingsResize.fixedPosition = !display.nativeX11()
		config.resizeSettings = settingsResize.resize
		history.frontmostApp = func() string { return desktop.FrontmostApp(app).ID }
		current.beforeShowPanel = history.rememberPasteTarget
		config.openDataDir = func() error { return openFolder(app, pathBox.Load().Root) }
		config.openLogs = func() error {
			return openFolderWithFailure(app, pathBox.Load().Logs, i18n.OpenLogsFailed)
		}
		config.checkUpdates = func() { checkLinuxUpdates(app) }
		config.openLink = func(target string) error { return openExternalURL(app, target) }
		// run.go already applied the startup appearance before this callback
		// exists; tracking the applied values avoids resetting NSGo's locale when
		// only one side of the appearance changes.
		appliedTheme, appliedLanguage := current.theme, current.language
		config.onAppearance = func(theme, language string) {
			app.Post(func() {
				if theme != appliedTheme {
					appliedTheme = theme
					applyTheme(app, theme)
				}
				if language == appliedLanguage {
					return
				}
				appliedLanguage = language
				previous := i18n.Current()
				resolved := applyAppLanguage(app, language)
				if desktopShell != nil && resolved != previous {
					desktopShell.applyApplicationMenu(string(resolved))
					desktopShell.applyDockMenu(string(resolved))
				}
			})
		}
		desktopShell = newShell(app, snapshot, navigate, togglePanel)
		desktopShell.togglePanelActivated = func(token string) {
			current.panelActivationToken = token
			togglePanel()
		}
		if mainScope != nil {
			desktopShell.setMenuScope(mainScope)
		}
		if runtime != nil {
			desktopShell.paused = runtime.Paused
			desktopShell.onTogglePause = func() { runtime.SetPaused(!runtime.Paused()) }
		}
		desktopShell.wakeBlocked = func() bool {
			return policy.BlocksWake(desktop.FrontmostApp(app).ID)
		}
		desktopShell.panelVisible = func() bool {
			return current.model.PanelVisible != nil && current.model.PanelVisible.Get()
		}
		config.onTrayIcon = func(visible bool) {
			app.Post(func() { desktopShell.setTray(visible) })
		}
		config.onShortcuts = desktopShell.applyShortcuts
		config.onShortcutRecording = desktopShell.setShortcutsSuspended
		config.itemShortcuts = func(ctx context.Context) ([]database.ItemShortcut, error) {
			return db.ItemShortcuts(ctx)
		}
		history.applyItemShortcut = desktopShell.applyItemShortcut
		history.suspendShortcuts = desktopShell.setShortcutsSuspended
		desktopShell.beforeItemPaste = history.rememberPasteTarget
		desktopShell.setItemSource(func(ctx context.Context) ([]database.ItemShortcut, error) {
			return db.ItemShortcuts(ctx)
		}, history.Paste)
		if runtime != nil {
			runtime.setOnCleanup(func() { app.Post(desktopShell.reloadHotKeys) })
		}
		desktopShell.onCheckUpdates = func() { checkLinuxUpdates(app) }
		desktopShell.applyApplicationMenu(string(i18n.Current()))
		desktopShell.applyDockMenu(string(i18n.Current()))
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
		backup := &linuxBackup{
			app: app, pathBox: pathBox, store: store, db: db, runtime: runtime,
			policy: policy, images: images, appIcons: appIcons, iconCache: appIconCache,
			fileIcons: fileIcons, fileIconCache: fileIconCache,
			sounds: sounds, windowState: windowState, logger: logger,
			notify: history.signal,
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
			reloadHotKeys: func() error {
				return config.onShortcuts(store.Snapshot().Shortcuts, "")
			},
		}
		config.backup = backup
		config.changeDataDir = backup.ChangeDataDir
		config.restoreDefaultDataDir = backup.RestoreDefaultDataDir
	}
	// The panel is a managed window so it can take the keyboard for search and
	// navigation; hide it from the taskbar and pager each time it maps. NSGo
	// reports the XID after the first map, and the window manager drops the
	// EWMH state when the panel is withdrawn, so reapply it after every show.
	var panelWindow xproto.Window
	skipPanelTaskbar := func(app *core.Scope, window xproto.Window) {
		if window == 0 || !linuxNativeX11(app) {
			return
		}
		go func() {
			if err := linux.SkipTaskbar(window); err != nil {
				slog.Warn("skip clipboard panel in taskbar", "module", "desktopapp.panel", "error", err)
			}
		}()
	}
	current.onPanel = func(app *core.Scope, panel *desktop.Window) {
		history.onHide = func() {
			app.Post(func() {
				if panel != nil && !current.model.Pinned.Get() && current.hidePanel != nil {
					current.hidePanel()
				}
			})
		}
		if panel == nil {
			return
		}
		if scope := panel.Scope(); scope != nil {
			scope.Effect(func() {
				handle, ok := desktop.NativeWindow(scope)
				if !ok || handle.Kind != desktop.NativeHandleX11 || handle.Handle == 0 {
					return
				}
				panelWindow = xproto.Window(handle.Handle)
				skipPanelTaskbar(scope, panelWindow)
			})
		}
	}
	reapplyPanelTaskbar := func(app *core.Scope) {
		if panelWindow == 0 {
			return
		}
		window := panelWindow
		go func() {
			time.Sleep(150 * time.Millisecond)
			skipPanelTaskbar(app, window)
		}()
	}
	current.onPanelShown = func(app *core.Scope, _ *desktop.Window, _ *core.Signal[bool]) {
		reapplyPanelTaskbar(app)
	}
	current.onPanelReshown = func(app *core.Scope, _ *desktop.Window, _ *core.Signal[bool]) {
		reapplyPanelTaskbar(app)
	}
	return current, nil
}
