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
	"github.com/ayangweb/EcoPaste/internal/itemshortcut"
	"github.com/ayangweb/EcoPaste/internal/logging"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

// backupService connects the shared backup package to a platform's data root,
// clipboard runtime and settings callbacks.
type backupService struct {
	app            *core.Scope
	paths          func() *storage.Paths
	setPaths       func(*storage.Paths)
	store          *settings.Store
	db             *database.DB
	policy         *sourceapp.Policy
	images         *storage.ImageStore
	appIcons       *storage.AppIconStore
	sounds         *desktopSounds
	windowState    *storage.WindowState
	logger         *logging.Logger
	ready          bool
	pauseCapture   func() func()
	lockData       func() func()
	signal         func()
	clearCaches    func()
	rebaseExtra    func(*storage.Paths)
	syncAutostart  func(context.Context) error
	applyRuntime   func(settings.Settings)
	applyShortcuts func() error
	reloadHotKeys  func() error
	mu             sync.Mutex
}

func (s *backupService) currentPaths() *storage.Paths {
	if s == nil || s.paths == nil {
		return nil
	}
	return s.paths()
}

// CanRestore reports whether the active root is custom rather than the
// default bootstrap directory.
func (s *backupService) CanRestore() bool {
	paths := s.currentPaths()
	if paths == nil {
		return false
	}
	return filepath.Clean(paths.Root) != filepath.Clean(paths.Bootstrap)
}

func (s *backupService) pauseForDataChange() func() {
	if s.pauseCapture == nil {
		return func() {}
	}
	return s.pauseCapture()
}

func (s *backupService) lockDataWrites() func() {
	if s.lockData == nil {
		return func() {}
	}
	return s.lockData()
}

func (s *backupService) notify() {
	if s.signal != nil {
		s.signal()
	}
}

