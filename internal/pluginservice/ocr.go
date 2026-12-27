package pluginservice

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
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
	service  *Service
	queue    chan string
	backfill chan struct{}
	done     chan struct{}

	mu      sync.Mutex
	pending map[string]struct{}
}

func newOCRIndexer(ctx context.Context, service *Service) *ocrIndexer {
	indexer := &ocrIndexer{
		service:  service,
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
		slogWarn("OCR queue full; skipping image", "item", id)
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
			if i.service == nil || i.service.opts.DB == nil {
				active = false
				continue
			}
			if len(page) == 0 {
				next, err := i.service.opts.DB.UnindexedImages(ctx, cursor, ocrBackfillBatch)
				if err != nil {
					if ctx.Err() == nil {
						slogWarn("query unindexed history images", "error", err)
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
	service := i.service
	if service == nil || service.opts.DB == nil || service.opts.Images == nil {
		return
	}
	plugins := service.Manager()
	if plugins == nil || !plugins.HasCapability(pluginapi.CapabilityOCR) {
		return
	}
	item, err := service.opts.DB.FindByID(ctx, id)
	if err != nil {
		if ctx.Err() == nil {
			slogWarn("load image for background OCR", "item", id, "error", err)
		}
		return
	}
	if item == nil || item.Kind != database.KindImage || item.Content == "" {
		return
	}
	indexed, err := service.opts.DB.ImageOCRIndexed(ctx, id)
	if err != nil {
		if ctx.Err() == nil {
			slogWarn("read image OCR state", "item", id, "error", err)
		}
		return
	}
	if indexed || (item.SearchText != nil && strings.TrimSpace(*item.SearchText) != "") {
		return
	}
	data, err := service.opts.Images.Read(item.Content)
	if err != nil {
		if ctx.Err() == nil {
			slogWarn("read image for background OCR", "item", id, "error", err)
		}
		return
	}
	callCtx, cancel := context.WithTimeout(ctx, ocrRecognizeTimeout)
	text, err := service.RecognizeImageText(callCtx, data)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			slogWarn("background OCR failed", "item", id, "error", err)
		}
		return
	}
	i.storeResult(ctx, id, text)
}

// storeResult persists a successful OCR pass. Empty results are still marked
// indexed so later backfills skip them; only failed OCR attempts remain
// eligible for retry.
func (i *ocrIndexer) storeResult(ctx context.Context, id, text string) {
	service := i.service
	if service == nil || service.opts.DB == nil {
		return
	}
	normalized := normalizeOCRSearchText(text)
	var stored *string
	if normalized != "" {
		stored = &normalized
	}
	if err := service.opts.DB.SetImageSearchText(ctx, id, stored); err != nil {
		if ctx.Err() == nil {
			slogWarn("store OCR search text", "item", id, "error", err)
		}
		return
	}
	if stored != nil && service.opts.Signal != nil {
		service.opts.Signal()
	}
}

func slogWarn(message string, args ...any) {
	slog.Warn(message, append([]any{"module", "plugins.ocr"}, args...)...)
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

// EnqueueOCR schedules an image history item for background OCR.
func (s *Service) EnqueueOCR(id string) {
	if s == nil || id == "" {
		return
	}
	s.mu.Lock()
	indexer := s.ocr
	s.mu.Unlock()
	indexer.Enqueue(id)
}

// TriggerOCRBackfillWhenReady starts a one-shot backfill once an OCR-capable
// plugin is running. Enabling a plugin starts its process asynchronously, so
// poll briefly for the capability instead of dropping the request.
func (s *Service) TriggerOCRBackfillWhenReady() {
	if s == nil {
		return
	}
	s.mu.Lock()
	indexer := s.ocr
	ctx := s.ctx
	s.mu.Unlock()
	if indexer == nil {
		return
	}
	ready := func() bool {
		plugins := s.Manager()
		return plugins != nil && plugins.HasCapability(pluginapi.CapabilityOCR)
	}
	if ready() {
		indexer.TriggerBackfill()
		return
	}
	if !s.ocrReadyPending.CompareAndSwap(false, true) {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		defer s.ocrReadyPending.Store(false)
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
					indexer.TriggerBackfill()
					return
				}
			}
		}
	}()
}

// RecognizeImageText runs the enabled OCR plugin against image bytes and
// returns trimmed recognized text. It reports ErrorOCRUnavailable when no
// plugin provides the ocr capability.
func (s *Service) RecognizeImageText(ctx context.Context, data []byte) (string, error) {
	if s == nil {
		return "", i18n.Error(i18n.ErrorOCRUnavailable)
	}
	plugins := s.Manager()
	if plugins == nil || !plugins.HasCapability(pluginapi.CapabilityOCR) {
		return "", i18n.Error(i18n.ErrorOCRUnavailable)
	}
	path, cleanup, err := writeOCRImage(data)
	if err != nil {
		return "", err
	}
	defer cleanup()
	var result struct {
		Text string `json:"text"`
	}
	if _, err := plugins.CallCapability(ctx, pluginapi.CapabilityOCR, pluginapi.MethodOCRRecognize,
		map[string]any{"imagePath": path}, &result); err != nil {
		return "", err
	}
	return strings.TrimSpace(result.Text), nil
}

// writeOCRImage stages the image in a private temporary file for the OCR
// plugin process, which receives only a filesystem path.
func writeOCRImage(data []byte) (string, func(), error) {
	file, err := os.CreateTemp("", "ecopaste-ocr-*.png")
	if err != nil {
		return "", nil, fmt.Errorf(i18n.T(i18n.ErrorReadImage), err)
	}
	path := file.Name()
	cleanup := func() { _ = os.Remove(path) }
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		cleanup()
		return "", nil, fmt.Errorf(i18n.T(i18n.ErrorReadImage), err)
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		cleanup()
		return "", nil, fmt.Errorf(i18n.T(i18n.ErrorReadImage), err)
	}
	if err := file.Close(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf(i18n.T(i18n.ErrorReadImage), err)
	}
	return path, cleanup, nil
}
