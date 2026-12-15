package app

import (
	"context"
	"time"
)

// cleanCache removes cached images, app icons, and file icons no history row
// references. It returns how many files and bytes it freed.
func (r *clipboardRuntime) cleanCache(ctx context.Context) (int, int64, error) {
	cutoff := time.Now().Add(-cacheCleanupGracePeriod)
	imageRefs, err := r.db.ImageFiles(ctx)
	if err != nil {
		return 0, 0, err
	}
	imageFiles, imageBytes, err := r.images.RemoveUnreferencedBefore(ctx, imageRefs, cutoff)
	if err != nil {
		return imageFiles, imageBytes, err
	}
	iconRefs, err := r.db.AppIconFiles(ctx)
	if err != nil {
		return imageFiles, imageBytes, err
	}
	iconFiles, iconBytes, err := r.appIcons.RemoveUnreferencedBefore(ctx, iconRefs, cutoff)
	if err != nil {
		return imageFiles + iconFiles, imageBytes + iconBytes, err
	}
	if r.fileIcons == nil {
		return imageFiles + iconFiles, imageBytes + iconBytes, nil
	}
	fileIconRefs, err := r.db.FileIconFiles(ctx)
	if err != nil {
		return imageFiles + iconFiles, imageBytes + iconBytes, err
	}
	fileIconFiles, fileIconBytes, err := r.fileIcons.RemoveUnreferencedBefore(ctx, fileIconRefs, cutoff)
	return imageFiles + iconFiles + fileIconFiles, imageBytes + iconBytes + fileIconBytes, err
}
