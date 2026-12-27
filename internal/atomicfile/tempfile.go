package atomicfile

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
)

// File is an open temporary file that replaces a destination when
// CloseAtomicallyReplace succeeds.
type File struct {
	*os.File

	dir    string
	path   string
	temp   string
	closed bool
	done   bool
}

// TempFile creates a temporary file in dir destined to replace path.
func TempFile(dir, path string) (*File, error) {
	if dir == "" {
		dir = filepath.Dir(path)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create temporary directory: %w", err)
	}
	prefix := filepath.Join(dir, "."+filepath.Base(path)+".tmp-")
	for attempt := 0; ; attempt++ {
		temp := prefix + strconv.FormatUint(rand.Uint64(), 10)
		file, err := os.OpenFile(temp, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			return &File{File: file, dir: dir, path: path, temp: temp}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("create temporary file: %w", err)
		}
		if attempt >= 10000 {
			return nil, &os.PathError{Op: "tempfile", Path: temp, Err: os.ErrExist}
		}
	}
}

// Cleanup closes and removes the temporary file unless it was already
// committed.
func (f *File) Cleanup() error {
	if f.done {
		return nil
	}
	var closeErr error
	if !f.closed {
		f.closed = true
		closeErr = f.File.Close()
	}
	removeErr := os.Remove(f.temp)
	if errors.Is(removeErr, os.ErrNotExist) {
		removeErr = nil
	}
	f.done = true
	return errors.Join(closeErr, removeErr)
}

// CloseAtomicallyReplace flushes the temporary file and replaces the
// destination with it.
func (f *File) CloseAtomicallyReplace() error {
	if err := f.Sync(); err != nil {
		return fmt.Errorf("sync temporary file: %w", err)
	}
	f.closed = true
	if err := f.File.Close(); err != nil {
		return fmt.Errorf("close temporary file: %w", err)
	}
	if err := replaceFile(f.temp, f.path); err != nil {
		return err
	}
	f.done = true
	return syncDir(f.dir)
}
