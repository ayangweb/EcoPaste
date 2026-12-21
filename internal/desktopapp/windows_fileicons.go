//go:build windows

package desktopapp

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/boundedcache"
	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

const (
	windowsFileIconCacheLimit = 512
	windowsDirectoryIconKey   = "<dir>"
	// windowsFileIconFailure distinguishes an extraction failure from a path
	// that was missing on disk and must not poison the type-keyed cache.
	windowsFileIconFailure = "\x00"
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
func (c *windowsFileIconCache) Files(ctx context.Context, files []clipboard.FileReference) {
	if c == nil {
		return
	}
	seen := make(map[string]struct{}, len(files))
	for _, file := range files {
		if ctx.Err() != nil {
			return
		}
		if !file.Exists {
			continue
		}
		key := windowsFileIconCacheKey(file.Path, file.IsDir)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		c.path(ctx, file.Path, file.IsDir, true)
	}
}

// Path returns the cached icon for a path, extracting and persisting one on
// first use. Cached icons remain useful after their source disappears; only
// extraction requires a live path.
func (c *windowsFileIconCache) Path(ctx context.Context, path string, isDir bool) string {
	return c.path(ctx, path, isDir, false)
}

func (c *windowsFileIconCache) path(ctx context.Context, path string, isDir, knownExists bool) string {
	if c == nil || c.store == nil || c.db == nil || path == "" {
		return ""
	}
	if ctx.Err() != nil {
		return ""
	}
	key := windowsFileIconCacheKey(path, isDir)
	if name, ok := c.files.Get(key); ok {
		if name == windowsFileIconFailure {
			return ""
		}
		if path := c.store.ExistingPath(name); path != "" {
			return path
		}
		c.files.Remove(key)
	}
	if name, ok, err := c.db.FileIcon(ctx, key); err == nil && ok {
		if path := c.store.ExistingPath(name); path != "" {
			c.files.Put(key, name)
			return path
		}
	}
	exists := knownExists
	if !exists {
		_, err := os.Stat(path)
		exists = err == nil
	}
	if !exists {
		return ""
	}
	if name := storeWindowsFileIconPNG(c.store, c.load(path), storage.FileIconMaxEdge); name != nil {
		if err := c.db.UpsertFileIcon(ctx, key, *name); err == nil {
			c.files.Put(key, *name)
			return c.iconPath(*name)
		}
	}
	c.files.Put(key, windowsFileIconFailure)
	return ""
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
