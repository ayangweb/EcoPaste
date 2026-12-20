//go:build windows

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

// DragFiles resolves what a Windows row drag carries. NSGo's desktop drag
// publishes file paths, so file entries pass their existing files, image
// entries pass the stored PNG, and text entries stage a UTF-8 text file.
func (h *windowsHistory) DragFiles(ctx context.Context, id string) ([]string, error) {
	if strings.TrimSpace(id) == "" {
		return nil, i18n.Error(i18n.HistoryItemMissing)
	}
	h.drag.mu.Lock()
	defer h.drag.mu.Unlock()
	if cached, ok := h.drag.cache[id]; ok {
		if len(cached) == 0 {
			return nil, nil
		}
		if dragPathsExist(cached) {
			return append([]string(nil), cached...), nil
		}
		delete(h.drag.cache, id)
	}
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return nil, err
	}
	var paths []string
	switch entry.Kind {
	case database.KindFiles:
		paths = existingDragPaths(clipboard.DecodeFiles(entry.Content))
	case database.KindImage:
		if h.images != nil {
			origin := h.images.OriginPath(entry.Content)
			data, err := h.images.Read(entry.Content)
			if err != nil || len(data) == 0 {
				if info, statErr := os.Stat(origin); statErr == nil && !info.IsDir() {
					paths = []string{origin}
				}
				break
			}
			now := time.Now()
			name := fmt.Sprintf("%s %s.png", i18n.T(i18n.KindImage), now.Local().Format("2006-01-02 15.04.05"))
			staged, stageErr := h.stageDragLocked(now, name, data)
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
			staged, err := h.stageDragTextLocked([]byte(text))
			if err != nil {
				return nil, err
			}
			paths = []string{staged}
		}
	}
	if h.drag.cache == nil || len(h.drag.cache) >= dragCacheLimit {
		h.drag.cache = map[string][]string{}
	}
	h.drag.cache[id] = append([]string(nil), paths...)
	return paths, nil
}

func (h *windowsHistory) stageDragTextLocked(data []byte) (string, error) {
	now := time.Now()
	name := fmt.Sprintf("%s %s.txt", i18n.T(i18n.KindText), now.Local().Format("2006-01-02 15.04.05"))
	return h.stageDragLocked(now, name, data)
}

func (h *windowsHistory) stageDragLocked(now time.Time, name string, data []byte) (string, error) {
	if h.drag.store == nil {
		h.drag.store = storage.NewDragStore(storage.DragRoot())
	}
	if h.drag.cleaned.IsZero() || now.Sub(h.drag.cleaned) >= dragStoreCleanSpan {
		if _, err := h.drag.store.RemoveStale(now, dragFileMaxAge); err != nil {
			slog.Warn("clean stale drag files", "module", "desktopapp.drag", "error", err)
		}
		h.drag.cleaned = now
	}
	return h.drag.store.Write(name, data)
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
