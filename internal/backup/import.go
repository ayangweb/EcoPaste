package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/atomicfile"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// ImportPlan summarizes a backup before it is applied.
type ImportPlan struct {
	Mode          Mode
	Items         int64
	Texts         int64
	Images        int64
	Files         int64
	ResourceBytes int64
	AppVersion    string
	ExportedAt    string
}

// ImportResult reports a completed overwrite import.
type ImportResult struct {
	Items int64
}

// MergeResult reports a live merge import. Settings is the backup's JSON
// patch and is applied by the app layer after the history merge succeeds.
type MergeResult struct {
	Items     int64
	Skipped   int64
	Resources int
	Settings  map[string]any
}

// Inspect identifies the backup format without decrypting its contents.
func Inspect(path string) (Mode, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf(i18n.T(i18n.BackupReadFile), err)
	}
	defer file.Close()
	mode, err := readContainerMode(file)
	if err != nil {
		return "", err
	}
	if mode == ModePlain {
		reader, err := readPlainZIP(file)
		if err != nil {
			return "", err
		}
		if _, err := readZIPManifest(reader); err != nil {
			return "", err
		}
		return ModePlain, nil
	}
	if _, err := readEncryptedHeader(file); err != nil {
		return "", err
	}
	return ModeEncrypted, nil
}

func readContainerMode(file *os.File) (Mode, error) {
	var head [len(magic)]byte
	n, err := io.ReadFull(file, head[:])
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf(i18n.T(i18n.BackupReadFile), err)
	}
	if n >= 2 && head[0] == 'P' && head[1] == 'K' {
		return ModePlain, nil
	}
	if n == len(magic) && string(head[:]) == magic {
		return ModeEncrypted, nil
	}
	return "", errors.New(i18n.T(i18n.BackupInvalidFile))
}

func readPlainZIP(file *os.File) (*zip.Reader, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.BackupReadFile), err)
	}
	return readZIP(file, info.Size())
}

func readZIP(source io.ReaderAt, size int64) (*zip.Reader, error) {
	reader, err := zip.NewReader(source, size)
	if err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.BackupReadContents), err)
	}
	return reader, nil
}

// StageImport validates path and leaves an extracted copy under the
// state directory for the next launch to swap in.
func StageImport(ctx context.Context, path, password, stateDir string) (ImportPlan, error) {
	var plan ImportPlan
	temp, manifest, err := extractImport(ctx, path, password, stateDir, ".import-*")
	if err != nil {
		return plan, err
	}
	defer os.RemoveAll(temp)
	if err := validateSnapshot(ctx, temp); err != nil {
		return plan, err
	}
	if err := ctx.Err(); err != nil {
		return plan, err
	}

	pending := filepath.Join(stateDir, storage.PendingBackupDir)
	if err := os.RemoveAll(pending); err != nil {
		return plan, fmt.Errorf(i18n.T(i18n.BackupCleanPending), err)
	}
	if err := os.Rename(temp, pending); err != nil {
		return plan, fmt.Errorf(i18n.T(i18n.BackupStagePending), err)
	}
	plan = ImportPlan{
		Mode: ModePlain, Items: manifest.ItemCount, Texts: manifest.TextCount,
		Images: manifest.ImageCount, Files: manifest.FilesCount,
		ResourceBytes: manifest.ResourceBytes, AppVersion: manifest.AppVersion,
		ExportedAt: manifest.ExportedAt.Format("2006-01-02 15:04"),
	}
	if manifest.Encryption == "password" {
		plan.Mode = ModeEncrypted
	}
	return plan, nil
}

// Merge imports a backup into the live database without replacing
// existing history. Missing resources are copied and duplicate items keep
// their local metadata.
func Merge(ctx context.Context, path, password string, target *database.DB, resourcesRoot string) (MergeResult, error) {
	var result MergeResult
	if target == nil {
		return result, errors.New(i18n.T(i18n.BackupMissingCurrentDB))
	}
	root, _, err := extractImport(ctx, path, password, "", ".import-*")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(root)

	settingsPatch, err := readSettingsPatch(filepath.Join(root, "config", "settings.json"))
	if err != nil {
		return result, err
	}
	backupDB, err := openSnapshot(ctx, root)
	if err != nil {
		return result, err
	}
	defer backupDB.Close()
	resources, err := mergeResources(ctx, filepath.Join(root, "resources"), resourcesRoot)
	if err != nil {
		return result, err
	}
	merged, err := target.MergeBackup(ctx, backupDB)
	if err != nil {
		return result, err
	}
	result.Items = merged.Items
	result.Skipped = merged.Skipped
	result.Resources = resources
	result.Settings = settingsPatch
	return result, nil
}

