//go:build !windows && !linux

package storage

import (
	"fmt"
	"os"
	"path/filepath"
)

// platformBaseDir is the Application Support (or XDG config on Linux)
// directory holding every environment of this app.
func platformBaseDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve application support: %w", err)
	}
	return filepath.Join(dir, ReleaseBundleID), nil
}
