package app

import "github.com/ayangweb/EcoPaste/internal/native/macos"

const (
	clipboardReadNoticeID   = "clipboard-read"
	storageUsageNoticeID    = "storage-usage"
	cacheCleanNoticeID      = "cache-clean"
	backupExportNoticeID    = "backup-export"
	backupOverwriteNoticeID = "backup-overwrite"
	backupMergeNoticeID     = "backup-merge"
	dataDirMoveNoticeID     = "data-directory-move"
	dataDirRestoreNoticeID  = "data-directory-restore"
)

// Keep the native UI boundary replaceable in worker tests without an AppKit loop.
var showNotice = macos.ShowNotice
