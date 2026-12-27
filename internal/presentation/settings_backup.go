package presentation

import (
	"path/filepath"
	"strings"
)

// BackupFileExtension is the suffix of EcoPaste backup archives.
const BackupFileExtension = "ecopastebak"

func BackupFileTypes() []string {
	return []string{"." + BackupFileExtension}
}

// FirstBackupPath picks the first backup archive the system asked the app to
// open, matching the extension case-insensitively.
func FirstBackupPath(paths []string) (string, bool) {
	for _, path := range paths {
		if strings.EqualFold(filepath.Ext(path), "."+BackupFileExtension) {
			return path, true
		}
	}
	return "", false
}

const (
	BackupModePlain       = "plain"
	BackupModeEncrypted   = "encrypted"
	BackupImportMerge     = "merge"
	BackupImportOverwrite = "overwrite"
)

// BackupExportResult reports a completed export after the user picked a
// destination. Saved is false when the save dialog was cancelled.
type BackupExportResult struct {
	Saved      bool
	Path       string
	Items      int64
	TotalBytes int64
}

// BackupImportResult reports what a merge or overwrite changed. SettingsError
// keeps a merged database usable when applying the backup's settings failed.
type BackupImportResult struct {
	Action         string
	Items          int64
	Skipped        int64
	Resources      int64
	SettingsError  string
	AutostartError string
	ShortcutError  string
}
