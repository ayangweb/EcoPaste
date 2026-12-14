package app

import (
	"context"
	"log/slog"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

type clipboardRuntime struct {
	ctx           context.Context
	db            *database.DB
	service       *clipboard.Service
	images        *storage.ImageStore
	drag          *storage.DragStore
	appIcons      *storage.AppIconStore
	fileIcons     *storage.FileIconStore
	fileIconCache *fileIconCache
	paths         *storage.Paths
	apps          *appRegistry
	sourceApps    *sourceapp.Policy
	watcher       *clipboard.Watcher
	changed       chan struct{}

	backupOverwritePending atomic.Bool
}

func (r *clipboardRuntime) Signal() {
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

// readClipboard captures what is on the pasteboard now, even while the
// automatic watcher is paused.
func (r *clipboardRuntime) readClipboard(ctx context.Context) error {
	_, err := r.watcher.Poll(ctx, true)
	return err
}

// clearHistory removes all rows, including or excluding protected items,
// and refreshes the panel.
func (r *clipboardRuntime) clearHistory(ctx context.Context, all bool) error {
	if r == nil {
		return clipboardServiceDown()
	}
	if _, err := r.service.Clear(ctx, all, all); err != nil {
		return err
	}
	r.Signal()
	return nil
}

// clipboardServiceDown reports the error settings actions return when the
// clipboard runtime never started.
func clipboardServiceDown() error {
	return i18n.Error(i18n.ClipboardServiceDown)
}

// runWithTimeout runs fn against rt on a bounded context, failing fast when
// the clipboard runtime is unavailable.
func runWithTimeout(rt *clipboardRuntime, timeout time.Duration, fn func(context.Context, *clipboardRuntime) error) error {
	if rt == nil {
		return clipboardServiceDown()
	}
	ctx, cancel := context.WithTimeout(rt.ctx, timeout)
	defer cancel()
	return fn(ctx, rt)
}

// runWithTimeoutValue is runWithTimeout for actions that return a value.
func runWithTimeoutValue[T any](rt *clipboardRuntime, timeout time.Duration, fn func(context.Context, *clipboardRuntime) (T, error)) (T, error) {
	if rt == nil {
		return *new(T), clipboardServiceDown()
	}
	ctx, cancel := context.WithTimeout(rt.ctx, timeout)
	defer cancel()
	return fn(ctx, rt)
}

func startClipboard(app *core.Scope, paths *storage.Paths, store *settings.Store) (*clipboardRuntime, error) {
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		return nil, err
	}
	images := storage.NewImageStore(paths.Resources)
	drag := storage.NewDragStore(storage.DragRoot())
	appIcons := storage.NewAppIconStore(paths.Resources)
	pruneIcons(context.Background(), "app icons", db.AppIconFiles, appIcons.RemoveUnreferenced)
	fileIcons := storage.NewFileIconStore(paths.Resources)
	pruneIcons(context.Background(), "file icons", db.FileIconFiles, fileIcons.RemoveUnreferenced)
	iconCache := newAppIconCache(appIcons)
	sourceApps, err := loadSourceAppPolicy(context.Background(), db)
	if err != nil {
		db.Close()
		return nil, err
	}
	registry := newAppRegistry(db, appIcons, iconCache, sourceApps, core.App().ID)
	fileIconCache := newFileIconCache(db, fileIcons)
	changed := make(chan struct{}, 1)
	service := &clipboard.Service{
		DB:             db,
		Images:         images,
		Settings:       func() settings.Clipboard { return store.Snapshot().Clipboard },
		SourceApps:     sourceApps,
		Guard:          clipboard.NewGuard(),
		Writer:         pasteboardWriter{},
		CacheFileIcons: fileIconCache.Files,
	}
	watcher := &clipboard.Watcher{
		Source: pasteboardSource{icons: iconCache},
		Guard:  service.Guard,
		Capture: func(ctx context.Context, payload clipboard.Payload, source clipboard.SourceApp) {
			_, captured, deduplicated, err := service.CaptureDetailed(ctx, payload, source)
			if err != nil {
				slog.Error("capture clipboard item", "module", "app.clipboard", "error", err)
			} else if captured {
				slog.Debug("captured clipboard item", "module", "app.clipboard")
				if shouldRefreshHistory(store.Snapshot().Clipboard.Content.Sort, deduplicated) {
					select {
					case changed <- struct{}{}:
					default:
					}
				}
			}
		},
	}
	// Capture the owner on the graph once; workers must not ask Scope.Context
	// for whichever computation happens to be active when they run.
	ctx, cancel := context.WithCancel(app.Context())
	done := make(chan struct{})
	go func() {
		watcher.Run(ctx)
		close(done)
	}()
	runtime := &clipboardRuntime{
		ctx: ctx, db: db, service: service, images: images, drag: drag, appIcons: appIcons,
		fileIcons: fileIcons, fileIconCache: fileIconCache, paths: paths,
		apps: registry, sourceApps: sourceApps, watcher: watcher, changed: changed,
	}
	cleanupDone := startCleanup(ctx, runtime, store)
	app.OnQuit(func(context.Context) {
		cancel()
		select {
		case <-done:
		case <-time.After(150 * time.Millisecond):
		}
		<-cleanupDone
		db.Close()
	})
	return runtime, nil
}

// pruneIcons removes cached icons no history item references anymore.
func pruneIcons(ctx context.Context, label string, referenced func(context.Context) (map[string]struct{}, error), purge func(context.Context, map[string]struct{}) (int, int64, error)) {
	keep, err := referenced(ctx)
	if err != nil {
		slog.Error("list cached icon references", "module", "app.storage", "kind", label, "error", err)
		return
	}
	if _, _, err := purge(ctx, keep); err != nil {
		slog.Error("clean unreferenced icons", "module", "app.storage", "kind", label, "error", err)
	}
}
