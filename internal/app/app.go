package app

import (
	"context"
	"log/slog"
	"os"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/itemshortcut"
	"github.com/ayangweb/EcoPaste/internal/menu"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/ui"
	"github.com/ayangweb/EcoPaste/internal/update"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const panelHotKey = "alt+c"

// Run opens EcoPaste's panel, tray icon and global shortcut. The app
// keeps running without windows until the user quits it.
func (application *Application) Run(app *core.Scope) {
	if err := developmentIdentityError(core.App()); err != nil {
		slog.Error("invalid application identity", "module", "app", "error", err)
		os.Exit(1)
	}
	i18n.Bind(app)
	application.nativeCleanup = []func(){macos.CloseNotices}
	desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)
	activation := instanceRequests(app)
	var history ui.HistoryModel
	var runtime *clipboardRuntime
	permissions := newPermissionManager(app, func() {
		if runtime != nil {
			runtime.Signal()
		}
	})
	stopPermissions := macos.ObservePermissions(permissions.Refresh)
	application.nativeCleanup = append(application.nativeCleanup, stopPermissions)
	app.OnQuit(func(context.Context) { permissions.Close() })
	var openSettings func()
	var hotKeys *hotKeySet
	var tray *desktop.Tray
	var wiring *settingsWiring
	applyApplicationMenu := func() {
		desktop.SetApplicationMenu(app, menu.Application(string(i18n.Current()), func() {
			if openSettings != nil {
				openSettings()
			}
		}, func() { update.CheckNow(app) }))
	}
	paths, store, windowState, logger, heldLock := loadStorage(app)
	hotKeys = newHotKeySet(app, store)
	autostart := newAutostart(app)
	if store != nil {
		syncStoredSettings(app, store, autostart)
		wiring = &settingsWiring{
			app:                  app,
			permissions:          permissions,
			store:                store,
			logger:               logger,
			hotKeys:              hotKeys,
			autostart:            autostart,
			runtime:              func() *clipboardRuntime { return runtime },
			tray:                 func() *desktop.Tray { return tray },
			applyApplicationMenu: applyApplicationMenu,
		}
		openSettings = wiring.open
		hotKeys.openSettings = openSettings
		var startErr error
		runtime, startErr = startClipboard(app, paths, store)
		if startErr != nil {
			slog.Error("start clipboard service", "module", "app", "error", startErr)
		} else {
			runtime.windowState = windowState
			runtime.logger = logger
			runtime.instanceLock = heldLock
			wiring.sourceAppsChanged = runtime.apps.changed
			stopRunningApps := macos.ObserveRunningApps(runtime.apps.signalChanged)
			application.nativeCleanup = append(application.nativeCleanup, stopRunningApps)
			history = newHistoryModel(runtime, store)
			if model, ok := history.(*historyModel); ok {
				model.openSettings = wiring.openTab
				model.permissions = permissions
			}
		}
	}
	applyApplicationMenu()
	var sourceApps *sourceapp.Policy
	if runtime != nil {
		sourceApps = runtime.sourceApps
	}
	panelHost := newPanelHost(app, store, sourceApps, windowState, history)
	hotKeys.togglePanel = panelHost.Toggle
	if runtime != nil {
		runtime.setOnPrune(func() { app.Post(hotKeys.reloadAsync) })
		runtime.setOnDataReloaded(func() { app.Post(hotKeys.reloadAsync) })
		if model, ok := history.(*historyModel); ok {
			model.applyItemShortcut = func(_ context.Context, id string) error {
				if id == "" {
					return hotKeys.reload()
				}
				return hotKeys.reloadChanged(itemshortcut.BindingID(id))
			}
			model.suspendShortcuts = hotKeys.suspend
			hotKeys.setItemSource(runtime.db, func(id string) {
				panelHost.pasteItemShortcut(model, id)
			})
		}
	}

	showPanel := panelHost.Show

	tray = newAppTray(app, panelHost.Window(), runtime, store, showPanel, openSettings, hotKeys)

	if wiring != nil {
		wiring.reloadHotkeys = hotKeys.reload
	}
	hotKeys.reloadAsync()
	if os.Getenv("ECOPASTE_SHOW_SETTINGS") == "1" && openSettings != nil {
		openSettings()
	}

	if os.Getenv("ECOPASTE_SHOW_ON_LAUNCH") == "1" {
		showPanel()
	}

	desktop.OnReopen(app, func() {
		if openSettings != nil {
			openSettings()
		}
	})
	desktop.OnOpenFiles(app, func(paths []string) {
		if path, ok := firstBackupPath(paths); ok {
			runBackupImport(app, runtime, path, store, hotKeys.reload, autostart)
		}
	})
	ctx := app.Context()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-activation:
				if openSettings != nil {
					app.Post(openSettings)
				}
			}
		}
	}()
}
