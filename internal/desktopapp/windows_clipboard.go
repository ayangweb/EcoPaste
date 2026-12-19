//go:build windows

package desktopapp

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/cachecleanup"
	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sound"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

const historyCleanupInterval = 15 * time.Minute

// sendPaste is the native keystroke injection used after hiding the panel;
// tests replace it to verify paste-sound timing without sending input.
var sendPaste = windows.SendPaste

// windowsClipboardSource adapts Win32 clipboard snapshots to the shared
// clipboard package.
type windowsClipboardSource struct {
	icons *windowsAppIconCache
}

func (windowsClipboardSource) ChangeCount() int { return windows.PasteboardChangeCount() }

func (s windowsClipboardSource) Read() (clipboard.Payload, clipboard.SourceApp, error) {
	reading, err := windows.ReadPasteboard()
	if err != nil {
		return clipboard.Payload{}, clipboard.SourceApp{}, err
	}
	id, name := windows.ForegroundApp()
	var iconFile *string
	if s.icons != nil {
		iconFile = s.icons.File(id)
	}
	return clipboard.Payload{
		Text:  reading.Text,
		HTML:  reading.HTML,
		RTF:   reading.RTF,
		PNG:   reading.PNG,
		Files: reading.Files,
	}, clipboard.SourceApp{ID: id, Name: name, IconFile: iconFile}, nil
}

type windowsClipboardWriter struct{}

func (windowsClipboardWriter) Write(payload clipboard.WritePayload) (int, bool, error) {
	before := windows.PasteboardChangeCount()
	err := windows.WritePasteboard(windows.WriteContent{
		Text:     payload.Text,
		HTML:     payload.HTML,
		RTF:      payload.RTF,
		ImagePNG: payload.PNG,
		Files:    payload.Files,
	})
	changeCount := windows.PasteboardChangeCount()
	return changeCount, changeCount != before, err
}

type windowsClipboardRuntime struct {
	service *clipboard.Service
	watcher *clipboard.Watcher
	store   *settings.Store
	changed chan struct{}
	sounds  atomic.Pointer[windowsSounds]
	dataMu  sync.Mutex

	appIcons  *storage.AppIconStore
	fileIcons *storage.FileIconStore
	cacheNow  func() time.Time

	cancel           context.CancelFunc
	done             <-chan struct{}
	cleanupDone      <-chan struct{}
	cacheCleanupDone <-chan struct{}
	once             sync.Once
}

func newWindowsClipboardRuntime(
	db *database.DB,
	images *storage.ImageStore,
	store *settings.Store,
	policy *sourceapp.Policy,
	source clipboard.Source,
	writer clipboard.Writer,
	interval time.Duration,
	cleanupInterval time.Duration,
	fileIconCache *windowsFileIconCache,
	appIcons *storage.AppIconStore,
	fileIcons *storage.FileIconStore,
) *windowsClipboardRuntime {
	changed := make(chan struct{}, 1)
	guard := clipboard.NewGuard()
	service := &clipboard.Service{
		DB:         db,
		Images:     images,
		Settings:   func() settings.Clipboard { return store.Snapshot().Clipboard },
		SourceApps: policy,
		Guard:      guard,
		Writer:     writer,
	}
	if fileIconCache != nil {
		service.CacheFileIcons = fileIconCache.Files
	}
	ctx, cancel := context.WithCancel(context.Background())
	runtime := &windowsClipboardRuntime{
		service:   service,
		store:     store,
		changed:   changed,
		appIcons:  appIcons,
		fileIcons: fileIcons,
		cacheNow:  time.Now,
		cancel:    cancel,
	}
	runtime.watcher = &clipboard.Watcher{
		Source:   source,
		Interval: interval,
		Guard:    guard,
		Capture:  runtime.capture,
	}
	runtime.done = runtime.watcher.Start(ctx)
	runtime.cleanupDone = clipboard.StartCleanupLoop(ctx, service, store, cleanupInterval, time.Now, runtime.signal, func(run func()) {
		runtime.dataMu.Lock()
		defer runtime.dataMu.Unlock()
		run()
	})
	runtime.cacheCleanupDone = startWindowsCacheCleanupLoop(ctx, runtime, cachecleanup.Interval)
	return runtime
}

