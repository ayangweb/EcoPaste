package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/ayangweb/EcoPaste/internal/backup"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/itemshortcut"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
)

// exportBackupWithUI runs the export chooser, password prompt and save
// panel shared by the tray and settings window.
func exportBackupWithUI(app *core.Scope, runtime *clipboardRuntime) {
	if runtime == nil {
		return
	}
	mode := backup.ModePlain
	password := ""
	switch macos.ChooseBackupExport() {
	case macos.BackupExportCancel:
		return
	case macos.BackupExportEncrypted:
		var confirmed bool
		password, confirmed = macos.PromptPassword(i18n.T(i18n.BackupPasswordTitle),
			i18n.T(i18n.BackupPasswordBody))
		if !confirmed {
			return
		}
		if password == "" {
			showNotice(macos.Notice{Kind: macos.NoticeWarning,
				Title: i18n.T(i18n.BackupExportFailed), Message: i18n.T(i18n.BackupPasswordRequired)})
			return
		}
		mode = backup.ModeEncrypted
	case macos.BackupExportPlain:
		if !macos.Confirm(i18n.T(i18n.BackupUnencryptedTitle),
			i18n.T(i18n.BackupUnencryptedBody), i18n.T(i18n.BackupUnencryptedConfirm)) {
			return
		}
	}
	path, ok := macos.SaveBackupPanel(
		fmt.Sprintf("EcoPaste-%s.ecopastebak", time.Now().Format("2006-01-02")),
		i18n.T(i18n.BackupExportPanelTitle))
	if !ok {
		return
	}
	runBackupExport(app, runtime, path, mode, password)
}

// importBackupWithUI asks for an archive and applies the shared import
// flow.
func importBackupWithUI(app *core.Scope, runtime *clipboardRuntime, store *settings.Store, reloadHotkeys func() error, autostart *autostartService) {
	if runtime == nil {
		return
	}
	path, ok := macos.OpenBackupPanel(i18n.T(i18n.BackupImportPanelTitle))
	if !ok {
		return
	}
	runBackupImport(app, runtime, path, store, reloadHotkeys, autostart)
}

func runBackupExport(app *core.Scope, runtime *clipboardRuntime, path string, mode backup.Mode, password string) {
	runProgress(app, runtime.ctx, progressTask[backup.ExportResult]{
		NoticeID: backupExportNoticeID,
		Loading:  i18n.NoticeBackupExporting,
		Failure:  i18n.BackupExportFailed,
		Action:   "export backup",
		Module:   "app.backup",
		Timeout:  5 * time.Minute,
		Work: func(ctx context.Context) (backup.ExportResult, error) {
			runtime.dataMu.Lock()
			defer runtime.dataMu.Unlock()
			result, err := backup.Export(ctx, backup.Source{
				Database:   runtime.db,
				Resources:  runtime.paths.Resources,
				Settings:   filepath.Join(runtime.paths.Config, settings.FileName),
				AppName:    "EcoPaste",
				AppVersion: core.App().Version,
			}, path, backup.ExportOptions{Mode: mode, Password: password})
			if err == nil {
				slog.Info("exported backup", "module", "app.backup", "items", result.Items, "bytes", result.TotalBytes)
			}
			return result, err
		},
		Finish: func(notice progressNotice, result backup.ExportResult) {
			notice.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(i18n.BackupExportedTitle),
				Message: i18n.Tf(i18n.BackupExportedBody, result.Path, result.Items, presentation.FormatBytes(result.TotalBytes))})
		},
	})
}

