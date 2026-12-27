package app

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/ayangweb/EcoPaste/internal/itemshortcut"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// reloadDataStateLocked makes the running process observe the data at paths after
// the files behind it were replaced. Every component already holds the same
// database, store and path-bound store objects, so they are rebound in place
// instead of rebuilding the graph.
func (r *clipboardRuntime) reloadDataStateLocked(ctx context.Context, paths *storage.Paths) error {
	if r.db != nil {
		if err := r.db.Reopen(filepath.Join(paths.DB, "clipboard.db")); err != nil {
			return fmt.Errorf("reopen clipboard database: %w", err)
		}
	}
	if r.images != nil {
		r.images.Rebase(paths.Resources)
	}
	if r.appIcons != nil {
		r.appIcons.Rebase(paths.Resources)
	}
	if r.fileIcons != nil {
		r.fileIcons.Rebase(paths.Resources)
	}
	if r.store != nil {
		if err := r.store.Rebase(filepath.Join(paths.Config, settings.FileName)); err != nil {
			return err
		}
		r.sounds.configure(r.store.Snapshot().Clipboard.Sounds, paths.Resources, true)
	}
	if r.apps != nil {
		if err := r.apps.ReloadPermissions(ctx); err != nil {
			return err
		}
	}
	if r.windowState != nil {
		if err := r.windowState.Rebase(paths.State); err != nil {
			return err
		}
	}
	if r.logger != nil {
		if err := r.logger.Rebase(paths.Logs); err != nil {
			return err
		}
	}
	if r.instanceLock != nil {
		if err := r.instanceLock.Rebase(paths.State); err != nil {
			return err
		}
	}
	r.clearDataCaches()
	r.paths = paths
	shortcuts := settings.Default().Shortcuts
	if r.store != nil {
		shortcuts = r.store.Snapshot().Shortcuts
	}
	if cleared, err := itemshortcut.ReconcileConflicts(ctx, r.db, shortcuts); err != nil {
		slog.Error("reconcile item shortcuts", "module", "app.data", "error", err)
	} else if len(cleared) > 0 {
		slog.Info("cleared conflicting item shortcuts", "module", "app.data", "count", len(cleared))
	}
	r.Signal()
	if r.apps != nil {
		r.apps.signalChanged()
	}
	r.notifyDataReloaded()
	return nil
}

// clearDataCaches drops decoded and in-memory lookup caches whose values may
// describe the previous data set.
func (r *clipboardRuntime) clearDataCaches() {
	if r.apps != nil && r.apps.icons != nil && r.apps.icons.files != nil {
		r.apps.icons.files.Clear()
	}
	if r.fileIconCache != nil && r.fileIconCache.files != nil {
		r.fileIconCache.files.Clear()
	}
	macos.ClearImageCaches()
}