// startWindowsCacheCleanupLoop sweeps unreferenced cached images and icons at
// startup and then on every interval, serialized with data replacement.
func startWindowsCacheCleanupLoop(ctx context.Context, runtime *windowsClipboardRuntime, interval time.Duration) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		run := func() {
			if ctx.Err() != nil {
				return
			}
			runtime.dataMu.Lock()
			_, _, err := runtime.cleanCache(ctx)
			runtime.dataMu.Unlock()
			if err != nil && ctx.Err() == nil {
				slog.Error("clean clipboard cache", "module", "desktopapp.cache_cleanup", "error", err)
			}
		}
		run()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
	return done
}

// cleanCache removes images, app icons, and file icons no history row
// references. The caller holds dataMu when data can be replaced concurrently.
func (r *windowsClipboardRuntime) cleanCache(ctx context.Context) (int, int64, error) {
	if r == nil || r.service == nil {
		return 0, 0, nil
	}
	now := r.cacheNow
	if now == nil {
		now = time.Now
	}
	return cachecleanup.Clean(ctx, r.service.DB, r.service.Images, r.appIcons, r.fileIcons, now().Add(-cachecleanup.GracePeriod))
}

func (r *windowsClipboardRuntime) signal() {
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

func (r *windowsClipboardRuntime) setSounds(sounds *windowsSounds) {
	if r != nil {
		r.sounds.Store(sounds)
	}
}

func (r *windowsClipboardRuntime) triggerSound(event sound.Event) {
	if r == nil {
		return
	}
	if sounds := r.sounds.Load(); sounds != nil {
		sounds.trigger(event)
	}
}

func (r *windowsClipboardRuntime) capture(ctx context.Context, payload clipboard.Payload, source clipboard.SourceApp) {
	r.dataMu.Lock()
	_, captured, deduplicated, err := r.service.CaptureDetailed(ctx, payload, source)
	r.dataMu.Unlock()
	if err != nil {
		slog.Error("capture clipboard item", "module", "desktopapp.clipboard", "error", err)
		return
	}
	if !captured {
		return
	}
	r.triggerSound(sound.Copy)
	// Favorites and explicit sorts refresh on deduplication; newest-first
	// lists do not move when an existing row is reused.
	sortOrder := r.store.Snapshot().Clipboard.Content.Sort
	if !deduplicated || sortOrder == settings.SortUpdatedAt || sortOrder == settings.SortUseCount {
		r.signal()
	}
}

// hideAndPaste hides the panel so Windows returns focus to the previous
// application, then injects Ctrl+V after the focus transition settles. A
// failed injection restores the panel so the UI can show the reason instead of
// leaving the user without feedback.
func hideAndPaste(ctx context.Context, app *core.Scope, hide func(), restore func(), pasted func()) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	hidden := make(chan struct{})
	app.Post(func() {
		if hide != nil {
			hide()
		}
		close(hidden)
	})
	select {
	case <-hidden:
	case <-ctx.Done():
		return ctx.Err()
	}
	timer := time.NewTimer(120 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := sendPaste(); err != nil {
		slog.Error("paste into foreground app", "module", "desktopapp.clipboard", "error", err)
		if restore != nil {
			restore()
		}
		return fmt.Errorf("paste into foreground app: %w", err)
	}
	if pasted != nil {
		pasted()
	}
	return nil
}

func (r *windowsClipboardRuntime) stop() {
	if r == nil {
		return
	}
	r.once.Do(func() {
		r.cancel()
		for _, done := range []<-chan struct{}{r.done, r.cleanupDone, r.cacheCleanupDone} {
			if done == nil {
				continue
			}
			timer := time.NewTimer(500 * time.Millisecond)
			select {
			case <-done:
			case <-timer.C:
			}
			timer.Stop()
		}
	})
}
