//go:build windows || linux

package desktopapp

import (
	"context"
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/backup"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// applyStartupPendingImport finishes an overwrite import interrupted by a
// crash or exit before settings and the database are opened.
func applyStartupPendingImport(ctx context.Context, paths *storage.Paths) {
	result, applied, err := backup.ApplyPendingImport(ctx, paths)
	if err != nil {
		slog.Error("apply pending backup import", "module", "desktopapp.startup", "error", err)
		return
	}
	if applied {
		slog.Info("applied pending backup import", "module", "desktopapp.startup", "items", result.Items)
	}
}
