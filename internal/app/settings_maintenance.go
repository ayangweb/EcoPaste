package app

import (
	"context"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// openDataDir reveals the active data root in Finder.
func (w *settingsWiring) openDataDir() error {
	runtime := w.runtime()
	if runtime == nil {
		return i18n.Error(i18n.ErrorOpenFile)
	}
	return macos.OpenPath(runtime.paths.Root)
}

// showStorageUsage measures the data root behind a loading notice.
func (w *settingsWiring) showStorageUsage() error {
	runtime := w.runtime()
	if runtime == nil {
		return i18n.Error(i18n.StorageUsageFailed)
	}
	runProgress(w.app, runtime.ctx, progressTask[storage.Usage]{
		NoticeID: storageUsageNoticeID,
		Loading:  i18n.NoticeStorageMeasuring,
		Failure:  i18n.StorageUsageFailed,
		Action:   "measure storage usage",
		Module:   "app.settings",
		Work:     runtime.storageUsage,
		Finish: func(notice progressNotice, usage storage.Usage) {
			notice.Update(macos.Notice{Kind: macos.NoticeInfo, Title: i18n.T(i18n.StorageUsageTitle),
				Message: i18n.Tf(i18n.StorageUsageBody,
					presentation.FormatBytes(usage.Database), presentation.FormatBytes(usage.Resource),
					presentation.FormatBytes(usage.Config), presentation.FormatBytes(usage.Total)), Duration: 8 * time.Second})
		},
	})
	return nil
}

type cacheCleanResult struct {
	files int
	freed int64
}

// cleanCache drops images and icons no history row references.
func (w *settingsWiring) cleanCache() error {
	runtime := w.runtime()
	if runtime == nil {
		return i18n.Error(i18n.CleanCacheFailed)
	}
	runProgress(w.app, runtime.ctx, progressTask[cacheCleanResult]{
		NoticeID: cacheCleanNoticeID,
		Loading:  i18n.NoticeCacheCleaning,
		Failure:  i18n.CleanCacheFailed,
		Action:   "clean cache",
		Module:   "app.settings",
		Timeout:  time.Minute,
		Work: func(ctx context.Context) (cacheCleanResult, error) {
			files, freed, err := runtime.cleanCache(ctx)
			return cacheCleanResult{files: files, freed: freed}, err
		},
		Finish: func(notice progressNotice, result cacheCleanResult) {
			if result.files == 0 {
				notice.Update(macos.Notice{Kind: macos.NoticeInfo,
					Title: i18n.T(i18n.CleanCacheEmptyTitle), Message: i18n.T(i18n.CleanCacheEmptyBody)})
				return
			}
			notice.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(i18n.CleanCacheDoneTitle),
				Message: i18n.Tf(i18n.CleanCacheDoneBody, result.files, presentation.FormatBytes(result.freed))})
		},
	})
	return nil
}
