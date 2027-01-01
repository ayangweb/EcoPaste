//go:build linux

package desktopapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log/slog"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/cachecleanup"
	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/linux"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sound"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	historyCleanupInterval     = 15 * time.Minute
	linuxClipboardPollInterval = 100 * time.Millisecond
	linuxClipboardReadTimeout  = 3 * time.Second
	linuxClipboardWriteTimeout = 2 * time.Second
)

// linuxClipboardRuntime captures Linux clipboard changes. On native X11 it
// follows CLIPBOARD through XFixes and reads or writes the pasteboard through
// NSGo's GDK clipboard API. On Wayland it follows selection offers through
// wlr-data-control or ext-data-control and reads every representation straight
// from the compositor, because GDK cannot see another application's selection
// while EcoPaste is unfocused. When data-control is unavailable (GNOME Mutter)
// it falls back to XFixes plus a direct X11 clipboard reader through XWayland;
// the clipboard bridge keeps native Wayland copies visible to X11 and also
// lets rich text writeback claim the X11 CLIPBOARD selection. Rich text
// writeback on data-control compositors takes ownership of the selection
// through the same device (without data-control or XWayland it falls back to
// plain text). Paste injection stays unavailable on Wayland. NSGo owns the
// GTK main loop, so native X11 reads are posted to it while the watcher
// goroutine waits for the callback; writes run directly on the UI thread.
type linuxClipboardRuntime struct {
	app           *core.Scope
	display       linuxDisplayKind
	selection     *linux.SelectionWatcher
	wayland       *linux.WaylandClipboard
	store         *settings.Store
	service       *clipboard.Service
	db            *database.DB
	images        *storage.ImageStore
	appIcons      *storage.AppIconStore
	iconCache     *linuxAppIconCache
	fileIcons     *storage.FileIconStore
	fileIconCache *linuxFileIconCache
	policy        *sourceapp.Policy
	notify        func()
	sounds        *desktopSounds

	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	cleanup   <-chan struct{}
	cacheDone chan struct{}
	stopOnce  sync.Once
	paused    atomic.Bool
	dataMu    sync.Mutex
	soundsMu  sync.RWMutex
	richMu    sync.Mutex
	rich      *linux.RichClipboard
	selfMu    sync.Mutex
	pending   string
	pollMu    sync.Mutex
	lastCount int
	lastReady bool
	cacheNow  func() time.Time
}

func newLinuxClipboardRuntime(
	ctx context.Context,
	app *core.Scope,
	db *database.DB,
	images *storage.ImageStore,
	appIcons *storage.AppIconStore,
	fileIcons *storage.FileIconStore,
	store *settings.Store,
	policy *sourceapp.Policy,
	display linuxDisplayKind,
	selection *linux.SelectionWatcher,
	wayland *linux.WaylandClipboard,
	iconCache *linuxAppIconCache,
	fileIconCache *linuxFileIconCache,
	notify func(),
) *linuxClipboardRuntime {
	childCtx, cancel := context.WithCancel(ctx)
	runtime := &linuxClipboardRuntime{
		app: app, display: display, selection: selection, wayland: wayland, store: store, db: db, images: images, appIcons: appIcons,
		iconCache: iconCache, fileIcons: fileIcons, fileIconCache: fileIconCache,
		policy: policy, notify: notify, ctx: childCtx, cancel: cancel,
		done: make(chan struct{}), cacheDone: make(chan struct{}), cacheNow: time.Now,
	}
	service := &clipboard.Service{
		DB:         db,
		Images:     images,
		Settings:   func() settings.Clipboard { return store.Snapshot().Clipboard },
		SourceApps: policy,
		Writer:     linuxClipboardWriter{runtime: runtime},
	}
	if fileIconCache != nil {
		service.CacheFileIcons = fileIconCache.Files
	}
	runtime.service = service
	runtime.lastCount = runtime.changeCount()
	runtime.lastReady = true
	runtime.cleanup = clipboard.StartCleanupLoop(childCtx, service, store, historyCleanupInterval, time.Now, notify, func(run func()) {
		runtime.dataMu.Lock()
		defer runtime.dataMu.Unlock()
		run()
	})
	go runtime.run()
	go runtime.runCacheCleanup()
	return runtime
}

