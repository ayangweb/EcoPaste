// Package backup reads and writes EcoPaste's .ecopastebak archives.
package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
)

const (
	Extension = "ecopastebak"

	// formatVersion 2 is the 2.0.0 baseline. Version 1 belongs to the removed
	// pre-2.0.0 app; archives with any other version are rejected, not converted.
	formatVersion = 2
)

// Mode is the container format: a plain ZIP or the password container.
type Mode string

const (
	ModePlain     Mode = "plain"
	ModeEncrypted Mode = "encrypted"
)

// Source is what an export archives.
type Source struct {
	Database   *database.DB
	Resources  string
	Settings   string
	AppName    string
	AppVersion string
}

// ExportOptions selects the container mode and password.
type ExportOptions struct {
	Mode     Mode
	Password string
}

// ExportResult reports what the backup contains.
type ExportResult struct {
	Path          string
	TotalBytes    int64
	Items         int64
	Texts         int64
	Images        int64
	Files         int64
	ResourceBytes int64
	ExportedAt    time.Time
	Mode          Mode
}

// Export writes a consistent snapshot, resources and settings to target.
func Export(ctx context.Context, src Source, target string, opts ExportOptions) (ExportResult, error) {
	var result ExportResult
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if src.Database == nil {
		return result, errors.New(i18n.T(i18n.BackupMissingDatabase))
	}
	if opts.Mode != ModePlain && opts.Mode != ModeEncrypted {
		return result, fmt.Errorf(i18n.T(i18n.BackupUnknownMode), opts.Mode)
	}
	if opts.Mode == ModeEncrypted && opts.Password == "" {
		return result, errors.New(i18n.T(i18n.BackupPasswordMissing))
	}
	path, err := NormalizePath(target)
	if err != nil {
		return result, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return result, fmt.Errorf(i18n.T(i18n.BackupCreateDirectory), err)
	}
	counts, err := src.Database.Counts(ctx)
	if err != nil {
		return result, err
	}
	resourceBytes, err := dirSize(ctx, src.Resources)
	if err != nil {
		return result, fmt.Errorf(i18n.T(i18n.BackupMeasureResources), err)
	}
	exportedAt := time.Now().UTC()
	manifest := backupManifest{
		FormatVersion: formatVersion,
		AppName:       src.AppName,
		AppVersion:    src.AppVersion,
		ExportedAt:    exportedAt,
		Encryption:    "none",
		ItemCount:     counts.Items,
		TextCount:     counts.Text,
		ImageCount:    counts.Images,
		FilesCount:    counts.Files,
		ResourceBytes: resourceBytes,
	}
	if opts.Mode == ModeEncrypted {
		manifest.Encryption = "password"
	}

	work, err := os.MkdirTemp("", "ecopaste-backup-")
	if err != nil {
		return result, fmt.Errorf(i18n.T(i18n.BackupCreateTemp), err)
	}
	defer os.RemoveAll(work)

	snapshot := filepath.Join(work, "clipboard.db")
	if err := src.Database.Snapshot(ctx, snapshot); err != nil {
		return result, err
	}
	if err := writeContainer(ctx, path, work, payloadSource{
		Database: snapshot, Resources: src.Resources,
		Settings: src.Settings, Manifest: manifest,
	}, opts); err != nil {
		return result, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return result, fmt.Errorf(i18n.T(i18n.BackupReadFile), err)
	}
	result = ExportResult{
		Path: path, TotalBytes: info.Size(),
		Items: counts.Items, Texts: counts.Text, Images: counts.Images, Files: counts.Files,
		ResourceBytes: resourceBytes, ExportedAt: exportedAt, Mode: opts.Mode,
	}
	return result, nil
}

// NormalizePath appends the backup extension and rejects a different one.
func NormalizePath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New(i18n.T(i18n.BackupChoosePath))
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case "":
		return path + "." + Extension, nil
	case "." + Extension:
		return path, nil
	default:
		return "", fmt.Errorf(i18n.T(i18n.BackupExtension), Extension)
	}
}

func writeContainer(ctx context.Context, target, work string, src payloadSource, opts ExportOptions) error {
	parent := filepath.Dir(target)
	// The destination may be inside Resources, so use an entry name the ZIP
	// walker skips while the archive is still being written.
	temp, err := os.CreateTemp(parent, ".tmp-ecopastebak-*")
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupCreateFile), err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	defer temp.Close()

	switch opts.Mode {
	case ModePlain:
		err = writePayload(ctx, temp, src)
	case ModeEncrypted:
		err = writeEncryptedContainer(ctx, temp, filepath.Join(work, "payload.zip"), src, opts.Password)
	default:
		err = fmt.Errorf(i18n.T(i18n.BackupUnknownMode), opts.Mode)
	}
	if err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupSyncFile), err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupCloseFile), err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(tempName, target); err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupSaveFile), err)
	}
	return nil
}

func dirSize(ctx context.Context, path string) (int64, error) {
	if path == "" {
		return 0, nil
	}
	var total int64
	err := filepath.WalkDir(path, func(entry string, d os.DirEntry, err error) error {
		if canceled := ctx.Err(); canceled != nil {
			return canceled
		}
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	if os.IsNotExist(err) {
		return 0, nil
	}
	return total, err
}
