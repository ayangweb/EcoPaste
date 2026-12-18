//go:build windows

package desktopapp

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/boundedcache"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

const (
	windowsFileIconCacheLimit = 512
	windowsDirectoryIconKey   = "<dir>"
)

// windowsFileIconCache maps a file type to one cached shell icon. Failed
// lookups stay in memory so scrolling does not ask the shell for the same
// path again.
type windowsFileIconCache struct {
	db    *database.DB
	store *storage.FileIconStore
	load  func(string) []byte
	files *boundedcache.Cache[string, string]
}

func newWindowsFileIconCache(db *database.DB, store *storage.FileIconStore) *windowsFileIconCache {
	return &windowsFileIconCache{
		db:    db,
		store: store,
		load:  windows.FileIconPNG,
		files: boundedcache.New[string, string](windowsFileIconCacheLimit, nil),
	}
}

// Files saves icons at capture time, before their sources can disappear while
// the history panel remains closed.
func (c *windowsFileIconCache) Files(ctx context.Context, paths []string) {
	if c == nil {
		return
	}
	for _, path := range paths {
		if ctx.Err() != nil {
			return
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		c.Path(ctx, path, info.IsDir())
	}
}

// Path returns the cached icon for a path, extracting and persisting one on
// first use. Cached icons remain useful after their source disappears; only
// extraction requires a live path.
func (c *windowsFileIconCache) Path(ctx context.Context, path string, isDir bool) string {
	if c == nil || c.store == nil || c.db == nil || path == "" {
		return ""
	}
	if ctx.Err() != nil {
		return ""
	}
	key := windowsFileIconCacheKey(path, isDir)
	if name, ok := c.files.Get(key); ok {
		if name == "" || c.store.Exists(name) {
			return c.iconPath(name)
		}
		c.files.Remove(key)
	}
	cached, hasCached := "", false
	if name, ok, err := c.db.FileIcon(ctx, key); err == nil && ok && c.store.Exists(name) {
		if c.storedIconCurrent(name) {
			c.files.Put(key, name)
			return c.iconPath(name)
		}
		cached, hasCached = name, true
	}
	if _, err := os.Stat(path); err == nil {
		if name := storeWindowsFileIconPNG(c.store, c.load(path), storage.FileIconMaxEdge); name != nil {
			if err := c.db.UpsertFileIcon(ctx, key, *name); err == nil {
				c.files.Put(key, *name)
				return c.iconPath(*name)
			}
		}
	}
	if hasCached {
		c.files.Put(key, cached)
		return c.iconPath(cached)
	}
	c.files.Put(key, "")
	return ""
}

// storedIconCurrent reports whether the cached PNG matches the full-size icon
// the jumbo shell extractor produces. Icons cached before that change were
// 32x32 and are re-extracted when their source is still available.
func (c *windowsFileIconCache) storedIconCurrent(name string) bool {
	data, err := os.ReadFile(c.store.Path(name))
	if err != nil {
		return false
	}
	width, height := storage.PNGDimensions(data)
	return width == storage.FileIconMaxEdge && height == storage.FileIconMaxEdge
}

func (c *windowsFileIconCache) Clear() {
	if c != nil && c.files != nil {
		c.files.Clear()
	}
}

func (c *windowsFileIconCache) iconPath(name string) string {
	if name == "" {
		return ""
	}
	return c.store.Path(name)
}

func windowsFileIconCacheKey(path string, isDir bool) string {
	if isDir {
		return windowsDirectoryIconKey
	}
	ext := filepath.Ext(path)
	if ext == "" {
		return filepath.Base(path)
	}
	return strings.ToLower(ext)
}

func storeWindowsFileIconPNG(store *storage.FileIconStore, data []byte, maxEdge int) *string {
	if len(data) == 0 || store == nil {
		return nil
	}
	if !storage.IsCanonicalIconPNG(data, maxEdge) {
		if resized, err := storage.DownscalePNG(data, maxEdge); err == nil {
			data = resized
		}
	}
	name, err := store.StorePNG(data)
	if err != nil {
		return nil
	}
	return &name
}
