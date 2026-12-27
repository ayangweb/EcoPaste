//go:build windows

package desktopapp

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/logging"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

// windowsBackup connects the shared backup service to the Windows data root,
// clipboard runtime and settings callbacks.
type windowsBackup struct {
	app            *core.Scope
	paths          *storage.Paths
	pathBox        *windowsPathBox
	store          *settings.Store
	db             *database.DB
	runtime        *windowsClipboardRuntime
	policy         *sourceapp.Policy
	images         *storage.ImageStore
	appIcons       *storage.AppIconStore
	iconCache      *windowsAppIconCache
	fileIcons      *storage.FileIconStore
	fileIconCache  *windowsFileIconCache
	sounds         *desktopSounds
	windowState    *storage.WindowState
	logger         *logging.Logger
	syncAutostart  func(context.Context) error
	applyRuntime   func(settings.Settings)
	applyShortcuts func() error
	reloadHotKeys  func() error
}

func (b *windowsBackup) currentPaths() *storage.Paths {
	if b == nil {
		return nil
	}
	if paths := b.pathBox.Load(); paths != nil {
		return paths
	}
	return b.paths
}

func (b *windowsBackup) service() *backupService {
	if b == nil {
		return nil
	}
	service := &backupService{
		app:   b.app,
		paths: b.currentPaths,
		setPaths: func(paths *storage.Paths) {
			b.paths = paths
			if b.pathBox != nil {
				b.pathBox.Store(paths)
			}
		},
		store:       b.store,
		db:          b.db,
		policy:      b.policy,
		images:      b.images,
		appIcons:    b.appIcons,
		sounds:      b.sounds,
		windowState: b.windowState,
		logger:      b.logger,
		syncAutostart: func(ctx context.Context) error {
			if b.syncAutostart != nil {
				return b.syncAutostart(ctx)
			}
			return nil
		},
		applyRuntime: func(next settings.Settings) {
			if b.applyRuntime != nil {
				b.applyRuntime(next)
			}
		},
		applyShortcuts: func() error {
			if b.applyShortcuts != nil {
				return b.applyShortcuts()
			}
			return nil
		},
		reloadHotKeys: b.reloadHotKeys,
	}
	if b.runtime == nil {
		return service
	}
	service.ready = true
	service.pauseCapture = func() func() {
		wasPaused := b.runtime.watcher.Paused()
		b.runtime.watcher.SetPaused(true)
		return func() { b.runtime.watcher.SetPaused(wasPaused) }
	}
	service.lockData = func() func() {
		b.runtime.dataMu.Lock()
		return b.runtime.dataMu.Unlock
	}
	service.signal = func() {
		select {
		case b.runtime.changed <- struct{}{}:
		default:
		}
	}
	service.clearCaches = func() {
		if b.iconCache != nil {
			b.iconCache.files.Clear()
		}
		if b.fileIconCache != nil {
			b.fileIconCache.Clear()
		}
	}
	if b.fileIcons != nil {
		service.rebaseExtra = func(paths *storage.Paths) {
			b.fileIcons.Rebase(paths.Resources)
		}
	}
	return service
}

// CanRestore reports whether the active root is custom rather than the
// default bootstrap directory.
func (b *windowsBackup) CanRestore() bool {
	return b.service().CanRestore()
}

func (b *windowsBackup) ChangeDataDir(ctx context.Context, parent string) error {
	service := b.service()
	if service == nil {
		return i18n.Error(i18n.ErrorDataDirChange)
	}
	return service.ChangeDataDir(ctx, parent)
}

func (b *windowsBackup) RestoreDefaultDataDir(ctx context.Context) error {
	service := b.service()
	if service == nil {
		return i18n.Error(i18n.ErrorDataDirRestore)
	}
	return service.RestoreDefaultDataDir(ctx)
}

func (b *windowsBackup) Inspect(path string) (string, error) {
	service := b.service()
	if service == nil {
		return "", i18n.Error(i18n.ErrorBackupUnavailable)
	}
	return service.Inspect(path)
}

func (b *windowsBackup) Export(ctx context.Context, mode, password string) (presentation.BackupExportResult, error) {
	service := b.service()
	if service == nil {
		return presentation.BackupExportResult{}, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	return service.Export(ctx, mode, password)
}

func (b *windowsBackup) Import(ctx context.Context, path, password, action string) (presentation.BackupImportResult, error) {
	service := b.service()
	if service == nil {
		return presentation.BackupImportResult{}, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	return service.Import(ctx, path, password, action)
}
