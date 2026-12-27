//go:build linux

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

// linuxBackup connects the shared backup service to the Linux data root,
// clipboard runtime and settings callbacks.
type linuxBackup struct {
	app           *core.Scope
	pathBox       *dataPathBox
	store         *settings.Store
	db            *database.DB
	runtime       *linuxClipboardRuntime
	policy        *sourceapp.Policy
	images        *storage.ImageStore
	appIcons      *storage.AppIconStore
	iconCache     *linuxAppIconCache
	fileIcons     *storage.FileIconStore
	fileIconCache *linuxFileIconCache
	sounds        *desktopSounds
	windowState   *storage.WindowState
	logger        *logging.Logger
	notify        func()
	syncAutostart func(context.Context) error
	applyRuntime  func(settings.Settings)
	reloadHotKeys func() error
}

func (b *linuxBackup) service() *backupService {
	if b == nil {
		return nil
	}
	service := &backupService{
		app:         b.app,
		paths:       b.pathBox.Load,
		setPaths:    b.pathBox.Store,
		store:       b.store,
		db:          b.db,
		policy:      b.policy,
		images:      b.images,
		appIcons:    b.appIcons,
		sounds:      b.sounds,
		windowState: b.windowState,
		logger:      b.logger,
	}
	service.signal = b.notify
	service.syncAutostart = func(ctx context.Context) error {
		if b.syncAutostart != nil {
			return b.syncAutostart(ctx)
		}
		return nil
	}
	service.applyRuntime = func(next settings.Settings) {
		if b.applyRuntime != nil {
			b.applyRuntime(next)
		}
	}
	service.reloadHotKeys = b.reloadHotKeys
	if b.runtime == nil {
		return service
	}
	service.ready = true
	service.pauseCapture = func() func() {
		wasPaused := b.runtime.Paused()
		b.runtime.SetPaused(true)
		return func() { b.runtime.SetPaused(wasPaused) }
	}
	service.lockData = func() func() {
		b.runtime.dataMu.Lock()
		return b.runtime.dataMu.Unlock
	}
	service.clearCaches = func() {
		if b.iconCache != nil {
			b.iconCache.Clear()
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

func (b *linuxBackup) CanRestore() bool {
	service := b.service()
	if service == nil {
		return false
	}
	return service.CanRestore()
}

func (b *linuxBackup) ChangeDataDir(ctx context.Context, parent string) error {
	service := b.service()
	if service == nil {
		return i18n.Error(i18n.ErrorDataDirChange)
	}
	return service.ChangeDataDir(ctx, parent)
}

func (b *linuxBackup) RestoreDefaultDataDir(ctx context.Context) error {
	service := b.service()
	if service == nil {
		return i18n.Error(i18n.ErrorDataDirRestore)
	}
	return service.RestoreDefaultDataDir(ctx)
}

func (b *linuxBackup) Inspect(path string) (string, error) {
	service := b.service()
	if service == nil {
		return "", i18n.Error(i18n.ErrorBackupUnavailable)
	}
	return service.Inspect(path)
}

func (b *linuxBackup) Export(ctx context.Context, mode, password string) (presentation.BackupExportResult, error) {
	service := b.service()
	if service == nil {
		return presentation.BackupExportResult{}, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	return service.Export(ctx, mode, password)
}

func (b *linuxBackup) Import(ctx context.Context, path, password, action string) (presentation.BackupImportResult, error) {
	service := b.service()
	if service == nil {
		return presentation.BackupImportResult{}, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	return service.Import(ctx, path, password, action)
}