func (r *linuxClipboardRuntime) setSounds(sounds *desktopSounds) {
	if r == nil {
		return
	}
	r.soundsMu.Lock()
	r.sounds = sounds
	r.soundsMu.Unlock()
}

// Paused reports whether clipboard capture is suspended from the tray menu.
func (r *linuxClipboardRuntime) Paused() bool {
	return r != nil && r.paused.Load()
}

// SetPaused suspends or resumes capture. Changes made while paused are skipped
// rather than captured later, matching the Windows watcher contract.
func (r *linuxClipboardRuntime) SetPaused(paused bool) {
	if r == nil {
		return
	}
	r.paused.Store(paused)
	if paused {
		r.selfMu.Lock()
		r.pending = ""
		r.selfMu.Unlock()
	}
}

func (r *linuxClipboardRuntime) triggerSound(event sound.Event) {
	if r == nil {
		return
	}
	r.soundsMu.RLock()
	sounds := r.sounds
	r.soundsMu.RUnlock()
	if sounds != nil {
		sounds.trigger(event)
	}
}

func (r *linuxClipboardRuntime) changeCount() int {
	if r.wayland != nil {
		return r.wayland.ChangeCount()
	}
	if r.selection != nil {
		return r.selection.ChangeCount()
	}
	return 0
}

func (r *linuxClipboardRuntime) run() {
	defer close(r.done)
	if r.selection == nil && r.wayland == nil {
		<-r.ctx.Done()
		return
	}
	ticker := time.NewTicker(linuxClipboardPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
		}
		r.pollOnce()
	}
}

func (r *linuxClipboardRuntime) pollOnce() {
	r.pollMu.Lock()
	defer r.pollMu.Unlock()
	r.pollLocked()
}

// pollLocked consumes the latest clipboard change exactly like one watcher
// tick. The caller must hold pollMu.
func (r *linuxClipboardRuntime) pollLocked() {
	if !r.lastReady {
		r.lastCount = r.changeCount()
		r.lastReady = true
		return
	}
	count := r.changeCount()
	if count == r.lastCount {
		return
	}
	if r.paused.Load() {
		r.lastCount = count
		return
	}
	payload, source, err := r.readSnapshot()
	if err != nil {
		if r.ctx.Err() != nil {
			return
		}
		if errors.Is(err, linux.ErrWaylandSelectionChanged) {
			r.lastCount = count
			return
		}
		slog.Error("read Linux clipboard", "module", "desktopapp.clipboard", "error", err)
		r.lastCount = count
		return
	}
	if r.selection != nil {
		if after := r.selection.ChangeCount(); after != count {
			return
		}
	}
	r.lastCount = count
	if payloadEmpty(payload) || r.consumeSelf(payload) {
		return
	}
	r.capture(payload, source)
}

// readCurrentClipboardText captures any pending clipboard change before
// returning the current plain text, so a just-copied rich item is stored in
// history before a plain-text write replaces it.
func (r *linuxClipboardRuntime) readCurrentClipboardText(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	r.pollMu.Lock()
	defer r.pollMu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	r.pollLocked()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	payload, _, err := r.readSnapshot()
	if err != nil {
		return "", err
	}
	return payload.Text, nil
}

