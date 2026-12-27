//go:build linux

package desktopapp

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/boundedcache"
	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

const (
	linuxAppIconCacheLimit  = 256
	linuxFileIconCacheLimit = 512
	linuxDirectoryIconKey   = "<dir>"
	linuxFileIconPathPrefix = "path:"
	// linuxFileIconFailure marks an unresolved per-path icon in memory so a
	// missing extensionless file is not resolved on every panel refresh.
	linuxFileIconFailure = "\x00"
)

type linuxPNGStore interface {
	StorePNG([]byte) (string, error)
}

func storeLinuxIconPNG(store linuxPNGStore, data []byte, maxEdge int) *string {
	if store == nil || len(data) == 0 {
		return nil
	}
	if !storage.IsCanonicalIconPNG(data, maxEdge) {
		resized, err := storage.DownscalePNG(data, maxEdge)
		if err != nil {
			return nil
		}
		data = resized
	}
	name, err := store.StorePNG(data)
	if err != nil {
		return nil
	}
	return &name
}

// linuxAppIconCache resolves one source application's icon once and stores
// its PNG in the app icon store. Missing icons are cached as nil.
type linuxAppIconCache struct {
	store   *storage.AppIconStore
	resolve func(id, name string, pid int) []byte
	files   *boundedcache.Cache[string, *string]
}

func newLinuxAppIconCache(store *storage.AppIconStore, resolver *linuxIconResolver) *linuxAppIconCache {
	cache := &linuxAppIconCache{
		store: store,
		files: boundedcache.New[string, *string](linuxAppIconCacheLimit, nil),
	}
	if resolver != nil {
		cache.resolve = resolver.AppIcon
	}
	return cache
}

func (c *linuxAppIconCache) File(id, name string, pid int) *string {
	if c == nil || c.store == nil {
		return nil
	}
	key := linuxAppIconCacheKey(id, name)
	if key == "" {
		return nil
	}
	if file, ok := c.files.Get(key); ok {
		if file == nil {
			return nil
		}
		if c.store.ExistingPath(*file) != "" {
			return file
		}
		c.files.Remove(key)
	}
	var data []byte
	if c.resolve != nil {
		data = c.resolve(id, name, pid)
	}
	file := storeLinuxIconPNG(c.store, data, storage.AppIconMaxEdge)
	c.files.Put(key, file)
	return file
}

func (c *linuxAppIconCache) Clear() {
	if c != nil && c.files != nil {
		c.files.Clear()
	}
}

func linuxAppIconCacheKey(id, name string) string {
	key := strings.ToLower(strings.TrimSpace(id))
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(name))
	}
	return key
}

// linuxFileIconCache maps a directory or file extension to one XDG theme icon
// stored in the file icon store and the file_type_icons table.
type linuxFileIconCache struct {
	db      *database.DB
	store   *storage.FileIconStore
	resolve func(path string, isDir bool) []byte
	files   *boundedcache.Cache[string, string]
}

func newLinuxFileIconCache(db *database.DB, store *storage.FileIconStore, resolver *linuxIconResolver) *linuxFileIconCache {
	cache := &linuxFileIconCache{
		db:    db,
		store: store,
		files: boundedcache.New[string, string](linuxFileIconCacheLimit, nil),
	}
	if resolver != nil {
		cache.resolve = resolver.FileIcon
	}
	return cache
}

// Files caches icons at capture time, before source files can disappear while
// the history panel stays closed.
func (c *linuxFileIconCache) Files(ctx context.Context, files []clipboard.FileReference) {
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
		key := linuxFileIconCacheKey(file.Path, file.IsDir)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		c.path(ctx, file.Path, file.IsDir, true)
	}
}

func (c *linuxFileIconCache) Path(ctx context.Context, path string, isDir bool) string {
	return c.path(ctx, path, isDir, false)
}

func (c *linuxFileIconCache) path(ctx context.Context, path string, isDir, knownExists bool) string {
	if c == nil || c.db == nil || c.store == nil || path == "" || ctx.Err() != nil {
		return ""
	}
	key := linuxFileIconCacheKey(path, isDir)
	if name, ok := c.files.Get(key); ok {
		if name == linuxFileIconFailure {
			return ""
		}
		if cached := c.store.ExistingPath(name); cached != "" {
			return cached
		}
		c.files.Remove(key)
	}
	if name, ok, err := c.db.FileIcon(ctx, key); err == nil && ok {
		if cached := c.store.ExistingPath(name); cached != "" {
			c.files.Put(key, name)
			return cached
		}
	}
	exists := knownExists
	if !exists {
		if _, err := os.Stat(path); err == nil {
			exists = true
		}
	}
	if !exists {
		return ""
	}
	var data []byte
	if c.resolve != nil {
		data = c.resolve(path, isDir)
	}
	if name := storeLinuxIconPNG(c.store, data, storage.FileIconMaxEdge); name != nil {
		if err := c.db.UpsertFileIcon(ctx, key, *name); err == nil {
			c.files.Put(key, *name)
			return c.store.Path(*name)
		}
	}
	if strings.HasPrefix(key, linuxFileIconPathPrefix) {
		c.files.Put(key, linuxFileIconFailure)
	}
	return ""
}

func (c *linuxFileIconCache) Clear() {
	if c != nil && c.files != nil {
		c.files.Clear()
	}
}

func linuxFileIconCacheKey(path string, isDir bool) string {
	if isDir {
		return linuxDirectoryIconKey
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext == "" {
		return linuxFileIconPathPrefix + strings.ToLower(filepath.Clean(path))
	}
	return ext
}
