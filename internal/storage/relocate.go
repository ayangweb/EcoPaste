package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

// CustomDataDirName is the folder inside a user-chosen parent directory that
// holds the environment-specific data root.
const CustomDataDirName = "EcoPasteData"

// SnapshotFunc writes a consistent database snapshot to target.
type SnapshotFunc func(ctx context.Context, target string) error

// ReloadFunc rebases every live consumer of the data root onto paths. It is
// called again with the previous paths when a switch fails partway, so it must
// be safe to run repeatedly.
type ReloadFunc func(ctx context.Context, paths *Paths) error

// ChangeRoot migrates the live data into parent/EcoPasteData/<mode>, repoints
// the bootstrap manifest and switches every live data consumer to the new root
// without restarting the process.
func ChangeRoot(ctx context.Context, environment string, current *Paths, parent string, snapshot SnapshotFunc, reload ReloadFunc) (*Paths, error) {
	if current == nil || snapshot == nil || reload == nil {
		return nil, errors.New(i18n.T(i18n.ErrorDataDirChange))
	}
	if strings.TrimSpace(parent) == "" {
		return nil, errors.New(i18n.T(i18n.ErrorDataDirNotSelected))
	}
	target := filepath.Join(parent, CustomDataDirName, environment)
	if filepath.Clean(target) == filepath.Clean(current.Root) {
		return nil, errors.New(i18n.T(i18n.ErrorDataDirInUse))
	}
	if pathContains(target, current.Root) || pathContains(current.Root, target) {
		return nil, errors.New(i18n.T(i18n.ErrorDataDirInUse))
	}
	if _, err := os.Stat(target); err == nil {
		return nil, fmt.Errorf(i18n.T(i18n.ErrorDataDirExists), target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf(i18n.T(i18n.ErrorCheckTargetDir), err)
	}
	if err := ValidateTarget(target, environment); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(target, "db"), 0o755); err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.ErrorCreateTargetDir), err)
	}
	committed := false
	defer func() {
		if !committed {
			os.RemoveAll(target)
		}
	}()
	if err := copyLiveData(ctx, current.Root, target, snapshot); err != nil {
		return nil, err
	}
	if err := CommitRoot(current.Base, environment, target); err != nil {
		return nil, err
	}
	paths, err := Resolve(current.Base, environment)
	if err != nil {
		_ = CommitRoot(current.Base, environment, current.Root)
		return nil, err
	}
	if err := reload(ctx, paths); err != nil {
		_ = reload(ctx, current)
		_ = CommitRoot(current.Base, environment, current.Root)
		return nil, err
	}
	committed = true
	if err := removeOldDataRoot(current); err != nil {
		return nil, err
	}
	return paths, nil
}

// RestoreDefaultRoot migrates the live data back to the default data
// directory in-process and removes the previous custom directory. The old
// default directory stays beside it as a timestamped backup.
func RestoreDefaultRoot(ctx context.Context, environment string, current *Paths, snapshot SnapshotFunc, reload ReloadFunc) (*Paths, error) {
	if current == nil || snapshot == nil || reload == nil {
		return nil, errors.New(i18n.T(i18n.ErrorDataDirRestore))
	}
	bootstrap := current.Bootstrap
	resolved, err := Resolve(current.Base, environment)
	if err != nil {
		return nil, err
	}
	if filepath.Clean(bootstrap) == filepath.Clean(resolved.Root) {
		return nil, errors.New(i18n.T(i18n.ErrorDefaultDataDirInUse))
	}
	staging, err := os.MkdirTemp(current.Base, ".restore-default-")
	if err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.ErrorCreateTempDir), err)
	}
	var backup string
	bootstrapMoved, swapped, committed := false, false, false
	defer func() {
		if committed {
			return
		}
		if swapped {
			os.RemoveAll(bootstrap)
		}
		if bootstrapMoved {
			os.Rename(backup, bootstrap)
		}
		os.RemoveAll(staging)
	}()
	if err := copyLiveData(ctx, current.Root, staging, snapshot); err != nil {
		return nil, err
	}
	backup, err = backupDataDirName(current.Base, environment)
	if err != nil {
		return nil, err
	}
	if err := os.Rename(bootstrap, backup); err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.ErrorBackupDefaultDir), err)
	}
	bootstrapMoved = true
	if err := os.Rename(staging, bootstrap); err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.ErrorRestoreDefaultDir), err)
	}
	swapped = true
	if err := CommitRoot(current.Base, environment, bootstrap); err != nil {
		return nil, err
	}
	paths, err := Resolve(current.Base, environment)
	if err != nil {
		return nil, err
	}
	if err := reload(ctx, paths); err != nil {
		_ = reload(ctx, current)
		return nil, err
	}
	committed = true
	if err := removeOldDataRoot(current); err != nil {
		return nil, err
	}
	return paths, nil
}

