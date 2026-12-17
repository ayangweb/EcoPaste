// Package cachecleanup removes cached clipboard images and icons that no
// history row references any more.
package cachecleanup

import (
	"context"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

const (
	// Interval is how often the background sweep runs.
	Interval = 24 * time.Hour
	// GracePeriod keeps recently written files that may belong to a history row
	// which has not been committed yet.
	GracePeriod = time.Hour
)

// Clean removes cached images, app icons, and file icons no history row
// references and whose modification time is before cutoff. It returns how many
// files and bytes it freed.
func Clean(
	ctx context.Context,
	db *database.DB,
	images *storage.ImageStore,
	appIcons *storage.AppIconStore,
	fileIcons *storage.FileIconStore,
	cutoff time.Time,
) (int, int64, error) {
	if db == nil || images == nil {
		return 0, 0, nil
	}
	imageRefs, err := db.ImageFiles(ctx)
	if err != nil {
		return 0, 0, err
	}
	imageFiles, imageBytes, err := images.RemoveUnreferencedBefore(ctx, imageRefs, cutoff)
	if err != nil {
		return imageFiles, imageBytes, err
	}
	if appIcons == nil {
		return imageFiles, imageBytes, nil
	}
	iconRefs, err := db.AppIconFiles(ctx)
	if err != nil {
		return imageFiles, imageBytes, err
	}
	iconFiles, iconBytes, err := appIcons.RemoveUnreferencedBefore(ctx, iconRefs, cutoff)
	if err != nil {
		return imageFiles + iconFiles, imageBytes + iconBytes, err
	}
	if fileIcons == nil {
		return imageFiles + iconFiles, imageBytes + iconBytes, nil
	}
	fileIconRefs, err := db.FileIconFiles(ctx)
	if err != nil {
		return imageFiles + iconFiles, imageBytes + iconBytes, err
	}
	fileIconFiles, fileIconBytes, err := fileIcons.RemoveUnreferencedBefore(ctx, fileIconRefs, cutoff)
	return imageFiles + iconFiles + fileIconFiles, imageBytes + iconBytes + fileIconBytes, err
}
