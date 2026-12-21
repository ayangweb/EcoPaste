//go:build windows

package desktopapp

import (
	"os"
	"time"

	"github.com/ayangweb/EcoPaste/internal/boundedcache"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

const fileImageSizeCacheLimit = 256

type fileImageSize struct {
	size          int64
	modified      time.Time
	width, height int
}

// fileImageSizeCache memoizes image headers read from user files. History pages
// are rebuilt on every update, so decoding the same image file each time would
// repeat disk opens even though the file rarely changes.
type fileImageSizeCache struct {
	decode  func(string) (int, int, bool)
	entries *boundedcache.Cache[string, fileImageSize]
}

func newFileImageSizeCache() *fileImageSizeCache {
	return &fileImageSizeCache{
		decode:  storage.ImagePixelSize,
		entries: boundedcache.New[string, fileImageSize](fileImageSizeCacheLimit, nil),
	}
}

func (h *windowsHistory) cachedImageSize(path string) (int, int, bool) {
	h.imageSizesOnce.Do(func() {
		h.imageSizes = newFileImageSizeCache()
	})
	return h.imageSizes.Size(path)
}

func (c *fileImageSizeCache) Size(path string) (int, int, bool) {
	info, err := os.Stat(path)
	if err != nil {
		c.entries.Remove(path)
		return 0, 0, false
	}
	if cached, ok := c.entries.Get(path); ok && cached.size == info.Size() && cached.modified.Equal(info.ModTime()) {
		return cached.width, cached.height, true
	}
	width, height, ok := c.decode(path)
	if !ok {
		c.entries.Remove(path)
		return 0, 0, false
	}
	c.entries.Put(path, fileImageSize{
		size:     info.Size(),
		modified: info.ModTime(),
		width:    width,
		height:   height,
	})
	return width, height, true
}
