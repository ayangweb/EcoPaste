//go:build darwin

package macos

import (
	"os"

	"github.com/ayangweb/EcoPaste/internal/boundedcache"
	"github.com/ebitengine/purego/objc"
)

const (
	// thumbnailCacheLimit keeps roughly a page of list thumbnails decoded so
	// scrolling and periodic reloads do not hit the disk for every row.
	thumbnailCacheLimit = 128
	// thumbnailCacheMaxBytes skips unusually large files (for example when a
	// missing thumbnail falls back to the original) to bound decoded memory.
	thumbnailCacheMaxBytes = 512 << 10
)

// thumbnailCache owns one retain per decoded thumbnail.
var thumbnailCache = boundedcache.New[string, objc.ID](thumbnailCacheLimit, releaseCachedImage)

// ClearImageCaches releases decoded list thumbnails and icons after the data
// behind their paths has been replaced.
func ClearImageCaches() {
	thumbnailCache.Clear()
	iconImageCache.Clear()
}

// loadThumbnail returns a cached list thumbnail when possible and otherwise
// loads the file directly. The cache owns one retain per image; callers keep
// using the returned image without releasing it. A cached path is revalidated
// against the filesystem so a deleted image still falls back to the missing
// file row instead of showing stale pixels.
func loadThumbnail(path string) objc.ID {
	if path == "" {
		return 0
	}
	if image, ok := thumbnailCache.Get(path); ok {
		if _, err := os.Stat(path); err == nil {
			return image
		}
		// Drop the stale entry before falling back to the missing-file row.
		thumbnailCache.Remove(path)
		return loadImage(path)
	}

	info, err := os.Stat(path)
	if err != nil || info.Size() > thumbnailCacheMaxBytes {
		return loadImage(path)
	}
	image := objc.ID(class("NSImage")).Send(sel("alloc")).Send(sel("initWithContentsOfFile:"), nsString(path))
	if image == 0 {
		return 0
	}
	thumbnailCache.Put(path, image)
	return image
}