func openSnapshot(ctx context.Context, root string) (*database.DB, error) {
	db, err := database.OpenSnapshot(ctx, filepath.Join(root, "db", "clipboard.db"))
	if err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.BackupOpenDatabase), err)
	}
	if _, err := db.ListSourceAppPermissions(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf(i18n.T(i18n.BackupOpenDatabase), err)
	}
	return db, nil
}

func validateSnapshot(ctx context.Context, root string) error {
	db, err := openSnapshot(ctx, root)
	if err != nil {
		return err
	}
	return db.Close()
}

func extractImport(ctx context.Context, path, password, parent, pattern string) (string, backupManifest, error) {
	var manifest backupManifest
	if err := ctx.Err(); err != nil {
		return "", manifest, err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", manifest, fmt.Errorf(i18n.T(i18n.BackupReadFile), err)
	}
	defer file.Close()
	mode, err := readContainerMode(file)
	if err != nil {
		return "", manifest, err
	}
	var reader *zip.Reader
	if mode == ModePlain {
		reader, err = readPlainZIP(file)
	} else {
		var payload []byte
		payload, err = readEncryptedPayload(ctx, file, password)
		if err == nil {
			reader, err = readZIP(bytes.NewReader(payload), int64(len(payload)))
		}
	}
	if err != nil {
		return "", manifest, err
	}
	if err := ctx.Err(); err != nil {
		return "", manifest, err
	}
	manifest, err = readZIPManifest(reader)
	if err != nil {
		return "", manifest, err
	}
	if parent != "" {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return "", manifest, fmt.Errorf(i18n.T(i18n.BackupCreateImportDir), err)
		}
	}
	temp, err := os.MkdirTemp(parent, pattern)
	if err != nil {
		return "", manifest, fmt.Errorf(i18n.T(i18n.BackupCreateImportTemp), err)
	}
	extracted := false
	defer func() {
		if !extracted {
			os.RemoveAll(temp)
		}
	}()
	if err := extractPayload(ctx, reader, temp); err != nil {
		return "", manifest, err
	}
	if _, err := os.Stat(filepath.Join(temp, "db", "clipboard.db")); err != nil {
		return "", manifest, errors.New(i18n.T(i18n.BackupMissingHistory))
	}
	if _, err := os.Stat(filepath.Join(temp, "config", "settings.json")); err != nil {
		return "", manifest, errors.New(i18n.T(i18n.BackupMissingSettings))
	}
	extracted = true
	return temp, manifest, nil
}

func readZIPManifest(reader *zip.Reader) (backupManifest, error) {
	var manifest backupManifest
	file, err := reader.Open("manifest.json")
	if errors.Is(err, os.ErrNotExist) {
		return manifest, errors.New(i18n.T(i18n.BackupMissingManifest))
	}
	if err != nil {
		return manifest, fmt.Errorf(i18n.T(i18n.BackupReadManifest), err)
	}
	defer file.Close()
	const maxManifestSize = 64 * 1024
	data, err := io.ReadAll(io.LimitReader(file, maxManifestSize+1))
	if err != nil {
		return manifest, fmt.Errorf(i18n.T(i18n.BackupReadManifest), err)
	}
	if len(data) > maxManifestSize {
		return manifest, errors.New(i18n.T(i18n.BackupInvalidFile))
	}
	return parseManifest(data)
}

func parseManifest(data []byte) (backupManifest, error) {
	var manifest backupManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return manifest, fmt.Errorf(i18n.T(i18n.BackupParseManifest), err)
	}
	if manifest.FormatVersion != formatVersion {
		return manifest, fmt.Errorf(i18n.T(i18n.BackupUnsupportedVersion), manifest.FormatVersion)
	}
	return manifest, nil
}

