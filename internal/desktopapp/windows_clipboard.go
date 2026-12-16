//go:build windows

package desktopapp

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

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

	cancel context.CancelFunc
	done   <-chan struct{}
	once   sync.Once
}

func newWindowsClipboardRuntime(
	db *database.DB,
	images *storage.ImageStore,
	store *settings.Store,
	policy *sourceapp.Policy,
	source clipboard.Source,
	writer clipboard.Writer,
	interval time.Duration,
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
	ctx, cancel := context.WithCancel(context.Background())
	runtime := &windowsClipboardRuntime{
		service: service,
		store:   store,
		changed: changed,
		cancel:  cancel,
	}
	runtime.watcher = &clipboard.Watcher{
		Source:   source,
		Interval: interval,
		Guard:    guard,
		Capture:  runtime.capture,
	}
	runtime.done = runtime.watcher.Start(ctx)
	return runtime
}

func (r *windowsClipboardRuntime) capture(ctx context.Context, payload clipboard.Payload, source clipboard.SourceApp) {
	_, captured, deduplicated, err := r.service.CaptureDetailed(ctx, payload, source)
	if err != nil {
		slog.Error("capture clipboard item", "module", "desktopapp.clipboard", "error", err)
		return
	}
	if !captured {
		return
	}
	// Favorites and explicit sorts refresh on deduplication; newest-first
	// lists do not move when an existing row is reused.
	sortOrder := r.store.Snapshot().Clipboard.Content.Sort
	if !deduplicated || sortOrder == settings.SortUpdatedAt || sortOrder == settings.SortUseCount {
		select {
		case r.changed <- struct{}{}:
		default:
		}
	}
}

// hideAndPaste hides the panel so Windows returns focus to the previous
// application, then injects Ctrl+V after the focus transition settles.
func hideAndPaste(app *core.Scope, hide func()) {
	app.Post(func() {
		if hide != nil {
			hide()
		}
		go func() {
			time.Sleep(120 * time.Millisecond)
			if err := windows.SendPaste(); err != nil {
				slog.Error("paste into foreground app", "module", "desktopapp.clipboard", "error", err)
			}
		}()
	})
}

func (r *windowsClipboardRuntime) stop() {
	if r == nil {
		return
	}
	r.once.Do(func() {
		r.cancel()
		select {
		case <-r.done:
		case <-time.After(500 * time.Millisecond):
		}
	})
}