// writeText runs the clipboard write on the GTK main loop where NSGo's
// clipboard commands are queued.
func (r *linuxClipboardRuntime) writeText(ctx context.Context, text string) error {
	if r == nil || r.app == nil || r.service == nil {
		return fmt.Errorf("clipboard runtime is not ready")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan error, 1)
	r.app.Post(func() {
		done <- r.service.WriteText(ctx, text)
	})
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *linuxClipboardRuntime) readSnapshot() (clipboard.Payload, clipboard.SourceApp, error) {
	if r.wayland != nil {
		return r.readWaylandSnapshot()
	}
	if !r.display.nativeX11() && r.selection != nil {
		return r.readXwaylandSnapshot()
	}
	keepAll := r.store != nil && r.store.Snapshot().Clipboard.Capture.KeepAllFormats
	type outcome struct {
		payload clipboard.Payload
		front   desktop.FrontmostAppInfo
		err     error
	}
	results := make(chan outcome, 1)
	r.app.Post(func() {
		front := desktop.FrontmostApp(r.app)
		respond := func(payload clipboard.Payload, err error) {
			results <- outcome{payload: payload, front: front, err: err}
		}
		r.app.ReadClipboardFiles(func(uris []string) {
			paths := localPathsFromURIs(uris)
			if !keepAll && len(paths) > 0 {
				respond(clipboard.Payload{Files: paths}, nil)
				return
			}
			var payload clipboard.Payload
			if len(paths) > 0 {
				payload.Files = paths
			}
			r.app.ReadClipboardImage(func(img core.ClipboardImage, ok bool, err error) {
				if err != nil {
					slog.Warn("read clipboard image", "module", "desktopapp.clipboard", "error", err)
				}
				if ok && len(img.PNG) > 0 {
					if !keepAll {
						respond(clipboard.Payload{PNG: img.PNG}, nil)
						return
					}
					payload.PNG = img.PNG
				}
				r.app.ReadClipboard(func(text string) {
					if keepAll {
						payload.Text = text
						respond(payload, nil)
						return
					}
					respond(clipboard.Payload{Text: text}, nil)
				})
			})
		})
	})
	timer := time.NewTimer(linuxClipboardReadTimeout)
	defer timer.Stop()
	select {
	case result := <-results:
		if result.err != nil {
			return clipboard.Payload{}, clipboard.SourceApp{}, result.err
		}
		payload := result.payload
		readRich := payload.Text != "" && (keepAll || (len(payload.Files) == 0 && len(payload.PNG) == 0))
		if r.display.nativeX11() && readRich {
			var rich linux.RichText
			var err error
			if keepAll {
				rich, err = linux.ReadRichClipboardAll(linux.RichClipboardTimeout)
			} else {
				rich, err = linux.ReadRichClipboard(linux.RichClipboardTimeout)
			}
			if err == nil {
				payload.HTML, payload.RTF = rich.HTML, rich.RTF
			} else if r.ctx.Err() == nil {
				slog.Debug("read Linux rich clipboard", "module", "desktopapp.clipboard", "error", err)
			}
		}
		iconFile := r.iconCache.File(result.front.ID, result.front.Name, result.front.PID)
		source := clipboard.SourceApp{ID: result.front.ID, Name: result.front.Name, IconFile: iconFile}
		return payload, source, nil
	case <-r.ctx.Done():
		return clipboard.Payload{}, clipboard.SourceApp{}, r.ctx.Err()
	case <-timer.C:
		return clipboard.Payload{}, clipboard.SourceApp{}, fmt.Errorf("timed out reading the Linux clipboard")
	}
}

func (r *linuxClipboardRuntime) capture(payload clipboard.Payload, source clipboard.SourceApp) {
	r.dataMu.Lock()
	_, captured, deduplicated, err := r.service.CaptureDetailed(r.ctx, payload, source)
	r.dataMu.Unlock()
	if err != nil {
		if r.ctx.Err() == nil {
			slog.Error("capture clipboard item", "module", "desktopapp.clipboard", "error", err)
		}
		return
	}
	if !captured {
		return
	}
	r.triggerSound(sound.Copy)
	sortOrder := r.store.Snapshot().Clipboard.Content.Sort
	if !deduplicated || sortOrder.RefreshesOnReuse() {
		if r.notify != nil {
			r.notify()
		}
	}
}

