//go:build !windows

package atomicfile

import "os"

func replaceFile(oldPath, newPath string) error {
	return os.Rename(oldPath, newPath)
}

// syncDir persists the rename on filesystems that support directory fsync.
// Filesystems that reject it (some network or virtual mounts) still have the
// atomic rename itself, so the error is ignored.
func syncDir(dir string) error {
	handle, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer handle.Close()
	_ = handle.Sync()
	return nil
}
