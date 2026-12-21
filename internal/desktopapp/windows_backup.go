//go:build windows

package desktopapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/backup"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/logging"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

// windowsBackup connects the shared backup package to the Windows data root,
// clipboard runtime and settings callbacks.
type windowsBackup struct {
	app           *core.Scope
	paths         *storage.Paths
	pathBox       *windowsPathBox
	store         *settings.Store
	db            *database.DB
	runtime       *windowsClipboardRuntime
	policy        *sourceapp.Policy
	images        *storage.ImageStore
	appIcons      *storage.AppIconStore
	iconCache     *windowsAppIconCache
	fileIcons     *storage.FileIconStore
	fileIconCache *windowsFileIconCache
	sounds        *desktopSounds
	windowState   *storage.WindowState
	logger        *logging.Logger
	syncAutostart func(context.Context) error
	applyRuntime  func(settings.Settings)
	mu            sync.Mutex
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

// CanRestore reports whether the active root is custom rather than the
// default bootstrap directory.
func (b *windowsBackup) CanRestore() bool {
	paths := b.currentPaths()
	if paths == nil {
		return false
	}
	return filepath.Clean(paths.Root) != filepath.Clean(paths.Bootstrap)
}

// ChangeDataDir moves the live data root into parent/EcoPasteData/<mode> and
// rebases every live consumer without restarting the process.
func (b *windowsBackup) ChangeDataDir(ctx context.Context, parent string) error {
	if b == nil || b.paths == nil || b.db == nil || b.store == nil || b.runtime == nil {
		return i18n.Error(i18n.ErrorDataDirChange)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	previous := b.store.Snapshot().Clipboard.Sounds
	wasPaused := b.runtime.watcher.Paused()
	b.runtime.watcher.SetPaused(true)
	defer b.runtime.watcher.SetPaused(wasPaused)
	b.runtime.dataMu.Lock()
	defer b.runtime.dataMu.Unlock()
	_, err := storage.ChangeRoot(ctx, storage.Mode(), b.paths, parent, b.db.Snapshot,
		func(ctx context.Context, paths *storage.Paths) error {
			return b.reloadPaths(ctx, paths, previous)
		})
	return err
}

// RestoreDefaultDataDir moves the live data back to the default directory,
// keeping the previous default contents as a timestamped backup.
func (b *windowsBackup) RestoreDefaultDataDir(ctx context.Context) error {
	if b == nil || b.paths == nil || b.db == nil || b.store == nil || b.runtime == nil {
		return i18n.Error(i18n.ErrorDataDirRestore)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	previous := b.store.Snapshot().Clipboard.Sounds
	wasPaused := b.runtime.watcher.Paused()
	b.runtime.watcher.SetPaused(true)
	defer b.runtime.watcher.SetPaused(wasPaused)
	b.runtime.dataMu.Lock()
	defer b.runtime.dataMu.Unlock()
	_, err := storage.RestoreDefaultRoot(ctx, storage.Mode(), b.paths, b.db.Snapshot,
		func(ctx context.Context, paths *storage.Paths) error {
			return b.reloadPaths(ctx, paths, previous)
		})
	return err
}

func (b *windowsBackup) Inspect(path string) (string, error) {
	if b == nil {
		return "", i18n.Error(i18n.ErrorBackupUnavailable)
	}
	mode, err := backup.Inspect(path)
	if err != nil {
		return "", err
	}
	return string(mode), nil
}

func (b *windowsBackup) Export(ctx context.Context, mode, password string) (presentation.BackupExportResult, error) {
	var out presentation.BackupExportResult
	if b == nil || b.app == nil || b.db == nil || b.store == nil || b.runtime == nil {
		return out, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.paths == nil {
		return out, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	switch backup.Mode(mode) {
	case backup.ModePlain:
	case backup.ModeEncrypted:
		if password == "" {
			return out, i18n.Error(i18n.BackupPasswordMissing)
		}
	default:
		return out, fmt.Errorf(i18n.T(i18n.BackupUnknownMode), mode)
	}
	dir, err := os.MkdirTemp("", "ecopaste-backup-export-")
	if err != nil {
		return out, fmt.Errorf("%s: %w", i18n.T(i18n.BackupCreateTemp), err)
	}
	defer os.RemoveAll(dir)
	target := filepath.Join(dir, "EcoPaste."+backup.Extension)

	b.runtime.dataMu.Lock()
	exported, err := backup.Export(ctx, backup.Source{
		Database:   b.db,
		Resources:  b.paths.Resources,
		Settings:   filepath.Join(b.paths.Config, settings.FileName),
		AppName:    "EcoPaste",
		AppVersion: core.App().Version,
	}, target, backup.ExportOptions{Mode: backup.Mode(mode), Password: password})
	b.runtime.dataMu.Unlock()
	if err != nil {
		return out, err
	}
	savedPath, saved, err := b.saveExport(ctx, exported.Path)
	if err != nil || !saved {
		return out, err
	}
	slog.Info("exported backup", "module", "desktopapp.backup", "items", exported.Items, "bytes", exported.TotalBytes)
	return presentation.BackupExportResult{
		Saved:      true,
		Path:       savedPath,
		Items:      exported.Items,
		TotalBytes: exported.TotalBytes,
	}, nil
}

type backupSaveOutcome struct {
	saved bool
	path  string
	err   error
}

func (b *windowsBackup) saveExport(ctx context.Context, source string) (string, bool, error) {
	name := "EcoPaste-" + time.Now().Format("2006-01-02") + "." + backup.Extension
	done := make(chan backupSaveOutcome, 1)
	b.app.Post(func() {
		b.app.SaveFile(core.SaveOptions{Name: name, Path: source}, func(saved bool, path string, err error) {
			done <- backupSaveOutcome{saved: saved, path: path, err: err}
		})
	})
	select {
	case <-ctx.Done():
		return "", false, ctx.Err()
	case outcome := <-done:
		return outcome.path, outcome.saved, outcome.err
	}
}

func (b *windowsBackup) Import(ctx context.Context, path, password, action string) (presentation.BackupImportResult, error) {
	if b == nil || b.db == nil || b.store == nil || b.runtime == nil {
		return presentation.BackupImportResult{}, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	switch action {
	case presentation.BackupImportMerge:
		return b.merge(ctx, path, password)
	case presentation.BackupImportOverwrite:
		return b.overwrite(ctx, path, password)
	default:
		return presentation.BackupImportResult{}, fmt.Errorf(i18n.T(i18n.BackupUnknownMode), action)
	}
}

func (b *windowsBackup) merge(ctx context.Context, path, password string) (out presentation.BackupImportResult, err error) {
	out.Action = presentation.BackupImportMerge
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.paths == nil {
		return out, i18n.Error(i18n.ErrorBackupUnavailable)
	}

	b.runtime.dataMu.Lock()
	merged, err := backup.Merge(ctx, path, password, b.db, b.paths.Resources)
	if err != nil {
		b.runtime.dataMu.Unlock()
		return out, err
	}
	out.Items, out.Skipped, out.Resources = merged.Items, merged.Skipped, int64(merged.Resources)
	if b.policy != nil && b.db != nil {
		permissions, perr := b.db.ListSourceAppPermissions(ctx)
		if perr != nil {
			b.runtime.dataMu.Unlock()
			return out, fmt.Errorf("reload source app permissions: %w", perr)
		}
		b.policy.Replace(permissions)
	}
	if b.iconCache != nil {
		b.iconCache.files.Clear()
	}
	if b.fileIconCache != nil {
		b.fileIconCache.Clear()
	}
	var next settings.Settings
	var settingsErr error
	if b.store != nil && len(merged.Settings) > 0 {
		previous := b.store.Snapshot().Clipboard.Sounds
		next, settingsErr = b.store.Update(merged.Settings)
		if settingsErr == nil {
			b.reloadSounds(ctx, previous)
		}
	}
	b.runtime.dataMu.Unlock()

	if settingsErr != nil {
		slog.Error("apply imported settings", "module", "desktopapp.backup", "error", settingsErr)
		out.SettingsError = settingsErr.Error()
		b.runtime.signal()
		return out, nil
	}
	if len(merged.Settings) > 0 {
		out.AutostartError = b.applyReloadedSettings(ctx, next)
	}
	b.runtime.signal()
	return out, nil
}

func (b *windowsBackup) overwrite(ctx context.Context, path, password string) (out presentation.BackupImportResult, err error) {
	out.Action = presentation.BackupImportOverwrite
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.paths == nil {
		return out, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	if err := os.MkdirAll(b.paths.State, 0o755); err != nil {
		return out, fmt.Errorf("prepare backup state directory: %w", err)
	}
	if _, err := backup.StageImport(ctx, path, password, b.paths.State); err != nil {
		return out, err
	}
	previous := b.store.Snapshot().Clipboard.Sounds
	wasPaused := b.runtime.watcher.Paused()
	b.runtime.watcher.SetPaused(true)
	defer b.runtime.watcher.SetPaused(wasPaused)
	b.runtime.dataMu.Lock()
	defer b.runtime.dataMu.Unlock()

	if err := b.db.Close(); err != nil {
		// Nothing was applied yet; discard the staged import so a later launch
		// does not silently replace the user's data after this failure.
		pending := filepath.Join(b.paths.State, storage.PendingBackupDir)
		if cleanupErr := os.RemoveAll(pending); cleanupErr != nil {
			return out, fmt.Errorf("close clipboard database: %w (discard staged backup import: %v)", err, cleanupErr)
		}
		return out, fmt.Errorf("close clipboard database: %w", err)
	}
	imported, applied, applyErr := backup.ApplyPendingImport(ctx, b.paths)
	if applyErr == nil && applied {
		if reloadErr := b.reloadData(ctx, previous); reloadErr != nil {
			return out, fmt.Errorf("reload after backup import: %w", reloadErr)
		}
		out.Items = imported.Items
		out.AutostartError = b.applyReloadedSettings(ctx, b.store.Snapshot())
		b.runtime.signal()
		return out, nil
	}
	if reopenErr := b.db.Reopen(filepath.Join(b.paths.DB, "clipboard.db")); reopenErr != nil {
		if applyErr != nil {
			return out, fmt.Errorf("%w (reopen clipboard database: %v)", applyErr, reopenErr)
		}
		return out, fmt.Errorf("reopen clipboard database: %w", reopenErr)
	}
	if applyErr != nil {
		return out, applyErr
	}
	return out, errors.New("no staged backup import")
}

func (b *windowsBackup) reloadData(ctx context.Context, previous settings.Sounds) error {
	return b.reloadPaths(ctx, b.paths, previous)
}

// reloadPaths rebases every live consumer onto paths. The caller serializes
// data writes with runtime.dataMu and backup operations with b.mu.
func (b *windowsBackup) reloadPaths(ctx context.Context, paths *storage.Paths, previous settings.Sounds) error {
	if paths == nil {
		return errors.New("missing data paths")
	}
	if err := b.db.Reopen(filepath.Join(paths.DB, "clipboard.db")); err != nil {
		return fmt.Errorf("reopen clipboard database: %w", err)
	}
	if b.images != nil {
		b.images.Rebase(paths.Resources)
	}
	if b.appIcons != nil {
		b.appIcons.Rebase(paths.Resources)
	}
	if b.fileIcons != nil {
		b.fileIcons.Rebase(paths.Resources)
	}
	if b.iconCache != nil {
		b.iconCache.files.Clear()
	}
	if b.fileIconCache != nil {
		b.fileIconCache.Clear()
	}
	if err := b.store.Rebase(filepath.Join(paths.Config, settings.FileName)); err != nil {
		return err
	}
	if b.windowState != nil {
		if err := b.windowState.Rebase(paths.State); err != nil {
			return err
		}
	}
	if b.logger != nil {
		if err := b.logger.Rebase(paths.Logs); err != nil {
			return err
		}
	}
	if b.policy != nil {
		permissions, err := b.db.ListSourceAppPermissions(ctx)
		if err != nil {
			return fmt.Errorf("reload source app permissions: %w", err)
		}
		b.policy.Replace(permissions)
	}
	if b.sounds != nil {
		b.sounds.Rebase(ctx, paths.Resources, previous)
	}
	b.paths = paths
	b.pathBox.Store(paths)
	if b.runtime != nil {
		b.runtime.signal()
	}
	return nil
}

func (b *windowsBackup) reloadSounds(ctx context.Context, previous settings.Sounds) {
	if b.sounds != nil {
		b.sounds.Reload(ctx, previous)
	}
}

func (b *windowsBackup) applyReloadedSettings(ctx context.Context, next settings.Settings) string {
	var autostartErr string
	if b.syncAutostart != nil {
		if err := b.syncAutostart(ctx); err != nil {
			autostartErr = err.Error()
		}
	}
	if b.applyRuntime != nil {
		b.applyRuntime(next)
	}
	return autostartErr
}
