//go:build linux

package storage

import (
	"fmt"
	"os"
	"path/filepath"
)

// platformBaseDir places data under the XDG data directory, matching released
// 1.x Linux builds (Tauri's app data directory) so the one-time legacy import
// finds existing history and keeps clipboard content out of ~/.config.
func platformBaseDir() (string, error) {
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		return filepath.Join(dir, ReleaseBundleID), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home: %w", err)
	}
	return filepath.Join(home, ".local", "share", ReleaseBundleID), nil
}