func copyLiveData(ctx context.Context, root, target string, snapshot SnapshotFunc) error {
	if err := os.MkdirAll(filepath.Join(target, "db"), 0o755); err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorCreateTargetDir), err)
	}
	buffer := make([]byte, copyBufferSize)
	if err := copyTree(ctx, root, target, skipLiveData, buffer); err != nil {
		return err
	}
	if err := snapshot(ctx, filepath.Join(target, "db", "clipboard.db")); err != nil {
		return err
	}
	return nil
}

func backupDataDirName(base, environment string) (string, error) {
	stamp := time.Now().Format("20060102-150405")
	for suffix := 0; ; suffix++ {
		name := filepath.Join(base, fmt.Sprintf("%s-backup-%s", environment, stamp))
		if suffix > 0 {
			name = fmt.Sprintf("%s-%d", name, suffix)
		}
		if _, err := os.Stat(name); errors.Is(err, os.ErrNotExist) {
			return name, nil
		} else if err != nil {
			return "", fmt.Errorf(i18n.T(i18n.ErrorCheckBackupDir), err)
		}
	}
}

func skipRuntimeState(name string) bool {
	switch name {
	case "instance.lock", PendingBackupDir, BackupRollbackDir:
		return true
	}
	return strings.HasPrefix(name, ".import-")
}

func pathContains(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}

// skipLiveData leaves out the path anchor files and the live database, which
// copyLiveData snapshots separately with SQLite's consistent VACUUM INTO.
func skipLiveData(name string) bool {
	switch name {
	case "storage.json", ".ecopaste-storage.json",
		"clipboard.db", "clipboard.db-wal", "clipboard.db-shm":
		return true
	}
	return skipRuntimeState(name)
}

// removeOldDataRoot removes the source root after a successful switch. The
// bootstrap directory only keeps its storage anchors: storage.json and the
// optional identity file are required to resolve the current data root.
func removeOldDataRoot(old *Paths) error {
	if filepath.Clean(old.Root) == filepath.Clean(old.Bootstrap) {
		entries, err := os.ReadDir(old.Root)
		if err != nil {
			return fmt.Errorf("read old data directory: %w", err)
		}
		for _, entry := range entries {
			switch entry.Name() {
			case "storage.json", ".ecopaste-storage.json":
				continue
			}
			if err := os.RemoveAll(filepath.Join(old.Root, entry.Name())); err != nil {
				return fmt.Errorf("remove old data: %w", err)
			}
		}
		return nil
	}
	if err := os.RemoveAll(old.Root); err != nil {
		return fmt.Errorf("remove old data directory: %w", err)
	}
	if container := filepath.Dir(old.Root); filepath.Base(container) == CustomDataDirName {
		_ = os.Remove(container)
	}
	return nil
}

// copyBufferSize is shared by every file in one data-root copy. A fresh
// io.Copy buffer per file would allocate and collect 32 KiB for every icon
// and image in the store.
const copyBufferSize = 32 * 1024

func copyTree(ctx context.Context, src, dst string, skip func(string) bool, buffer []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorReadDataDir), src, err)
	}
	if !info.IsDir() {
		return fmt.Errorf(i18n.T(i18n.ErrorDataPathNotDir), src)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorReadDataDir), src, err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorCreateDataDir), dst, err)
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if skip != nil && skip(entry.Name()) {
			continue
		}
		from := filepath.Join(src, entry.Name())
		to := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if err := copyTree(ctx, from, to, skip, buffer); err != nil {
				return err
			}
			continue
		}
		if !entry.Type().IsRegular() {
			continue
		}
		if err := copyFileContents(ctx, from, to, buffer); err != nil {
			return err
		}
	}
	return nil
}

// copyFileContents streams one file so moving a data root does not load
// whole image and database files into memory.
func copyFileContents(ctx context.Context, src, dst string, buffer []byte) error {
	input, err := os.Open(src)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorReadDataFile), src, err)
	}
	defer input.Close()
	output, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, RestoredFileMode(dst))
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorWriteDataFile), dst, err)
	}
	if _, err := io.CopyBuffer(output, contextReader{ctx: ctx, reader: input}, buffer); err != nil {
		output.Close()
		return fmt.Errorf(i18n.T(i18n.ErrorWriteDataFile), dst, err)
	}
	if err := output.Close(); err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorWriteDataFile), dst, err)
	}
	return nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buffer)
}
