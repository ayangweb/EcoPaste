package app

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

const (
	ocrQueueSize         = 64
	ocrBackfillBatch     = 50
	ocrRecognizeTimeout  = 45 * time.Second
	maxOCRSearchTextRune = 16000
)

// ocrIndexer recognizes images copied into history in the background and
// stores the recognized text as searchable metadata. Work is serialized on a
// single worker so recognition never blocks clipboard capture, and all running
// inside the already-running OCR plugin process rather than spawning new
// processes for each image.
type ocrIndexer struct {
	runtime  *clipboardRuntime
	queue    chan string
	backfill chan struct{}
	done     chan struct{}

	mu      sync.Mutex
	pending map[string]struct{}
}

func startOCRIndexer(ctx context.Context, runtime *clipboardRuntime) *ocrIndexer {
	indexer := &ocrIndexer{
		runtime:  runtime,
		queue:    make(chan string, ocrQueueSize),
		backfill: make(chan struct{}, 1),
		done:     make(chan struct{}),
		pending:  map[string]struct{}{},
	}
	go indexer.run(ctx)
	return indexer
}

// Enqueue schedules an image history item for background OCR. Duplicate
// requests for the same item collapse, and a full queue drops new work
// instead of blocking the clipboard watcher.
func (i *ocrIndexer) Enqueue(id string) {
	if i == nil || id == "" {
		return
	}
	i.mu.Lock()
	if _, exists := i.pending[id]; exists {
		i.mu.Unlock()
		return
	}
	i.pending[id] = struct{}{}
	i.mu.Unlock()
	select {
	case i.queue <- id:
	default:
		i.mu.Lock()
		delete(i.pending, id)
		i.mu.Unlock()
		slog.Warn("OCR queue full; skipping image", "module", "app.ocr", "item", id)
	}
}

// TriggerBackfill asks the worker to scan existing image history rows that
// do not have OCR search text yet. Repeated triggers while a scan is pending
// collapse into one pass.
func (i *ocrIndexer) TriggerBackfill() {
	if i == nil {
		return
	}
	select {
	case i.backfill <- struct{}{}:
	default:
	}
}

func (i *ocrIndexer) consume(id string) {
	i.mu.Lock()
	delete(i.pending, id)
	i.mu.Unlock()
}

func (i *ocrIndexer) run(ctx context.Context) {
	defer close(i.done)
	var page []database.UnindexedImage
	active := false
	cursor := int64(0)
	for {
		// Live captures take priority over history backfill so new copies are
		// indexed without waiting behind the whole backlog.
		select {
		case <-ctx.Done():
			return
		case id := <-i.queue:
			i.consume(id)
			i.process(ctx, id)
			continue
		case <-i.backfill:
			active, page, cursor = true, nil, 0
			continue
		default:
		}
		if active {
			if i.runtime == nil || i.runtime.db == nil {
				active = false
				continue
			}
			if len(page) == 0 {
				next, err := i.runtime.db.UnindexedImages(ctx, cursor, ocrBackfillBatch)
				if err != nil {
					if ctx.Err() == nil {
						slog.Warn("query unindexed history images", "module", "app.ocr", "error", err)
					}
					active = false
					continue
				}
				if len(next) == 0 {
					active = false
					continue
				}
				page = next
			}
			image := page[0]
			page = page[1:]
			cursor = image.RowID
			i.process(ctx, image.ID)
			continue
		}
		select {
		case <-ctx.Done():
			return
		case id := <-i.queue:
			i.consume(id)
			i.process(ctx, id)
		case <-i.backfill:
			active, page, cursor = true, nil, 0
		}
	}
}

func (i *ocrIndexer) process(ctx context.Context, id string) {
	runtime := i.runtime
	if runtime == nil || runtime.db == nil || runtime.images == nil {
		return
	}
	plugins := runtime.pluginManager()
	if plugins == nil || !plugins.HasCapability(pluginapi.CapabilityOCR) {
		return
	}
	item, err := runtime.db.FindByID(ctx, id)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("load image for background OCR", "module", "app.ocr", "item", id, "error", err)
		}
		return
	}
	if item == nil || item.Kind != database.KindImage || item.Content == "" {
		return
	}
	indexed, err := runtime.db.ImageOCRIndexed(ctx, id)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("read image OCR state", "module", "app.ocr", "item", id, "error", err)
		}
		return
	}
	if indexed || (item.SearchText != nil && strings.TrimSpace(*item.SearchText) != "") {
		return
	}
	data, err := runtime.images.Read(item.Content)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("read image for background OCR", "module", "app.ocr", "item", id, "error", err)
		}
		return
	}
	callCtx, cancel := context.WithTimeout(ctx, ocrRecognizeTimeout)
	text, err := recognizeImageText(callCtx, runtime, data)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			slog.Debug("background OCR failed", "module", "app.ocr", "item", id, "error", err)
		}
		return
	}
	i.storeResult(ctx, id, text)
}

// storeResult persists a successful OCR pass. Empty results are still marked
// indexed so later backfills skip them; only failed OCR attempts remain
// eligible for retry.
func (i *ocrIndexer) storeResult(ctx context.Context, id, text string) {
	runtime := i.runtime
	if runtime == nil || runtime.db == nil {
		return
	}
	normalized := normalizeOCRSearchText(text)
	var stored *string
	if normalized != "" {
		stored = &normalized
	}
	if err := runtime.db.SetImageSearchText(ctx, id, stored); err != nil {
		if ctx.Err() == nil {
			slog.Warn("store OCR search text", "module", "app.ocr", "item", id, "error", err)
		}
		return
	}
	if stored != nil {
		runtime.Signal()
	}
}

// normalizeOCRSearchText bounds the indexed text and trims surrounding
// whitespace while keeping line breaks for readable snippets.
func normalizeOCRSearchText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	runes := []rune(text)
	if len(runes) > maxOCRSearchTextRune {
		text = strings.TrimSpace(string(runes[:maxOCRSearchTextRune]))
	}
	return text
}

// triggerOCRBackfillWhenReady starts a one-shot backfill once an OCR-capable
// plugin is running. Enabling a plugin starts its process asynchronously, so
// poll briefly for the capability instead of dropping the request.
func (r *clipboardRuntime) triggerOCRBackfillWhenReady() {
	if r == nil || r.ocr == nil {
		return
	}
	ready := func() bool {
		plugins := r.pluginManager()
		return plugins != nil && plugins.HasCapability(pluginapi.CapabilityOCR)
	}
	if ready() {
		r.ocr.TriggerBackfill()
		return
	}
	if !r.ocrReadyPending.CompareAndSwap(false, true) {
		return
	}
	ctx := r.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		defer r.ocrReadyPending.Store(false)
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		deadline := time.NewTimer(15 * time.Second)
		defer deadline.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-deadline.C:
				return
			case <-ticker.C:
				if ready() {
					r.ocr.TriggerBackfill()
					return
				}
			}
		}
	}()
}