func (r *linuxClipboardRuntime) runCacheCleanup() {
	defer close(r.cacheDone)
	run := func() {
		if r.ctx.Err() != nil {
			return
		}
		r.dataMu.Lock()
		_, _, err := cachecleanup.Clean(r.ctx, r.db, r.images, r.appIcons, r.fileIcons, r.cacheNow().Add(-cachecleanup.GracePeriod))
		r.dataMu.Unlock()
		if err != nil && r.ctx.Err() == nil {
			slog.Error("clean clipboard cache", "module", "desktopapp.cache_cleanup", "error", err)
		}
	}
	run()
	ticker := time.NewTicker(cachecleanup.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

func (r *linuxClipboardRuntime) stop() {
	if r == nil {
		return
	}
	r.stopOnce.Do(func() {
		r.cancel()
		if r.selection != nil {
			r.selection.Close()
		}
		if r.wayland != nil {
			r.wayland.Close()
		}
		r.richMu.Lock()
		rich := r.rich
		r.rich = nil
		r.richMu.Unlock()
		if rich != nil {
			rich.Close()
		}
		for _, done := range []<-chan struct{}{r.done, r.cleanup, r.cacheDone} {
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

type linuxClipboardWriter struct {
	runtime *linuxClipboardRuntime
}

// Write queues the pasteboard replacement on the GTK main loop. It runs on
// the UI thread where the history panel invokes copy and paste actions.
func (w linuxClipboardWriter) Write(payload clipboard.WritePayload) (int, bool, error) {
	r := w.runtime
	if r == nil || r.app == nil {
		return 0, false, fmt.Errorf("clipboard runtime is not ready")
	}
	switch {
	case len(payload.Files) > 0:
		r.markSelf(clipboard.Payload{Files: payload.Files})
		r.app.WriteClipboardFiles(payload.Files)
	case len(payload.PNG) > 0:
		r.markSelf(clipboard.Payload{PNG: payload.PNG})
		r.app.SetClipboardImage(payload.PNG)
	case payload.HTML != "" || payload.RTF != "":
		if !r.display.nativeX11() {
			if r.wayland != nil {
				if err := r.writeWaylandRich(payload); err == nil {
					r.markSelf(clipboard.Payload{Text: payload.Text})
					return 0, true, nil
				} else if payload.Text == "" {
					return 0, false, err
				} else {
					slog.Warn("write Wayland rich clipboard; copying plain text instead", "module", "desktopapp.clipboard", "error", err)
				}
			} else if r.selection != nil {
				if err := r.writeRich(payload); err == nil {
					r.markSelf(clipboard.Payload{Text: payload.Text})
					return 0, true, nil
				} else if payload.Text == "" {
					return 0, false, err
				} else {
					slog.Warn("write Xwayland rich clipboard; copying plain text instead", "module", "desktopapp.clipboard", "error", err)
				}
			} else if payload.Text == "" {
				return 0, false, fmt.Errorf("rich text clipboard requires data-control and no plain text was available")
			} else {
				slog.Info("Wayland compositor offers no data-control; copying plain text instead", "module", "desktopapp.clipboard")
			}
			r.markSelf(clipboard.Payload{Text: payload.Text})
			r.app.SetClipboard(payload.Text)
			return 0, true, nil
		}
		if err := r.writeRich(payload); err != nil {
			if payload.Text == "" {
				return 0, false, err
			}
			slog.Warn("write Linux rich clipboard; copying plain text instead", "module", "desktopapp.clipboard", "error", err)
			r.markSelf(clipboard.Payload{Text: payload.Text})
			r.app.SetClipboard(payload.Text)
			return 0, true, nil
		}
		r.markSelf(clipboard.Payload{Text: payload.Text})
	case payload.Text != "":
		r.markSelf(clipboard.Payload{Text: payload.Text})
		r.app.SetClipboard(payload.Text)
	default:
		return 0, false, fmt.Errorf("nothing to put on the clipboard")
	}
	return 0, true, nil
}

// waylandRichSelection lists the MIME types offered for a rich-text payload,
// rich representations first, followed by the plain-text spellings Wayland
// clients and wl-paste query.
func waylandRichSelection(payload clipboard.WritePayload) ([]string, map[string][]byte) {
	mimes := make([]string, 0, 6)
	data := make(map[string][]byte, 6)
	if payload.HTML != "" {
		mimes = append(mimes, "text/html")
		data["text/html"] = []byte(payload.HTML)
	}
	if payload.RTF != "" {
		mimes = append(mimes, "text/rtf")
		data["text/rtf"] = []byte(payload.RTF)
	}
	if payload.Text != "" {
		for _, mime := range []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain", "STRING"} {
			mimes = append(mimes, mime)
			data[mime] = []byte(payload.Text)
		}
	}
	return mimes, data
}

func (r *linuxClipboardRuntime) writeWaylandRich(payload clipboard.WritePayload) error {
	mimes, data := waylandRichSelection(payload)
	if len(data) == 0 {
		return fmt.Errorf("rich text payload carries no representations")
	}
	ctx, cancel := context.WithTimeout(r.ctx, linuxClipboardWriteTimeout)
	defer cancel()
	if err := r.wayland.SetSelection(ctx, mimes, data); err != nil {
		return fmt.Errorf("write Wayland rich clipboard: %w", err)
	}
	return nil
}

func (r *linuxClipboardRuntime) writeRich(payload clipboard.WritePayload) error {
	rich, err := linux.WriteRichClipboard(payload.HTML, payload.RTF, payload.Text)
	if err != nil {
		return err
	}
	r.richMu.Lock()
	previous := r.rich
	r.rich = rich
	r.richMu.Unlock()
	if previous != nil {
		previous.Close()
	}
	return nil
}

func (r *linuxClipboardRuntime) markSelf(payload clipboard.Payload) {
	r.selfMu.Lock()
	r.pending = payloadFingerprint(payload)
	r.selfMu.Unlock()
}

func (r *linuxClipboardRuntime) consumeSelf(payload clipboard.Payload) bool {
	fingerprint := payloadFingerprint(payload)
	r.selfMu.Lock()
	pending := r.pending
	r.pending = ""
	r.selfMu.Unlock()
	return pending != "" && pending == fingerprint
}

func payloadEmpty(payload clipboard.Payload) bool {
	return payload.Text == "" && len(payload.PNG) == 0 && len(payload.Files) == 0
}

func payloadFingerprint(payload clipboard.Payload) string {
	var builder strings.Builder
	switch {
	case len(payload.Files) > 0:
		builder.WriteString("files\x00")
		builder.WriteString(strings.Join(payload.Files, "\x00"))
	case len(payload.PNG) > 0:
		// GDK re-encodes images it reads back, so compare decoded pixels
		// instead of encoded PNG bytes to keep self-writes from reappearing.
		builder.WriteString("png\x00")
		builder.WriteString(pngPixelDigest(payload.PNG))
	default:
		builder.WriteString("text\x00")
		builder.WriteString(payload.Text)
	}
	return builder.String()
}

func pngPixelDigest(data []byte) string {
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		sum := sha256.Sum256(data)
		return "raw:" + hex.EncodeToString(sum[:])
	}
	bounds := decoded.Bounds()
	pixels := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(pixels, pixels.Bounds(), decoded, bounds.Min, draw.Src)
	hash := sha256.New()
	var dimensions [8]byte
	binary.LittleEndian.PutUint32(dimensions[0:4], uint32(bounds.Dx()))
	binary.LittleEndian.PutUint32(dimensions[4:8], uint32(bounds.Dy()))
	hash.Write(dimensions[:])
	hash.Write(pixels.Pix)
	return hex.EncodeToString(hash.Sum(nil))
}

func localPathsFromURIs(uris []string) []string {
	paths := make([]string, 0, len(uris))
	for _, raw := range uris {
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Scheme != "file" || (parsed.Host != "" && parsed.Host != "localhost") {
			continue
		}
		path, err := url.PathUnescape(parsed.Path)
		if err != nil || path == "" {
			continue
		}
		paths = append(paths, filepath.Clean(path))
	}
	return paths
}
