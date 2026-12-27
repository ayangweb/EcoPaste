package app

import (
	"context"
	"log/slog"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/logging"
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
	store         *settings.Store
	windowState   *storage.WindowState
	logger        *logging.Logger
	instanceLock  *instanceLock
	apps          *appRegistry
	sourceApps    *sourceapp.Policy
	watcher       *clipboard.Watcher
	sounds        *soundPlayer
	changed       chan struct{}

	dataMu sync.Mutex

	pruneMu        sync.Mutex
	onPrune        func()
	onDataReloaded func()

	backupOverwritePending atomic.Bool
}

// setOnPrune installs the callback that reconciles item shortcuts after the
// cleanup loop removes history rows.
func (r *clipboardRuntime) setOnPrune(fn func()) {
	r.pruneMu.Lock()
	r.onPrune = fn
	r.pruneMu.Unlock()
}

func (r *clipboardRuntime) notifyPrune() {
	r.pruneMu.Lock()
	fn := r.onPrune
	r.pruneMu.Unlock()
	if fn != nil {
		fn()
	}
}

func (r *clipboardRuntime) setOnDataReloaded(fn func()) {
	r.pruneMu.Lock()
	r.onDataReloaded = fn
	r.pruneMu.Unlock()
}

func (r *clipboardRuntime) notifyDataReloaded() {
	r.pruneMu.Lock()
	fn := r.onDataReloaded
	r.pruneMu.Unlock()
	if fn != nil {
		fn()
	}
}

func (r *clipboardRuntime) Signal() {
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

func (r *clipboardRuntime) capture(ctx context.Context, payload clipboard.Payload, source clipboard.SourceApp) {
	_, captured, deduplicated, err := r.service.CaptureDetailed(ctx, payload, source)
	if err != nil {
		slog.Error("capture clipboard item", "module", "app.clipboard", "error", err)
		return
	}
	if !captured {
		return
	}
	r.sounds.trigger(copySound)
	slog.Debug("captured clipboard item", "module", "app.clipboard")
	if shouldRefreshHistory(r.store.Snapshot().Clipboard.Content.Sort, deduplicated) {
		r.Signal()
	}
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
	fileIcons := storage.NewFileIconStore(paths.Resources)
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
	// Capture the owner on the graph once; workers must not ask Scope.Context
	// for whichever computation happens to be active when they run.
	ctx, cancel := context.WithCancel(app.Context())
	runtime := &clipboardRuntime{
		ctx: ctx, db: db, service: service, images: images, drag: drag, appIcons: appIcons,
		fileIcons: fileIcons, fileIconCache: fileIconCache, paths: paths,
		store: store, apps: registry, sourceApps: sourceApps, changed: changed,
		sounds: newSoundPlayer(app),
	}
	runtime.sounds.configure(store.Snapshot().Clipboard.Sounds, paths.Resources, false)
	runtime.watcher = &clipboard.Watcher{
		Source:  pasteboardSource{icons: iconCache},
		Guard:   service.Guard,
		Capture: runtime.capture,
	}
	done := make(chan struct{})
	go func() {
		runtime.watcher.Run(ctx)
		close(done)
	}()
	cleanupDone := startCleanup(ctx, runtime, store)
	cacheCleanupDone := startCacheCleanup(ctx, runtime)
	app.OnQuit(func(context.Context) {
		cancel()
		timer := time.NewTimer(150 * time.Millisecond)
		select {
		case <-done:
		case <-timer.C:
		}
		timer.Stop()
		<-cleanupDone
		<-cacheCleanupDone
		db.Close()
	})
	return runtime, nil
}
