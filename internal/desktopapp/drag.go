package desktopapp

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

const (
	dragFileMaxAge     = time.Hour
	dragCacheLimit     = 256
	dragStoreCleanSpan = dragFileMaxAge / 2
)

// dragState caches the files each history row offers for an OS drag so row
// rerenders do not restage text files on every frame.
type dragState struct {
	mu      sync.Mutex
	store   *storage.DragStore
	cache   map[string][]string
	cleaned time.Time
}

// resolveDragFiles resolves what a desktop row drag carries. NSGo's desktop
// drag publishes file paths, so file entries pass their existing files, image
// entries pass the stored PNG, and text entries stage a UTF-8 text file.
func (d *dragState) resolve(
	ctx context.Context,
	id string,
	findEntry func(context.Context, string) (*database.Item, error),
	images *storage.ImageStore,
) ([]string, error) {
	if strings.TrimSpace(id) == "" {
		return nil, i18n.Error(i18n.HistoryItemMissing)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if cached, ok := d.cache[id]; ok {
		if len(cached) == 0 {
			return nil, nil
		}
		if dragPathsExist(cached) {
			return append([]string(nil), cached...), nil
		}
		delete(d.cache, id)
	}
	entry, err := findEntry(ctx, id)
	if err != nil {
		return nil, err
	}
	var paths []string
	switch entry.Kind {
	case database.KindFiles:
		paths = existingDragPaths(clipboard.DecodeFiles(entry.Content))
	case database.KindImage:
		if images != nil {
			origin := images.OriginPath(entry.Content)
			data, err := images.Read(entry.Content)
			if err != nil || len(data) == 0 {
				if info, statErr := os.Stat(origin); statErr == nil && !info.IsDir() {
					paths = []string{origin}
				}
				break
			}
			now := time.Now()
			name := fmt.Sprintf("%s %s.png", i18n.T(i18n.KindImage), now.Local().Format("2006-01-02 15.04.05"))
			staged, stageErr := d.stageLocked(now, name, data)
			if stageErr != nil {
				slog.Warn("stage drag image", "module", "desktopapp.drag", "error", stageErr)
				if info, statErr := os.Stat(origin); statErr == nil && !info.IsDir() {
					paths = []string{origin}
				}
				break
			}
			paths = []string{staged}
		}
	case database.KindText:
		text := entry.Content
		if entry.SearchText != nil && *entry.SearchText != "" {
			text = *entry.SearchText
		}
		if text != "" {
			staged, err := d.stageTextLocked([]byte(text))
			if err != nil {
				return nil, err
			}
			paths = []string{staged}
		}
	}
	if d.cache == nil || len(d.cache) >= dragCacheLimit {
		d.cache = map[string][]string{}
	}
	d.cache[id] = append([]string(nil), paths...)
	return paths, nil
}

func (d *dragState) stageTextLocked(data []byte) (string, error) {
	now := time.Now()
	name := fmt.Sprintf("%s %s.txt", i18n.T(i18n.KindText), now.Local().Format("2006-01-02 15.04.05"))
	return d.stageLocked(now, name, data)
}

func (d *dragState) stageLocked(now time.Time, name string, data []byte) (string, error) {
	if d.store == nil {
		d.store = storage.NewDragStore(storage.DragRoot())
	}
	if d.cleaned.IsZero() || now.Sub(d.cleaned) >= dragStoreCleanSpan {
		if _, err := d.store.RemoveStale(now, dragFileMaxAge); err != nil {
			slog.Warn("clean stale drag files", "module", "desktopapp.drag", "error", err)
		}
		d.cleaned = now
	}
	return d.store.Write(name, data)
}

func existingDragPaths(paths []string) []string {
	existing := make([]string, 0, len(paths))
	for _, raw := range paths {
		path := strings.TrimSpace(raw)
		if path == "" {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			existing = append(existing, path)
		}
	}
	return existing
}

func dragPathsExist(paths []string) bool {
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			return false
		}
	}
	return true
}
