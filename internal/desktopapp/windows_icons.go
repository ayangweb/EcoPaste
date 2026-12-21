//go:build windows

package desktopapp

import (
	"github.com/ayangweb/EcoPaste/internal/boundedcache"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// windowsAppIconCacheLimit bounds how many executable paths stay in memory;
// stored icon files remain on disk and are rewritten from the same content.
const windowsAppIconCacheLimit = 256

// windowsAppIconCache extracts an application's icon once per executable path
// and stores it in the app icon directory. Missing icons are cached as nil so
// a file without icon resources is not parsed on every clipboard change.
type windowsAppIconCache struct {
	store *storage.AppIconStore
	load  func(string) []byte
	files *boundedcache.Cache[string, *string]
}

func newWindowsAppIconCache(store *storage.AppIconStore) *windowsAppIconCache {
	return &windowsAppIconCache{
		store: store,
		load:  windows.AppIconPNG,
		files: boundedcache.New[string, *string](windowsAppIconCacheLimit, nil),
	}
}

func (c *windowsAppIconCache) File(path string) *string {
	if c == nil || c.store == nil || path == "" {
		return nil
	}
	if file, ok := c.files.Get(path); ok {
		if file == nil {
			return nil
		}
		if c.store.ExistingPath(*file) != "" {
			return file
		}
		c.files.Remove(path)
	}
	var file *string
	if data := c.load(path); len(data) > 0 {
		if name, err := c.store.StorePNG(data); err == nil {
			file = &name
		}
	}
	c.files.Put(path, file)
	return file
}
