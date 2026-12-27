package app

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/logging"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/plugin"
	"github.com/ayangweb/EcoPaste/internal/pluginservice"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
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
	pluginsMu     sync.RWMutex
	plugins       *pluginservice.Service

	dataMu sync.Mutex

	backupOverwritePending atomic.Bool
}

func (r *clipboardRuntime) setPluginService(service *pluginservice.Service) {
	r.pluginsMu.Lock()
	r.plugins = service
	r.pluginsMu.Unlock()
}

func (r *clipboardRuntime) pluginService() *pluginservice.Service {
	if r == nil {
		return nil
	}
	r.pluginsMu.RLock()
	defer r.pluginsMu.RUnlock()
	return r.plugins
}

func (r *clipboardRuntime) pluginManager() *plugin.Manager {
	service := r.pluginService()
	if service == nil {
		return nil
	}
	return service.Manager()
}

func (r *clipboardRuntime) Signal() {
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

func (r *clipboardRuntime) capture(ctx context.Context, payload clipboard.Payload, source clipboard.SourceApp) {
	id, captured, deduplicated, err := r.service.CaptureDetailed(ctx, payload, source)
	if err != nil {
		slog.Error("capture clipboard item", "module", "app.clipboard", "error", err)
		return
	}
	if !captured {
		return
	}
	r.sounds.trigger(copySound)
	if service := r.pluginService(); service != nil {
		service.PublishClipboardEvent(payload, "", id)
		if len(payload.PNG) > 0 {
			service.EnqueueOCR(id)
		}
	}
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
	pluginService := newPluginService(paths, db, images, service, runtime.Signal)
	if err := pluginService.Start(ctx); err != nil {
		slog.Error("load plugins", "module", "app.plugins", "error", err)
	}
	runtime.setPluginService(pluginService)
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
		if err := pluginService.Close(); err != nil {
			slog.Warn("close plugins", "module", "app.plugins", "error", err)
		}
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

func newPluginService(paths *storage.Paths, db *database.DB, images *storage.ImageStore, service *clipboard.Service, signal func()) *pluginservice.Service {
	return pluginservice.New(pluginservice.Options{
		Paths:       paths,
		DB:          db,
		Images:      images,
		Clipboard:   service,
		Signal:      signal,
		HostVersion: core.App().Version,
		Notify: func(_ string, notice pluginapi.NotifyParams) {
			kind := macos.NoticeInfo
			switch notice.Kind {
			case pluginapi.NoticeSuccess:
				kind = macos.NoticeSuccess
			case pluginapi.NoticeWarning:
				kind = macos.NoticeWarning
			case pluginapi.NoticeError:
				kind = macos.NoticeError
			}
			showNotice(macos.Notice{Kind: kind, Title: notice.Title, Message: notice.Message})
		},
		Logf: func(format string, args ...any) {
			slog.Warn(fmt.Sprintf(format, args...), "module", "app.plugins")
		},
	})
}
