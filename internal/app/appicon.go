package app

import (
	"github.com/ayangweb/EcoPaste/internal/boundedcache"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// appIconCacheLimit bounds how many resolved bundle identifiers stay in
// memory; the stored icon files remain available and are reloaded by key.
const appIconCacheLimit = 256

// appIconCache resolves an application icon once and stores it in the app
// icon directory. Missing icons are cached as nil so a failed AppKit lookup
// does not repeat on every pasteboard change.
type appIconCache struct {
	store    *storage.AppIconStore
	load     func(string) []byte
	loadPath func(string) []byte
	files    *boundedcache.Cache[string, *string]
}

func newAppIconCache(store *storage.AppIconStore) *appIconCache {
	return &appIconCache{
		store:    store,
		load:     macos.AppIconPNG,
		loadPath: macos.AppIconForPath,
		files:    boundedcache.New[string, *string](appIconCacheLimit, nil),
	}
}

func (c *appIconCache) File(bundleID string) *string {
	if c == nil || c.store == nil || bundleID == "" {
		return nil
	}
	if file, ok := c.files.Get(bundleID); ok {
		return file
	}
	// Resolve outside the cache so one slow AppKit lookup does not hold up
	// another bundle identifier; a repeated resolution writes the same
	// content-addressed icon file.
	file := storeIconPNG(c.store, c.load(bundleID), storage.AppIconMaxEdge)
	c.files.Put(bundleID, file)
	return file
}

// FileAtPath resolves an icon for an application that may not be running, using
// its bundle path. The result is cached under the bundle identifier.
func (c *appIconCache) FileAtPath(bundleID, path string) *string {
	if c == nil || c.store == nil || c.loadPath == nil || bundleID == "" || path == "" {
		return nil
	}
	if file, ok := c.files.Get(bundleID); ok {
		return file
	}
	file := storeIconPNG(c.store, c.loadPath(path), storage.AppIconMaxEdge)
	c.files.Put(bundleID, file)
	return file
}

// Forget drops one bundle identifier so the next lookup resolves it again.
func (c *appIconCache) Forget(bundleID string) {
	if c == nil {
		return
	}
	c.files.Remove(bundleID)
}
