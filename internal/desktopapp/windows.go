//go:build windows

package desktopapp

import (
	"context"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/autostart"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/itemshortcut"
	"github.com/ayangweb/EcoPaste/internal/legacyimport"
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
	db                *database.DB
	store             *settings.Store
	images            *storage.ImageStore
	appIcons          *storage.AppIconStore
	fileIcons         *windowsFileIconCache
	runtime           *windowsClipboardRuntime
	changed           <-chan struct{}
	policy            *sourceapp.Policy
	excluded          func(string) bool
	pasteMu           sync.Mutex
	pasteTarget       string
	drag              dragState
	imageSizesOnce    sync.Once
	imageSizes        *fileImageSizeCache
	onPaste           func(context.Context) error
	onHide            func()
	openURL           func(string) error
	openPath          func(string) error
	revealPath        func(string) error
	saveFile          func(context.Context, core.SaveOptions) (bool, error)
	applyItemShortcut itemshortcut.Registrar
	suspendShortcuts  func(bool)
}

func (h *windowsHistory) SetShortcutsSuspended(suspended bool) {
	if h.suspendShortcuts != nil {
		h.suspendShortcuts(suspended)
	}
}

func newPlatformRunner() (*runner, error) {
	startupArgs := parseWindowsStartupArgs(windows.LaunchArguments())
	if pid := startupArgs.waitPID(); pid != 0 {
		windows.WaitForProcessExit(pid, windowsProcessWaitTimeout)
	}
	paths, err := storage.Default()
	if err != nil {
		return nil, err
	}
	pathBox := newWindowsPathBox(paths)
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
	startup := newWindowsStartup(store, core.App().ID, nativeWindowsAdminBackend{})
	exitAfterSetup, showSettings := startup.Prepare(context.Background(), startupArgs)
	if exitAfterSetup {
		closeLogger()
		return &runner{skipRun: true}, nil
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
	slog.Info("application storage ready", "module", "desktopapp.startup")
	config := &desktopSettings{
		winVActive: windows.WinVActive,
		store:      store,
		onChanged:  runtime.signal,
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
		setAppMode:  sourceApps.SetMode,
		adminStatus: startup.Status,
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
			History:  history,
			Settings: config,
			Version:  core.App().Version,
			AppIcon:  appIconPNG,
		},
		theme:                string(snapshot.Appearance.Theme),
		language:             string(snapshot.Appearance.Language),
		startHidden:          true,
		showSettingsOnLaunch: showSettings,
		beforeShowPanel:      history.rememberPasteTarget,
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
		sounds := newDesktopSounds(app, store, pathBox.Load().Resources)
		config.sounds = sounds
		runtime.setSounds(sounds)
		loginItem := autostart.New(app)
		startup.Attach(app.Context(), loginItem, func() { app.Post(app.Quit) })
		startup.SyncAsync(store)
		config.onAutoStart = startup.ApplyAutoStart
		config.onRunAsAdmin = startup.ApplyRunAsAdmin
		config.openDataDir = func() error { return openFolder(app, pathBox.Load().Root) }
		config.checkUpdates = func() { checkWindowsUpdates(app) }
		config.openLogs = func() error {
			return openFolderWithFailure(app, pathBox.Load().Logs, i18n.OpenLogsFailed)
		}
		config.openLink = func(target string) error { return openExternalURL(app, target) }
		settingsResize := newSettingsWindowResizer()
		config.resizeSettings = settingsResize.resize
		history.openURL = func(target string) error { return openExternalURL(app, target) }
		history.openPath = func(path string) error {
			return openFileWithFailure(app, path, i18n.ErrorOpenFile)
		}
		history.revealPath = func(path string) error {
			return revealFileWithFailure(app, path, i18n.NoticeRevealFailedWindows)
		}
		history.saveFile = func(ctx context.Context, options core.SaveOptions) (bool, error) {
			return saveFileWithContext(ctx, app, options)
		}
		var desktopShell *shell
		// run.go already applied the startup appearance before this callback
		// exists; tracking the applied values avoids resetting NSGo's locale or
		// rebuilding native menus when only one side of the appearance changes.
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
		desktopShell.paused = runtime.watcher.Paused
		desktopShell.onTogglePause = func() { runtime.watcher.SetPaused(!runtime.watcher.Paused()) }
		desktopShell.onCheckUpdates = func() { checkWindowsUpdates(app) }
		desktopShell.onRestart = func() { desktop.Restart(app) }
		desktopShell.wakeBlocked = func() bool {
			id, _ := windows.ForegroundApp()
			return policy.BlocksWake(id)
		}
		desktopShell.panelVisible = func() bool {
			return current.model.PanelVisible != nil && current.model.PanelVisible.Get()
		}
		config.onTrayIcon = func(visible bool) {
			app.Post(func() { desktopShell.setTray(visible) })
		}
		desktopShell.bindWinV(windows.SetWinV)
		config.itemShortcuts = func(ctx context.Context) ([]database.ItemShortcut, error) {
			return db.ItemShortcuts(ctx)
		}
		config.onShortcuts = func(bindings settings.Shortcuts, changed string) error {
			err := desktopShell.applyShortcuts(bindings, changed)
			focusHost.setGlobalShortcuts(desktopShell.shortcuts)
			return err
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
		focusHost.setGlobalShortcuts(desktopShell.shortcuts)
		config.onShortcutRecording = desktopShell.setShortcutsSuspended
		desktopShell.applyApplicationMenu(string(i18n.Current()))
		desktopShell.applyDockMenu(string(i18n.Current()))
		backup := &windowsBackup{
			app: app, paths: paths, pathBox: pathBox, store: store, db: db, runtime: runtime,
			policy: policy, images: images, appIcons: appIcons, iconCache: iconCache,
			fileIcons: fileIcons, fileIconCache: fileIconCache,
			sounds: sounds, windowState: windowState, logger: logger,
			syncAutostart: func(ctx context.Context) error {
				return startup.SyncStored(ctx, store)
			},
			applyRuntime: func(next settings.Settings) {
				config.onAppearance(string(next.Appearance.Theme), string(next.Appearance.Language))
				config.onTrayIcon(next.General.TrayIcon)
			},
			applyShortcuts: config.restoreShortcuts,
			reloadHotKeys:  config.restoreShortcuts,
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
					focusHost.releaseForPaste,
					func() {
						focusHost.resumeAfterPaste(app, panel, current.model.PanelActive)
					},
				)
			}, func() {
				runtime.triggerSound(sound.Paste)
			})
		}
	}
	return current, nil
}

func (s *shell) bindWinV(set func(bool, func()) error) {
	post := func() {
		s.app.Post(func() {
			if s.shortcuts.WinV {
				s.togglePanelShortcut()
			}
		})
	}
	s.setWinV = func(enabled bool) error {
		if err := set(enabled, post); err != nil {
			slog.Error("apply Win+V shortcut", "module", "desktopapp.hotkey", "error", err)
			return i18n.Error(i18n.ShortcutWinV)
		}
		return nil
	}
	if err := s.setWinV(s.shortcuts.WinV); err != nil {
		s.shortcuts.WinV = false
		if notifyErr := s.app.ShowNotification(core.Notification{
			ID:    "shortcut-win-v",
			Title: "EcoPaste",
			Body:  err.Error(),
		}, nil); notifyErr != nil {
			slog.Warn("show shortcut warning", "module", "desktopapp.hotkey", "error", notifyErr)
		}
	}
	s.app.Cleanup(func() { _ = s.setWinV(false) })
}