func extractPayload(ctx context.Context, reader *zip.Reader, root string) error {
	buffer := make([]byte, 32*1024)
	createdDir := ""
	for _, entry := range reader.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, err := safeArchiveName(entry.Name)
		if err != nil {
			return err
		}
		if entry.FileInfo().IsDir() || strings.HasSuffix(entry.Name, "/") || strings.HasSuffix(entry.Name, "\\") {
			continue
		}
		switch {
		case name == "manifest.json":
		case name == "db/clipboard.db":
		case name == "config/settings.json":
		case strings.HasPrefix(name, "resources/"):
		default:
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(name))
		dir := filepath.Dir(path)
		if dir != createdDir {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf(i18n.T(i18n.BackupCreateImportDir), err)
			}
			createdDir = dir
		}
		if err := extractEntry(ctx, entry, path, buffer); err != nil {
			return err
		}
	}
	return nil
}

func readSettingsPatch(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.BackupReadSettings), err)
	}
	var patch map[string]any
	if err := json.Unmarshal(data, &patch); err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.BackupParseSettings), err)
	}
	if patch == nil {
		return nil, errors.New(i18n.T(i18n.BackupSettingsObject))
	}
	return patch, nil
}

func mergeResources(ctx context.Context, src, dst string) (int, error) {
	if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
		return 0, nil
	} else if err != nil {
		return 0, fmt.Errorf(i18n.T(i18n.BackupReadResources), err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return 0, fmt.Errorf(i18n.T(i18n.BackupCreateResources), err)
	}
	copied := 0
	var buffer []byte
	err := filepath.WalkDir(src, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		relative, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return nil
		}
		target := filepath.Join(dst, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !entry.Type().IsRegular() || skipName(entry.Name()) {
			return nil
		}
		if filepath.Dir(relative) == storage.SoundDirectory {
			// A matching filename alone cannot establish that a local sound is intact.
			if _, err := storage.ReadSound(ctx, dst, entry.Name()); err == nil {
				return nil
			}
			data, err := storage.ReadSound(ctx, src, entry.Name())
			if err != nil {
				// A damaged optional sound must not prevent restoring clipboard history.
				return ctx.Err()
			}
			if _, err := storage.SaveSound(ctx, dst, data); err != nil {
				return err
			}
			copied++
			return nil
		}
		if _, err := os.Stat(target); err == nil {
			return nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if buffer == nil {
			buffer = make([]byte, 32*1024)
		}
		if err := copyMissingFile(ctx, path, target, buffer); err != nil {
			return err
		}
		copied++
		return nil
	})
	if err != nil {
		return copied, fmt.Errorf(i18n.T(i18n.BackupMergeResources), err)
	}
	return copied, nil
}

func copyMissingFile(ctx context.Context, src, dst string, buffer []byte) error {
	input, err := os.Open(src)
	if err != nil {
		return err
	}
	defer input.Close()
	temp, err := atomicfile.TempFile(filepath.Dir(dst), dst)
	if err != nil {
		return err
	}
	defer temp.Cleanup()
	if _, err := io.CopyBuffer(writeOnly{temp}, contextReader{ctx: ctx, source: input}, buffer); err != nil {
		return err
	}
	if err := temp.Chmod(0o644); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return temp.CloseAtomicallyReplace()
}

func extractEntry(ctx context.Context, entry *zip.File, path string, buffer []byte) error {
	src, err := entry.Open()
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupReadEntry), entry.Name, err)
	}
	defer src.Close()
	dst, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, storage.RestoredFileMode(path))
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupWriteEntry), entry.Name, err)
	}
	defer dst.Close()
	if _, err := io.CopyBuffer(writeOnly{dst}, contextReader{ctx: ctx, source: src}, buffer); err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupWriteEntry), entry.Name, err)
	}
	return nil
}

func safeArchiveName(name string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", errors.New(i18n.T(i18n.BackupContentEscape))
	}
	return filepath.ToSlash(clean), nil
}

type pendingImportOps struct {
	rename    func(oldpath, newpath string) error
	removeAll func(path string) error
}

var defaultPendingImportOps = pendingImportOps{
	rename:    os.Rename,
	removeAll: os.RemoveAll,
}

// ApplyPendingImport swaps a staged backup into the data root. It runs
// before the database opens, and restores the previous files on failure.
func ApplyPendingImport(ctx context.Context, paths *storage.Paths) (ImportResult, bool, error) {
	return applyPendingImport(ctx, paths, defaultPendingImportOps)
}

