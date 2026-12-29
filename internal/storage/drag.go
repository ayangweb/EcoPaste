package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ayangweb/EcoPaste/internal/atomicfile"
)

// DragStore stages the files non-file clipboard items are dragged as.
//
// A pasteboard item that only carries image data reaches rich editors but not
// the targets that resolve a drop through a file URL: Finder writes nothing,
// chat apps attach nothing. Staging the same bytes as a real file lets one
// drag satisfy both, so images leave the panel as a file and as image data.
//
// The files are throwaway artifacts, so they live in the system temporary
// directory rather than the data root: backups and restores never see them.
// The staging directory is per-user and private so other local accounts can
// neither read the staged clipboard content nor tamper with it before the
// drop target copies it.
type DragStore struct {
	root string
}

// DragRoot is the staging directory drag files are written to.
func DragRoot() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("EcoPaste-%d", os.Getuid()), "drag")
}

// NewDragStore returns the drag staging store under root.
func NewDragStore(root string) *DragStore {
	return &DragStore{root: root}
}

// Write stores data under name, adding a counter when that name is taken by
// another drag in the same second, and returns the staged path.
func (s *DragStore) Write(name string, data []byte) (string, error) {
	if name == "" {
		return "", fmt.Errorf("empty drag file name")
	}
	if len(data) == 0 {
		return "", fmt.Errorf("empty drag file data")
	}
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return "", fmt.Errorf("create drag directory: %w", err)
	}
	// MkdirAll keeps an existing directory's mode, so tighten it explicitly.
	_ = os.Chmod(s.root, 0o700)
	path, err := s.availablePath(name)
	if err != nil {
		return "", err
	}
	if err := atomicfile.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("write drag file: %w", err)
	}
	return path, nil
}

// availablePath returns name's path, suffixed with a counter when the file
// already exists. Two drops within the same second must not share a file,
// because the target copies it after the second drop has replaced it.
func (s *DragStore) availablePath(name string) (string, error) {
	extension := filepath.Ext(name)
	base := name[:len(name)-len(extension)]
	for attempt := range 100 {
		candidate := filepath.Join(s.root, name)
		if attempt > 0 {
			candidate = filepath.Join(s.root, fmt.Sprintf("%s %d%s", base, attempt+1, extension))
		}
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("no free drag file name for %q", name)
}

// RemoveStale deletes staged files older than maxAge. A staged file only has
// to outlive its drop, so leftovers from earlier sessions are dropped here
// rather than kept for the life of the app.
func (s *DragStore) RemoveStale(now time.Time, maxAge time.Duration) (int, error) {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("list drag files: %w", err)
	}
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) < maxAge {
			continue
		}
		if err := os.Remove(filepath.Join(s.root, entry.Name())); err != nil && !os.IsNotExist(err) {
			return removed, fmt.Errorf("remove drag file: %w", err)
		}
		removed++
	}
	return removed, nil
}
