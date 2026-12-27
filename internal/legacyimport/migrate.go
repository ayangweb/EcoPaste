// Package legacyimport performs the one-time import of released 1.x data
// into the current data root. It is shared by every desktop platform and
// can be deleted once the 1.x upgrade window has closed.
package legacyimport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/atomicfile"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

const (
	legacyMarkerName = "legacy-migration.json"
	legacyBackupDir  = "legacy-backup"
)

type legacyMigrationMarker struct {
	Version    int       `json:"version"`
	Status     string    `json:"status"`
	Source     string    `json:"source"`
	Backup     string    `json:"backup"`
	Items      int64     `json:"items"`
	Apps       int64     `json:"apps"`
	Groups     int64     `json:"groups"`
	FileIcons  int64     `json:"fileIcons"`
	Warnings   int64     `json:"warnings"`
	MigratedAt time.Time `json:"migratedAt"`
	Error      string    `json:"error,omitempty"`
}

// Prepare imports the data of an installed 1.x build into the current data
// root. It is deliberately silent: a successful migration leaves the history
// and preferences in place, while a failed migration preserves the old
// database under state/legacy-backup and lets the app start with an empty
// 2.0 database instead of blocking startup.
func Prepare(ctx context.Context, paths *storage.Paths) {
	if paths == nil {
		return
	}
	settingsPath := filepath.Join(paths.Config, settings.FileName)
	excludedApps, err := settings.LegacyExcludedApps(settingsPath)
	if err != nil {
		slog.Error("read legacy settings exclusions", "module", "app.startup", "error", err)
	}
	if err := migrateLegacyDatabase(ctx, paths, excludedApps); err != nil {
		slog.Error("migrate legacy database", "module", "app.startup", "error", err)
	}
	legacySettings, err := settings.MigrateLegacyFile(settingsPath)
	if err != nil {
		slog.Error("migrate legacy settings", "module", "app.startup", "error", err)
	} else if legacySettings.Migrated {
		slog.Info("migrated legacy settings", "module", "app.startup",
			"backup", legacySettings.BackupPath, "excludedApps", len(legacySettings.ExcludedAppIDs))
		for _, warning := range legacySettings.Warnings {
			slog.Warn("legacy settings migration", "module", "app.startup", "warning", warning)
		}
	}
}

func migrateLegacyDatabase(ctx context.Context, paths *storage.Paths, excludedApps []string) error {
	if paths == nil {
		return nil
	}
	recoverLegacySwap(paths)

	current := filepath.Join(paths.DB, "clipboard.db")
	legacy, stats, err := database.InspectLegacyDatabase(ctx, current)
	if err != nil {
		return fmt.Errorf("inspect legacy database: %w", err)
	}
	if !legacy {
		return nil
	}

	backupDir, err := reserveLegacyBackupDir(paths)
	if err != nil {
		return fmt.Errorf("reserve legacy backup: %w", err)
	}
	sourceDir := filepath.Join(backupDir, "source")
	if err := copyDatabaseDir(paths.DB, sourceDir); err != nil {
		return fmt.Errorf("copy legacy database: %w", err)
	}

	tempDir, err := os.MkdirTemp(paths.Root, "db-migrating-")
	if err != nil {
		return fmt.Errorf("create migration directory: %w", err)
	}
	defer func() {
		if tempDir != "" {
			_ = os.RemoveAll(tempDir)
		}
	}()

	imported, err := database.ImportLegacyDatabase(ctx,
		filepath.Join(sourceDir, "clipboard.db"),
		filepath.Join(tempDir, "clipboard.db"), excludedApps)
	if err != nil {
		return failLegacyMigration(paths, backupDir, fmt.Errorf("import legacy database: %w", err))
	}

	marker := legacyMigrationMarker{
		Version: 1, Status: "swapping", Source: "1.1.0", Backup: backupDir,
		Items: imported.Items, Apps: imported.Apps, Groups: imported.Groups,
		FileIcons: imported.FileIcons, Warnings: imported.Warnings,
		MigratedAt: time.Now().UTC(),
	}
	if err := writeLegacyMarker(paths, marker); err != nil {
		// The marker only drives crash recovery; a successful import must
		// not be thrown away because the marker could not be written.
		slog.Error("write legacy migration marker", "module", "app.startup", "error", err)
	}

	originalDir := filepath.Join(backupDir, "db-original")
	if err := os.Rename(paths.DB, originalDir); err != nil {
		return failLegacyMigration(paths, backupDir, fmt.Errorf("archive legacy database: %w", err))
	}
	if err := os.Rename(tempDir, paths.DB); err != nil {
		_ = os.Rename(originalDir, paths.DB)
		return failLegacyMigration(paths, backupDir, fmt.Errorf("activate migrated database: %w", err))
	}
	tempDir = ""

	// The source copy was only needed while importing. The original database
	// remains the single recoverable copy under the backup directory.
	if err := os.RemoveAll(sourceDir); err != nil {
		slog.Warn("remove legacy migration source copy", "module", "app.startup", "error", err)
	}

	marker.Status = "done"
	if err := writeLegacyMarker(paths, marker); err != nil {
		slog.Error("finalize legacy migration marker", "module", "app.startup", "error", err)
	}
	slog.Info("migrated legacy clipboard database", "module", "app.startup",
		"items", imported.Items, "apps", imported.Apps, "groups", imported.Groups,
		"fileIcons", imported.FileIcons, "images", stats.Images, "files", stats.Files,
		"texts", stats.Texts, "warnings", imported.Warnings, "backup", backupDir)
	return nil
}