func applyPendingImport(ctx context.Context, paths *storage.Paths, ops pendingImportOps) (ImportResult, bool, error) {
	var result ImportResult
	pending := filepath.Join(paths.State, storage.PendingBackupDir)
	if _, err := os.Stat(pending); errors.Is(err, os.ErrNotExist) {
		return result, false, nil
	}
	manifestData, err := os.ReadFile(filepath.Join(pending, "manifest.json"))
	if err != nil {
		_ = ops.removeAll(pending)
		return result, true, fmt.Errorf(i18n.T(i18n.BackupReadPendingManifest), err)
	}
	manifest, err := parseManifest(manifestData)
	if err != nil {
		_ = ops.removeAll(pending)
		return result, true, err
	}
	if _, err := os.Stat(filepath.Join(pending, "db", "clipboard.db")); err != nil {
		_ = ops.removeAll(pending)
		return result, true, errors.New(i18n.T(i18n.BackupPendingMissingDB))
	}
	if err := validateSnapshot(ctx, pending); err != nil {
		_ = ops.removeAll(pending)
		return result, true, err
	}
	settingsSrc := filepath.Join(pending, "config", "settings.json")
	if _, err := os.Stat(settingsSrc); err != nil {
		_ = ops.removeAll(pending)
		return result, true, errors.New(i18n.T(i18n.BackupPendingMissingConfig))
	}

	rollback := filepath.Join(paths.State, storage.BackupRollbackDir)
	if err := ops.removeAll(rollback); err != nil {
		return result, true, fmt.Errorf(i18n.T(i18n.BackupCleanRollback), err)
	}
	if err := os.MkdirAll(rollback, 0o755); err != nil {
		return result, true, fmt.Errorf(i18n.T(i18n.BackupCreateRollback), err)
	}
	swap := func(src, dst string) error {
		if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return ops.rename(src, dst)
	}
	settingsDst := filepath.Join(paths.Config, "settings.json")
	fail := func(cause error) (ImportResult, bool, error) {
		rollbackErr := rollbackImport(paths, rollback, ops)
		_ = ops.removeAll(pending)
		if rollbackErr != nil {
			return result, true, fmt.Errorf("%w (rollback failed: %w)", cause, rollbackErr)
		}
		_ = ops.removeAll(rollback)
		return result, true, cause
	}
	if err := swap(paths.DB, filepath.Join(rollback, "db")); err != nil {
		return fail(fmt.Errorf(i18n.T(i18n.BackupCurrentDatabase), err))
	}
	if err := swap(paths.Resources, filepath.Join(rollback, "resources")); err != nil {
		return fail(fmt.Errorf(i18n.T(i18n.BackupCurrentResources), err))
	}
	if err := swap(settingsDst, filepath.Join(rollback, "settings.json")); err != nil {
		return fail(fmt.Errorf(i18n.T(i18n.BackupCurrentSettings), err))
	}
	if err := swap(filepath.Join(pending, "db"), paths.DB); err != nil {
		return fail(fmt.Errorf(i18n.T(i18n.BackupWriteDatabase), err))
	}
	if err := swap(filepath.Join(pending, "resources"), paths.Resources); err != nil {
		return fail(fmt.Errorf(i18n.T(i18n.BackupWriteResources), err))
	}
	if err := swap(settingsSrc, settingsDst); err != nil {
		return fail(fmt.Errorf(i18n.T(i18n.BackupWriteSettings), err))
	}
	if err := ops.removeAll(pending); err != nil {
		slog.Warn("clean pending backup directory", "module", "backup", "error", err)
	}
	if err := ops.removeAll(rollback); err != nil {
		slog.Warn("clean backup rollback directory", "module", "backup", "error", err)
	}
	result.Items = manifest.ItemCount
	return result, true, nil
}

func rollbackImport(paths *storage.Paths, rollback string, ops pendingImportOps) error {
	settingsDst := filepath.Join(paths.Config, "settings.json")
	var errs []error
	restore := func(src, dst string) {
		if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
			return
		} else if err != nil {
			errs = append(errs, fmt.Errorf("stat rollback %s: %w", dst, err))
			return
		}
		if err := ops.removeAll(dst); err != nil {
			errs = append(errs, fmt.Errorf("remove %s: %w", dst, err))
			return
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			errs = append(errs, fmt.Errorf("prepare %s: %w", dst, err))
			return
		}
		if err := ops.rename(src, dst); err != nil {
			errs = append(errs, fmt.Errorf("restore %s: %w", dst, err))
		}
	}
	restore(filepath.Join(rollback, "db"), paths.DB)
	restore(filepath.Join(rollback, "resources"), paths.Resources)
	restore(filepath.Join(rollback, "settings.json"), settingsDst)
	return errors.Join(errs...)
}
