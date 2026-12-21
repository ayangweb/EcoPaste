// Package atomicfile writes files through a same-directory temporary file so
// readers see either the previous file or the complete replacement.
package atomicfile

import (
	"fmt"
	"os"
	"path/filepath"
)

// WriteFile replaces name with data, creating it with perm when it does not
// exist. An existing destination keeps its permissions, matching os.WriteFile
// and renameio.WriteFile.
func WriteFile(name string, data []byte, perm os.FileMode) error {
	if info, err := os.Stat(name); err == nil && info.Mode().IsRegular() {
		perm = info.Mode().Perm()
	}
	return writeFile(name, data, perm)
}

// WriteFileNew is WriteFile for a destination the caller has just verified is
// absent, so it skips the permission lookup of an existing file.
func WriteFileNew(name string, data []byte, perm os.FileMode) error {
	return writeFile(name, data, perm)
}

func writeFile(name string, data []byte, perm os.FileMode) error {
	file, err := TempFile(filepath.Dir(name), name)
	if err != nil {
		return err
	}
	defer file.Cleanup()
	if err := file.Chmod(perm); err != nil {
		return fmt.Errorf("chmod temporary file: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		return fmt.Errorf("write temporary file: %w", err)
	}
	return file.CloseAtomicallyReplace()
}
