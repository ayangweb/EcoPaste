package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/ayangweb/EcoPaste/internal/backup"
)

// applyBackupOverwriteLocked applies a staged overwrite import to the running data
// set: the staged database, resources and settings replace the live ones and
// every in-process connection, cache and policy is refreshed.
func applyBackupOverwriteLocked(ctx context.Context, r *clipboardRuntime) (backup.ImportResult, error) {
	var result backup.ImportResult
	if r == nil {
		return result, clipboardServiceDown()
	}
	if r.db == nil {
		return result, errors.New("clipboard database is unavailable")
	}
	wasPaused := false
	if r.watcher != nil {
		wasPaused = r.watcher.Paused()
		r.watcher.SetPaused(true)
		defer r.watcher.SetPaused(wasPaused)
	}
	if err := r.db.Close(); err != nil {
		return result, fmt.Errorf("close clipboard database: %w", err)
	}
	result, applied, err := backup.ApplyPendingImport(ctx, r.paths)
	if err == nil && applied {
		if reloadErr := r.reloadDataStateLocked(ctx, r.paths); reloadErr != nil {
			return result, fmt.Errorf("reload after backup import: %w", reloadErr)
		}
		return result, nil
	}
	if reopenErr := r.db.Reopen(filepath.Join(r.paths.DB, "clipboard.db")); reopenErr != nil {
		if err != nil {
			return result, fmt.Errorf("%w (reopen clipboard database: %v)", err, reopenErr)
		}
		return result, reopenErr
	}
	if err != nil {
		return result, err
	}
	return result, errors.New("no staged backup import")
}
