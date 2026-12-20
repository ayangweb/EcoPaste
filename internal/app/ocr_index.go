package app

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
)

const (
	ocrQueueSize         = 64
	ocrRecognizeTimeout  = 45 * time.Second
	maxOCRSearchTextRune = 16000
)

// ocrIndexer recognizes images copied into history in the background and
// stores the recognized text as searchable metadata. Work is serialized on a
// single worker so recognition never blocks clipboard capture, and all running
// inside the already-running OCR plugin process rather than spawning new
// processes for each image.
type ocrIndexer struct {
	runtime *clipboardRuntime
	queue   chan string
	done    chan struct{}

	mu      sync.Mutex
	pending map[string]struct{}
}

func startOCRIndexer(ctx context.Context, runtime *clipboardRuntime) *ocrIndexer {
	indexer := &ocrIndexer{
		runtime: runtime,
		queue:   make(chan string, ocrQueueSize),
		done:    make(chan struct{}),
		pending: map[string]struct{}{},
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

func (i *ocrIndexer) run(ctx context.Context) {
	defer close(i.done)
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-i.queue:
			i.mu.Lock()
			delete(i.pending, id)
			i.mu.Unlock()
			i.process(ctx, id)
		}
	}
}

func (i *ocrIndexer) process(ctx context.Context, id string) {
	runtime := i.runtime
	if runtime == nil || runtime.db == nil || runtime.images == nil {
		return
	}
	plugins := runtime.pluginManager()
	if plugins == nil || !plugins.HasCapability("ocr") {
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
	if item.SearchText != nil && strings.TrimSpace(*item.SearchText) != "" {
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
	text = normalizeOCRSearchText(text)
	if text == "" {
		return
	}
	if err := runtime.db.SetImageSearchText(ctx, id, &text); err != nil {
		if ctx.Err() == nil {
			slog.Warn("store OCR search text", "module", "app.ocr", "item", id, "error", err)
		}
		return
	}
	runtime.Signal()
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