// runBackupImport asks how to apply a backup. Merge and overwrite both update
// the running app in place.
func runBackupImport(app *core.Scope, runtime *clipboardRuntime, path string, store *settings.Store, reloadHotkeys func() error, autostart *autostartService) {
	if runtime == nil {
		return
	}
	mode, err := backup.Inspect(path)
	if err != nil {
		slog.Error("inspect backup", "module", "app.backup", "error", err)
		showNotice(macos.Notice{Kind: macos.NoticeError,
			Title: i18n.T(i18n.BackupImportFailed), Message: err.Error()})
		return
	}
	password := ""
	if mode == backup.ModeEncrypted {
		var confirmed bool
		password, confirmed = macos.PromptPassword(i18n.T(i18n.BackupPasswordTitle), i18n.T(i18n.BackupPasswordBody))
		if !confirmed {
			return
		}
	}
	switch macos.ChooseBackupImport() {
	case macos.BackupImportCancel:
		return
	case macos.BackupImportMerge:
		runBackupMerge(app, runtime, path, password, store, reloadHotkeys, autostart)
		return
	}
	if !macos.Confirm(i18n.T(i18n.BackupOverwriteTitle),
		i18n.T(i18n.BackupOverwriteBody), i18n.T(i18n.BackupOverwriteConfirm)) {
		return
	}
	runBackupOverwrite(app, runtime, path, password)
}

func runBackupOverwrite(app *core.Scope, runtime *clipboardRuntime, path, password string) {
	// Staging replaces one shared pending directory; keep repeated requests
	// from racing while the graph remains responsive during extraction.
	if !runtime.backupOverwritePending.CompareAndSwap(false, true) {
		return
	}
	parent := runtime.ctx
	progress := showNotice(macos.Notice{ID: backupOverwriteNoticeID, Kind: macos.NoticeLoading, Title: i18n.T(i18n.NoticeBackupImporting)})
	go func() {
		result, err := runWithTimeoutValue(runtime, 10*time.Minute, func(ctx context.Context, rt *clipboardRuntime) (backup.ImportResult, error) {
			rt.dataMu.Lock()
			defer rt.dataMu.Unlock()
			if _, err := backup.StageImport(ctx, path, password, rt.paths.State); err != nil {
				return backup.ImportResult{}, err
			}
			return applyBackupOverwriteLocked(ctx, rt)
		})
		if parent.Err() != nil || errors.Is(err, context.Canceled) {
			runtime.backupOverwritePending.Store(false)
			progress.Dismiss()
			return
		}
		if err != nil {
			slog.Error("import backup", "module", "app.backup", "error", err)
		}
		app.Post(func() {
			defer runtime.backupOverwritePending.Store(false)
			if parent.Err() != nil {
				progress.Dismiss()
				return
			}
			if err != nil {
				progress.Update(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.BackupImportFailed), Message: err.Error()})
				return
			}
			progress.Update(macos.Notice{Kind: macos.NoticeSuccess,
				Title: i18n.T(i18n.BackupOverwrittenTitle), Message: i18n.Tf(i18n.BackupOverwrittenBody, result.Items)})
			runtime.Signal()
			if runtime.apps != nil {
				runtime.apps.signalChanged()
			}
		})
	}()
}

// backupMergeOutcome carries the worker results to the graph for presentation.
type backupMergeOutcome struct {
	result       backup.MergeResult
	next         settings.Settings
	settingsErr  error
	hotKeysErr   error
	autostartErr error
}

