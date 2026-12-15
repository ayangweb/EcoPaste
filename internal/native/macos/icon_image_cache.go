package macos

import (
	"github.com/ayangweb/EcoPaste/internal/boundedcache"
	"github.com/ebitengine/purego/objc"
)

// iconImageCacheLimit bounds how many app and file icons stay decoded while
// the panel scrolls. Icon files are named by content hash, so a cached path
// never changes content; clipboard content images are not cached here.
const iconImageCacheLimit = 256

// iconImageCache owns one retain per cached NSImage and releases the oldest
// entry past the limit.
var iconImageCache = boundedcache.New[string, objc.ID](iconImageCacheLimit, releaseCachedImage)

// loadIconImage loads a small immutable icon once and returns the same
// NSImage to every row and settings view that references it.
func loadIconImage(path string) objc.ID {
	if path == "" {
		return 0
	}
	if image, ok := iconImageCache.Get(path); ok {
		return image
	}
	image := objc.ID(class("NSImage")).Send(sel("alloc")).Send(sel("initWithContentsOfFile:"), nsString(path))
	if image == 0 {
		return 0
	}
	iconImageCache.Put(path, image)
	return image
}

// releaseCachedImage drops the cache's retain on an evicted image.
func releaseCachedImage(_ string, image objc.ID) {
	if image != 0 {
		image.Send(sel("release"))
	}
}
