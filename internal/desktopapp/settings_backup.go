package desktopapp

import (
	"context"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

const backupOperationTimeout = 10 * time.Minute

type settingsBackup interface {
	Inspect(path string) (string, error)
	Export(ctx context.Context, mode, password string) (presentation.BackupExportResult, error)
	Import(ctx context.Context, path, password, action string) (presentation.BackupImportResult, error)
}

func (s *desktopSettings) InspectBackup(path string) (string, error) {
	if s.backup == nil {
		return "", i18n.Error(i18n.ErrorBackupUnavailable)
	}
	return s.backup.Inspect(path)
}

func (s *desktopSettings) ExportBackup(mode, password string) (presentation.BackupExportResult, error) {
	if s.backup == nil {
		return presentation.BackupExportResult{}, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	ctx, cancel := context.WithTimeout(context.Background(), backupOperationTimeout)
	defer cancel()
	return s.backup.Export(ctx, mode, password)
}

func (s *desktopSettings) ImportBackup(path, password, action string) (presentation.BackupImportResult, error) {
	if s.backup == nil {
		return presentation.BackupImportResult{}, i18n.Error(i18n.ErrorBackupUnavailable)
	}
	ctx, cancel := context.WithTimeout(context.Background(), backupOperationTimeout)
	defer cancel()
	return s.backup.Import(ctx, path, password, action)
}