func (r *clipboardRuntime) mergeBackup(ctx context.Context, path, password string, store *settings.Store) (backupMergeOutcome, error) {
	r.dataMu.Lock()
	defer r.dataMu.Unlock()
	result, err := backup.Merge(ctx, path, password, r.db, r.paths.Resources)
	if err != nil {
		return backupMergeOutcome{}, err
	}
	if r.apps != nil {
		if err := r.apps.ReloadPermissions(ctx); err != nil {
			return backupMergeOutcome{}, err
		}
	}
	r.clearDataCaches()
	shortcuts := settings.Default().Shortcuts
	if r.store != nil {
		shortcuts = r.store.Snapshot().Shortcuts
	}
	if cleared, err := itemshortcut.ReconcileConflicts(ctx, r.db, shortcuts); err != nil {
		slog.Error("reconcile merged item shortcuts", "module", "app.backup", "error", err)
	} else if len(cleared) > 0 {
		slog.Info("cleared conflicting merged item shortcuts", "module", "app.backup", "count", len(cleared))
	}
	outcome := backupMergeOutcome{result: result}
	if store == nil || len(result.Settings) == 0 {
		return outcome, nil
	}
	previous := store.Snapshot().Clipboard.Sounds
	outcome.next, outcome.settingsErr = store.Update(result.Settings)
	if outcome.settingsErr != nil {
		slog.Error("apply imported settings", "module", "app.backup", "error", outcome.settingsErr)
		return outcome, nil
	}
	if cleared, err := itemshortcut.ReconcileConflicts(ctx, r.db, outcome.next.Shortcuts); err != nil {
		slog.Error("reconcile imported settings with item shortcuts", "module", "app.backup", "error", err)
	} else if len(cleared) > 0 {
		slog.Info("cleared conflicting item shortcuts after settings import", "module", "app.backup", "count", len(cleared))
	}
	updated := outcome.next.Clipboard.Sounds
	r.sounds.configure(updated, r.paths.Resources, true)
	r.removeUnusedSound(ctx, updated, previous.Copy.CustomHash)
	r.removeUnusedSound(ctx, updated, previous.Paste.CustomHash)
	return outcome, nil
}

func runBackupMerge(app *core.Scope, runtime *clipboardRuntime, path, password string, store *settings.Store, reloadHotkeys func() error, autostart *autostartService) {
	runProgress(app, runtime.ctx, progressTask[backupMergeOutcome]{
		NoticeID: backupMergeNoticeID,
		Loading:  i18n.NoticeBackupMerging,
		Failure:  i18n.BackupMergeFailed,
		Action:   "merge backup",
		Module:   "app.backup",
		Timeout:  10 * time.Minute,
		Work: func(ctx context.Context) (backupMergeOutcome, error) {
			outcome, err := runtime.mergeBackup(ctx, path, password, store)
			if err != nil {
				return backupMergeOutcome{}, err
			}
			result := outcome.result
			if store != nil && len(result.Settings) > 0 && outcome.settingsErr == nil && autostart != nil {
				outcome.autostartErr = autostart.syncStored(ctx, store)
			}
			if reloadHotkeys != nil {
				outcome.hotKeysErr = reloadHotkeys()
			}
			slog.Info("merged backup", "module", "app.backup", "items", result.Items, "skipped", result.Skipped,
				"resources", result.Resources)
			return outcome, nil
		},
		Finish: func(notice progressNotice, outcome backupMergeOutcome) {
			switch {
			case outcome.settingsErr != nil:
				notice.Update(macos.Notice{Kind: macos.NoticeWarning,
					Title: i18n.T(i18n.BackupMergedNoSettings), Message: outcome.settingsErr.Error()})
			case store == nil:
				notice.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(i18n.BackupMergedTitle),
					Message: mergeSummary(outcome.result) + "\n" + i18n.T(i18n.BackupMergedSettingsNote)})
			default:
				app.Post(func() { applyAppearance(app, outcome.next.Appearance.Theme) })
				summary := mergeSummary(outcome.result)
				kind := macos.NoticeSuccess
				if outcome.autostartErr != nil {
					summary += "\n" + i18n.T(i18n.BackupAutostartFailed) + outcome.autostartErr.Error()
					kind = macos.NoticeWarning
				}
				if outcome.hotKeysErr != nil {
					summary += "\n" + i18n.T(i18n.BackupShortcutFailed) + outcome.hotKeysErr.Error()
					kind = macos.NoticeWarning
				}
				notice.Update(macos.Notice{Kind: kind, Title: i18n.T(i18n.BackupMergedDoneTitle), Message: summary})
			}
			if runtime.apps != nil {
				runtime.apps.signalChanged()
			}
			runtime.Signal()
		},
	})
}

func mergeSummary(result backup.MergeResult) string {
	return i18n.Tf(i18n.BackupMergeSummary, result.Items, result.Skipped, result.Resources)
}

// firstBackupPath picks the first .ecopastebak file the system opened.
func firstBackupPath(paths []string) (string, bool) {
	return presentation.FirstBackupPath(paths)
}
