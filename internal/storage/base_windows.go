//go:build windows

package storage

import (
	"fmt"
	"os"
	"path/filepath"
)

// platformBaseDir places local clipboard data under %LocalAppData%, matching
// released 1.x Windows builds and keeping history out of roaming profiles.
func platformBaseDir() (string, error) {
	if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
		return filepath.Join(dir, ReleaseBundleID), nil
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("resolve local application data: %w", err)
	}
	return filepath.Join(dir, ReleaseBundleID), nil
}
