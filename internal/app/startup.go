package app

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/ayangweb/EcoPaste/internal/backup"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/legacyimport"
	"github.com/ayangweb/EcoPaste/internal/logging"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

// loadStorage resolves the data directory, takes the single-instance lock,
// opens logs and settings, and applies any staged backup import.
func loadStorage(app *core.Scope) (*storage.Paths, *settings.Store, *storage.WindowState, *logging.Logger, *instanceLock) {
	paths, err := storage.Default()
	if err != nil {
		slog.Error("resolve storage", "module", "app.startup", "error", err)
		return nil, nil, nil, nil, nil
	}
	lock, running, err := lockInstance(paths.State)
	var heldLock *instanceLock
	switch {
	case err != nil:
		slog.Error("lock instance", "module", "app.startup", "error", err)
	case running:
		if err := signalInstance(paths.State); err != nil {
			slog.Error("signal existing instance", "module", "app.startup", "error", err)
		}
		os.Exit(0)
	default:
		heldLock = lock
		app.Cleanup(func() { lock.Close() })
	}
	var logger *logging.Logger
	if logger, err = logging.Open(paths.Logs); err != nil {
		slog.Error("open log files", "module", "app.startup", "error", err)
	} else {
		app.Cleanup(func() { logger.Close() })
	}
	if result, applied, err := backup.ApplyPendingImport(context.Background(), paths); err != nil {
		slog.Error("apply pending backup import", "module", "app.startup", "error", err)
	} else if applied {
		slog.Info("imported backup", "module", "app.startup", "items", result.Items)
	}
	legacyimport.Prepare(context.Background(), paths)
	slog.Info("application storage ready", "module", "app.startup")

	var windowState *storage.WindowState
	if state, err := storage.OpenWindowState(paths.State); err != nil {
		slog.Error("open window state", "module", "app.startup", "error", err)
	} else {
		windowState = state
	}
	store, err := settings.Open(filepath.Join(paths.Config, settings.FileName))
	if err != nil {
		slog.Error("open settings", "module", "app.startup", "error", err)
		return paths, nil, windowState, logger, heldLock
	}
	return paths, store, windowState, logger, heldLock
}

func syncStoredSettings(app *core.Scope, store *settings.Store, autostart *autostartService) {
	snapshot := store.Snapshot()
	applyAppLanguage(app, string(snapshot.Appearance.Language))
	applyAppearance(app, snapshot.Appearance.Theme)
	autostart.syncAsync(store)
}

// applyAppLanguage resolves the stored language for EcoPaste's own text and
// keeps AppKit's locale consistent. Auto follows the user's languages, so the
// app-level override is cleared before Env reports a locale: while a locale is
// forced Env returns that override, which would otherwise keep auto on the
// previous explicit choice.
func applyAppLanguage(app *core.Scope, requested string) i18n.Language {
	app.SetLocale("")
	resolved := i18n.ResolveLanguage(requested, app.Env().Locale())
	i18n.Publish(resolved)
	if requested != "" && requested != string(i18n.LanguageAuto) {
		app.SetLocale(string(resolved))
	}
	return resolved
}
