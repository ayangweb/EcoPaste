package app

import (
	"context"
	"time"

	"github.com/ayangweb/EcoPaste/internal/cachecleanup"
)

// cleanCache removes cached images, app icons, and file icons no history row
// references. It returns how many files and bytes it freed.
func (r *clipboardRuntime) cleanCache(ctx context.Context) (int, int64, error) {
	cutoff := time.Now().Add(-cacheCleanupGracePeriod)
	return cachecleanup.Clean(ctx, r.db, r.images, r.appIcons, r.fileIcons, cutoff)
}
