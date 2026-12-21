//go:build linux

package desktopapp

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/ayangweb/EcoPaste/internal/autostart"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/legacyimport"
	"github.com/ayangweb/EcoPaste/internal/logging"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

func newPlatformRunner() (*runner, error) {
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
	images := storage.NewImageStore(paths.Resources)
	appIcons := storage.NewAppIconStore(paths.Resources)
	history := newLinuxHistory(db, store, images, appIcons)
	currentPaths := paths
	slog.Info("application storage ready", "module", "desktopapp.startup")
	config := &desktopSettings{
		store:     store,
		onChanged: history.signal,
		dataDir: func() string {
			return currentPaths.Root
		},
		canRestoreDataDir: func() bool {
			return filepath.Clean(currentPaths.Root) != filepath.Clean(currentPaths.Bootstrap)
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
		theme:    string(snapshot.Appearance.Theme),
		language: string(snapshot.Appearance.Language),
		// Linux opens Settings directly until the tray and global shortcuts
		// exist; panel launch is a development entry that must not race the
		// Settings window for focus.
		startHidden: os.Getenv("ECOPASTE_SHOW_ON_LAUNCH") == "1",
		placer: newPanelPlacer(windowState, func() string {
			return string(store.Snapshot().Clipboard.Window.Position)
		}),
		closeFunc: func() error {
			err := db.Close()
			if logger != nil {
				if closeErr := logger.Close(); err == nil {
					err = closeErr
				}
			}
			return err
		},
	}
	current.onApp = func(app *core.Scope, navigate func(string), togglePanel func()) {
		sounds := newDesktopSounds(app, store, currentPaths.Resources)
		config.sounds = sounds
		loginItem := autostart.New(app)
		loginItem.SyncAsync(store)
		config.onAutoStart = loginItem.ApplySetting
		config.openDataDir = func() error { return openFolder(app, currentPaths.Root) }
		config.openLogs = func() error {
			return openFolderWithFailure(app, currentPaths.Logs, i18n.OpenLogsFailed)
		}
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
				applyAppLanguage(app, language)
			})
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
	}
	current.onPanel = func(app *core.Scope, panel *desktop.Window) {
		history.onHide = func() {
			app.Post(func() {
				if panel != nil && !current.model.Pinned.Get() && current.hidePanel != nil {
					current.hidePanel()
				}
			})
		}
	}
	return current, nil
}