// ChangeDataDir moves the live data root into parent/EcoPasteData/<mode> and
// rebases every live consumer without restarting the process.
func (s *backupService) ChangeDataDir(ctx context.Context, parent string) error {
	if s == nil || !s.ready || s.db == nil || s.store == nil {
		return i18n.Error(i18n.ErrorDataDirChange)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	paths := s.currentPaths()
	if paths == nil {
		return i18n.Error(i18n.ErrorDataDirChange)
	}
	resume := s.pauseForDataChange()
	defer resume()
	unlock := s.lockDataWrites()
	defer unlock()
	_, err := storage.ChangeRoot(ctx, storage.Mode(), paths, parent, s.db.Snapshot,
		func(ctx context.Context, next *storage.Paths) error {
			return s.reloadPaths(ctx, next)
		})
	if err == nil {
		s.reloadShortcutsBestEffort("change data directory")
	}
	return err
}

// RestoreDefaultDataDir moves the live data back to the default directory,
// keeping the previous default contents as a timestamped backup.
func (s *backupService) RestoreDefaultDataDir(ctx context.Context) error {
	if s == nil || !s.ready || s.db == nil || s.store == nil {
		return i18n.Error(i18n.ErrorDataDirRestore)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	paths := s.currentPaths()
	if paths == nil {
		return i18n.Error(i18n.ErrorDataDirRestore)
	}
	resume := s.pauseForDataChange()
	defer resume()
	unlock := s.lockDataWrites()
	defer unlock()
	_, err := storage.RestoreDefaultRoot(ctx, storage.Mode(), paths, s.db.Snapshot,
		func(ctx context.Context, next *storage.Paths) error {
			return s.reloadPaths(ctx, next)
		})
	if err == nil {
		s.reloadShortcutsBestEffort("restore default data directory")
	}
	return err
}

func (s *backupService) Inspect(path string) (string, error) {
	if s == nil || !s.ready {
		return "", i18n.Error(i18n.ErrorBackupUnavailable)
	}
	mode, err := backup.Inspect(path)
	if err != nil {
		return "", err
	}
	return string(mode), nil
}

func (s *backupService) Export(ctx context.Context, mode, password string) (presentation.BackupExportResult, error) {
	var out presentation.BackupExportResult
	if s == nil || !s.ready || s.app == nil || s.db == nil || s.store == nil {
		return out, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	paths := s.currentPaths()
	if paths == nil {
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

	unlock := s.lockDataWrites()
	exported, err := backup.Export(ctx, backup.Source{
		Database:   s.db,
		Resources:  paths.Resources,
		Settings:   filepath.Join(paths.Config, settings.FileName),
		AppName:    "EcoPaste",
		AppVersion: core.App().Version,
	}, target, backup.ExportOptions{Mode: backup.Mode(mode), Password: password})
	unlock()
	if err != nil {
		return out, err
	}
	savedPath, saved, err := s.saveExport(ctx, exported.Path)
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

func (s *backupService) saveExport(ctx context.Context, source string) (string, bool, error) {
	name := "EcoPaste-" + time.Now().Format("2006-01-02") + "." + backup.Extension
	done := make(chan backupSaveOutcome, 1)
	s.app.Post(func() {
		s.app.SaveFile(core.SaveOptions{Name: name, Path: source}, func(saved bool, path string, err error) {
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

func (s *backupService) Import(ctx context.Context, path, password, action string) (presentation.BackupImportResult, error) {
	if s == nil || !s.ready || s.db == nil || s.store == nil {
		return presentation.BackupImportResult{}, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	switch action {
	case presentation.BackupImportMerge:
		return s.merge(ctx, path, password)
	case presentation.BackupImportOverwrite:
		return s.overwrite(ctx, path, password)
	default:
		return presentation.BackupImportResult{}, fmt.Errorf(i18n.T(i18n.BackupUnknownMode), action)
	}
}

func (s *backupService) merge(ctx context.Context, path, password string) (out presentation.BackupImportResult, err error) {
	out.Action = presentation.BackupImportMerge
	s.mu.Lock()
	defer s.mu.Unlock()
	paths := s.currentPaths()
	if paths == nil {
		return out, i18n.Error(i18n.ErrorBackupUnavailable)
	}

	unlock := s.lockDataWrites()
	merged, err := backup.Merge(ctx, path, password, s.db, paths.Resources)
	if err != nil {
		unlock()
		return out, err
	}
	out.Items, out.Skipped, out.Resources = merged.Items, merged.Skipped, int64(merged.Resources)
	if s.policy != nil && s.db != nil {
		permissions, perr := s.db.ListSourceAppPermissions(ctx)
		if perr != nil {
			unlock()
			return out, fmt.Errorf("reload source app permissions: %w", perr)
		}
		s.policy.Replace(permissions)
	}
	if s.clearCaches != nil {
		s.clearCaches()
	}
	var next settings.Settings
	var settingsErr error
	if s.store != nil && len(merged.Settings) > 0 {
		previous := s.store.Snapshot().Clipboard.Sounds
		next, settingsErr = s.store.Update(merged.Settings)
		if settingsErr == nil {
			s.reloadSounds(ctx, previous)
		}
	}
	s.reconcileItemShortcuts(ctx)
	unlock()

	if settingsErr != nil {
		slog.Error("apply imported settings", "module", "desktopapp.backup", "error", settingsErr)
		out.SettingsError = settingsErr.Error()
		s.reloadShortcutsBestEffort("merge backup")
		s.notify()
		return out, nil
	}
	if len(merged.Settings) > 0 {
		out.AutostartError, out.ShortcutError = s.applyReloadedSettings(ctx, next)
	} else {
		s.reloadShortcutsBestEffort("merge backup")
	}
	s.notify()
	return out, nil
}

func (s *backupService) reconcileItemShortcuts(ctx context.Context) {
	if s.db == nil || s.store == nil {
		return
	}
	cleared, err := itemshortcut.ReconcileConflicts(ctx, s.db, s.store.Snapshot().Shortcuts)
	if err != nil {
		slog.Error("reconcile item shortcuts", "module", "desktopapp.backup", "error", err)
		return
	}
	if len(cleared) > 0 {
		slog.Info("cleared conflicting item shortcuts", "module", "desktopapp.backup", "count", len(cleared))
	}
}

func (s *backupService) reloadShortcutsBestEffort(reason string) {
	if s.reloadHotKeys == nil {
		return
	}
	if err := s.reloadHotKeys(); err != nil {
		slog.Error("reload shortcuts", "module", "desktopapp.backup", "reason", reason, "error", err)
	}
}

func (s *backupService) overwrite(ctx context.Context, path, password string) (out presentation.BackupImportResult, err error) {
	out.Action = presentation.BackupImportOverwrite
	s.mu.Lock()
	defer s.mu.Unlock()
	paths := s.currentPaths()
	if paths == nil {
		return out, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	if err := os.MkdirAll(paths.State, 0o755); err != nil {
		return out, fmt.Errorf("prepare backup state directory: %w", err)
	}
	if _, err := backup.StageImport(ctx, path, password, paths.State); err != nil {
		return out, err
	}
	resume := s.pauseForDataChange()
	defer resume()
	unlock := s.lockDataWrites()
	defer unlock()

	if err := s.db.Close(); err != nil {
		// Nothing was applied yet; discard the staged import so a later launch
		// does not silently replace the user's data after this failure.
		pending := filepath.Join(paths.State, storage.PendingBackupDir)
		if cleanupErr := os.RemoveAll(pending); cleanupErr != nil {
			return out, fmt.Errorf("close clipboard database: %w (discard staged backup import: %v)", err, cleanupErr)
		}
		return out, fmt.Errorf("close clipboard database: %w", err)
	}
	imported, applied, applyErr := backup.ApplyPendingImport(ctx, paths)
	if applyErr == nil && applied {
		if reloadErr := s.reloadPaths(ctx, paths); reloadErr != nil {
			return out, fmt.Errorf("reload after backup import: %w", reloadErr)
		}
		out.Items = imported.Items
		out.AutostartError, out.ShortcutError = s.applyReloadedSettings(ctx, s.store.Snapshot())
		s.notify()
		return out, nil
	}
	if reopenErr := s.db.Reopen(filepath.Join(paths.DB, "clipboard.db")); reopenErr != nil {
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

// reloadPaths rebases every live consumer onto paths. The caller serializes
// data writes with the runtime data lock and backup operations with s.mu.
func (s *backupService) reloadPaths(ctx context.Context, paths *storage.Paths) error {
	if paths == nil {
		return errors.New("missing data paths")
	}
	var previousSounds settings.Sounds
	if s.store != nil {
		previousSounds = s.store.Snapshot().Clipboard.Sounds
	}
	if err := s.db.Reopen(filepath.Join(paths.DB, "clipboard.db")); err != nil {
		return fmt.Errorf("reopen clipboard database: %w", err)
	}
	if s.images != nil {
		s.images.Rebase(paths.Resources)
	}
	if s.appIcons != nil {
		s.appIcons.Rebase(paths.Resources)
	}
	if s.rebaseExtra != nil {
		s.rebaseExtra(paths)
	}
	if s.clearCaches != nil {
		s.clearCaches()
	}
	if err := s.store.Rebase(filepath.Join(paths.Config, settings.FileName)); err != nil {
		return err
	}
	if s.windowState != nil {
		if err := s.windowState.Rebase(paths.State); err != nil {
			return err
		}
	}
	if s.logger != nil {
		if err := s.logger.Rebase(paths.Logs); err != nil {
			return err
		}
	}
	if s.policy != nil {
		permissions, err := s.db.ListSourceAppPermissions(ctx)
		if err != nil {
			return fmt.Errorf("reload source app permissions: %w", err)
		}
		s.policy.Replace(permissions)
	}
	s.reconcileItemShortcuts(ctx)
	if s.sounds != nil {
		s.sounds.Rebase(ctx, paths.Resources, previousSounds)
	}
	if s.setPaths != nil {
		s.setPaths(paths)
	}
	s.notify()
	return nil
}

func (s *backupService) reloadSounds(ctx context.Context, previous settings.Sounds) {
	if s.sounds != nil {
		s.sounds.Reload(ctx, previous)
	}
}

func (s *backupService) applyReloadedSettings(ctx context.Context, next settings.Settings) (string, string) {
	var autostartErr, shortcutErr string
	if s.syncAutostart != nil {
		if err := s.syncAutostart(ctx); err != nil {
			autostartErr = err.Error()
		}
	}
	if s.applyRuntime != nil {
		s.applyRuntime(next)
	}
	if s.applyShortcuts != nil {
		if err := s.applyShortcuts(); err != nil {
			slog.Error("apply restored shortcuts", "module", "desktopapp.backup", "error", err)
			shortcutErr = err.Error()
		}
	}
	return autostartErr, shortcutErr
}