// recoverLegacySwap repairs the only non-atomic window: the old database
// directory has been renamed away but the migrated directory has not yet
// taken its place. The backup keeps the original, so restoring it lets the
// next startup retry instead of creating an empty database over live data.
func recoverLegacySwap(paths *storage.Paths) {
	marker, err := readLegacyMarker(paths)
	if err != nil {
		slog.Error("read legacy migration marker", "module", "app.startup", "error", err)
		return
	}
	if marker.Status != "swapping" || marker.Backup == "" {
		return
	}
	current := filepath.Join(paths.DB, "clipboard.db")
	if _, err := os.Stat(current); err == nil {
		if legacy, _ := database.IsLegacyDatabase(current); !legacy {
			marker.Status = "done"
			if err := writeLegacyMarker(paths, marker); err != nil {
				slog.Error("finalize recovered legacy migration", "module", "app.startup", "error", err)
			}
		}
		return
	}
	originalDir := filepath.Join(marker.Backup, "db-original")
	if _, err := os.Stat(originalDir); err != nil {
		return
	}
	_ = os.RemoveAll(paths.DB)
	if err := os.Rename(originalDir, paths.DB); err != nil {
		slog.Error("restore interrupted legacy migration", "module", "app.startup", "error", err)
		return
	}
	marker.Status = "failed"
	marker.Error = "interrupted during database swap"
	if err := writeLegacyMarker(paths, marker); err != nil {
		slog.Error("mark interrupted legacy migration", "module", "app.startup", "error", err)
	}
}

// failLegacyMigration keeps an unusable source out of the live database path
// so startup stays silent. The original directory is preserved in the backup
// tree, and the app continues with a fresh 2.0 database.
func failLegacyMigration(paths *storage.Paths, backupDir string, cause error) error {
	current := filepath.Join(paths.DB, "clipboard.db")
	if _, err := os.Stat(current); errors.Is(err, os.ErrNotExist) {
		originalDir := filepath.Join(backupDir, "db-original")
		if _, statErr := os.Stat(originalDir); statErr == nil {
			_ = os.RemoveAll(paths.DB)
			_ = os.Rename(originalDir, paths.DB)
		}
	}
	if legacy, _ := database.IsLegacyDatabase(current); legacy {
		failedDir := filepath.Join(backupDir, "db-failed")
		if err := os.Rename(paths.DB, failedDir); err != nil {
			slog.Error("preserve failed legacy database", "module", "app.startup", "error", err)
		} else {
			_ = os.RemoveAll(filepath.Join(backupDir, "source"))
			_ = os.MkdirAll(paths.DB, 0o755)
			db, openErr := database.Open(current)
			if openErr != nil {
				slog.Error("create empty database after legacy migration failure", "module", "app.startup", "error", openErr)
			} else {
				_ = db.Close()
			}
		}
	}
	marker := legacyMigrationMarker{
		Version: 1, Status: "failed", Source: "1.1.0", Backup: backupDir,
		MigratedAt: time.Now().UTC(), Error: cause.Error(),
	}
	if err := writeLegacyMarker(paths, marker); err != nil {
		slog.Error("write failed legacy migration marker", "module", "app.startup", "error", err)
	}
	return cause
}

func reserveLegacyBackupDir(paths *storage.Paths) (string, error) {
	base := filepath.Join(paths.State, legacyBackupDir)
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	stamp := time.Now().UTC().Format("20060102T150405")
	return os.MkdirTemp(base, stamp+"-")
}

func copyDatabaseDir(source, target string) error {
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if err := copyFile(filepath.Join(source, name), filepath.Join(target, name)); err != nil {
			// A running 1.x process may checkpoint and remove its WAL sidecars
			// between ReadDir and copy. The main database copy is still valid.
			if errors.Is(err, os.ErrNotExist) && (strings.HasSuffix(name, "-wal") || strings.HasSuffix(name, "-shm")) {
				continue
			}
			return err
		}
	}
	return nil
}

func copyFile(source, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode())
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		return err
	}
	return output.Close()
}

func legacyMarkerPath(paths *storage.Paths) string {
	return filepath.Join(paths.State, legacyMarkerName)
}

func readLegacyMarker(paths *storage.Paths) (legacyMigrationMarker, error) {
	var marker legacyMigrationMarker
	data, err := os.ReadFile(legacyMarkerPath(paths))
	if errors.Is(err, os.ErrNotExist) {
		return marker, nil
	}
	if err != nil {
		return marker, err
	}
	if err := json.Unmarshal(data, &marker); err != nil {
		return marker, err
	}
	return marker, nil
}

func writeLegacyMarker(paths *storage.Paths, marker legacyMigrationMarker) error {
	data, err := json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(legacyMarkerPath(paths), data, 0o644)
}
