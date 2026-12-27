package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/boundedcache"
	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

const (
	directoryFileIconKey = "<dir>"
	// fileIconCacheLimit bounds the in-memory result map. Extensionless files
	// are keyed by name, so long-lived sessions could otherwise retain every
	// unique name they ever displayed.
	fileIconCacheLimit = 512
)

// fileIconCache maps a file type to one cached Finder icon. Failed lookups
// are remembered in memory so scrolling does not repeatedly ask AppKit for
// a path that has no usable icon.
type fileIconCache struct {
	db    *database.DB
	store *storage.FileIconStore
	load  func(string) []byte
	files *boundedcache.Cache[string, string]
}

func newFileIconCache(db *database.DB, store *storage.FileIconStore) *fileIconCache {
	return &fileIconCache{
		db:    db,
		store: store,
		load:  macos.FileIconPNG,
		files: boundedcache.New[string, string](fileIconCacheLimit, nil),
	}
}

// Files saves icons at capture time, before their sources can disappear while
// the history panel remains closed.
func (c *fileIconCache) Files(ctx context.Context, files []clipboard.FileReference) {
	if c == nil {
		return
	}
	for _, file := range files {
		if ctx.Err() != nil {
			return
		}
		if !file.Exists {
			continue
		}
		c.path(ctx, file.Path, file.IsDir, true)
	}
}

// Path returns the cached icon for a path, extracting and persisting one
// on first use. Cached icons remain useful after their source disappears;
// only extraction requires a live path to avoid AppKit's generic fallback.
//
// The database and file work runs outside the cache lock: capture and the
// history list resolve icons from different goroutines, and neither should
// wait for the other's PNG encode or disk write. Both writers store the same
// content-addressed icon file, so a duplicate resolution is harmless.
func (c *fileIconCache) Path(ctx context.Context, path string, isDir bool) string {
	return c.path(ctx, path, isDir, false)
}

func (c *fileIconCache) path(ctx context.Context, path string, isDir, knownExists bool) string {
	if c == nil || c.store == nil || c.db == nil || path == "" {
		return ""
	}
	if ctx.Err() != nil {
		return ""
	}
	key := fileIconCacheKey(path, isDir)

	if name, ok := c.files.Get(key); ok {
		if name == "" {
			return ""
		}
		if existing := c.store.ExistingPath(name); existing != "" {
			return existing
		}
		c.files.Remove(key)
	}
	if name, ok, err := c.db.FileIcon(ctx, key); err == nil && ok {
		if existing := c.store.ExistingPath(name); existing != "" {
			c.files.Put(key, name)
			return existing
		}
	}
	if !knownExists {
		if _, err := os.Stat(path); err != nil {
			return ""
		}
	}

	if name := storeIconPNG(c.store, c.load(path), storage.FileIconMaxEdge); name != nil {
		if err := c.db.UpsertFileIcon(ctx, key, *name); err == nil {
			c.files.Put(key, *name)
			return c.iconPath(*name)
		}
	}
	c.files.Put(key, "")
	return ""
}

func (c *fileIconCache) iconPath(name string) string {
	if name == "" {
		return ""
	}
	return c.store.Path(name)
}

func fileIconCacheKey(path string, isDir bool) string {
	if isDir {
		return directoryFileIconKey
	}
	ext := filepath.Ext(path)
	if ext == "" {
		return filepath.Base(path)
	}
	return strings.ToLower(ext)
}
