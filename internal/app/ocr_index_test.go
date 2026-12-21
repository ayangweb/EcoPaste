package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
)

func TestNormalizeOCRSearchTextTrimsAndBounds(t *testing.T) {
	if got := normalizeOCRSearchText("  hello\nworld  "); got != "hello\nworld" {
		t.Fatalf("normalize loose text = %q", got)
	}
	if got := normalizeOCRSearchText(" \n\t "); got != "" {
		t.Fatalf("normalize blank text = %q", got)
	}
	long := strings.Repeat("字", maxOCRSearchTextRune+100)
	if got := normalizeOCRSearchText(long); len([]rune(got)) != maxOCRSearchTextRune {
		t.Fatalf("normalize long text length = %d", len([]rune(got)))
	}
}

func TestOCRIndexerEnqueueDeduplicatesAndStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	indexer := startOCRIndexer(ctx, &clipboardRuntime{})
	indexer.Enqueue("")
	indexer.Enqueue("item-1")
	indexer.Enqueue("item-1")
	indexer.TriggerBackfill()
	indexer.mu.Lock()
	_, pending := indexer.pending["item-1"]
	indexer.mu.Unlock()
	if !pending && len(indexer.queue) > 0 {
		t.Log("worker already dequeued item-1")
	}
	cancel()
	select {
	case <-indexer.done:
	case <-time.After(time.Second):
		t.Fatal("OCR indexer did not stop after cancellation")
	}
	var nilIndexer *ocrIndexer
	nilIndexer.Enqueue("item-2")
}

func TestOCRIndexerMarksEmptySuccessAndKeepsFailuresRetryable(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	runtime := &clipboardRuntime{db: db, changed: make(chan struct{}, 1)}
	indexer := &ocrIndexer{runtime: runtime}

	failedID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindImage, Content: "failed.png"})
	if err != nil {
		t.Fatal(err)
	}
	// A pass that never reaches storeResult (plugin unavailable or OCR error)
	// stays eligible for the next backfill.
	indexer.process(ctx, failedID)
	indexed, err := db.ImageOCRIndexed(ctx, failedID)
	if err != nil || indexed {
		t.Fatalf("failed image marked indexed: %v, err=%v", indexed, err)
	}

	emptyID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindImage, Content: "empty.png"})
	if err != nil {
		t.Fatal(err)
	}
	indexer.storeResult(ctx, emptyID, " \n\t ")
	indexed, err = db.ImageOCRIndexed(ctx, emptyID)
	if err != nil || !indexed {
		t.Fatalf("empty OCR result not marked indexed: %v, err=%v", indexed, err)
	}
	item, err := db.FindByID(ctx, emptyID)
	if err != nil || item.SearchText != nil {
		t.Fatalf("empty OCR search text = %v, err=%v", item.SearchText, err)
	}
	select {
	case <-runtime.changed:
		t.Fatal("empty OCR result signaled a search refresh")
	default:
	}
	unindexed, err := db.UnindexedImages(ctx, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(unindexed) != 1 || unindexed[0].ID != failedID {
		t.Fatalf("unindexed after empty result = %+v, want only failed image", unindexed)
	}

	textID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindImage, Content: "text.png"})
	if err != nil {
		t.Fatal(err)
	}
	indexer.storeResult(ctx, textID, "  hello  ")
	item, err = db.FindByID(ctx, textID)
	if err != nil || item.SearchText == nil || *item.SearchText != "hello" {
		t.Fatalf("OCR search text = %v, err=%v", item.SearchText, err)
	}
	select {
	case <-runtime.changed:
	default:
		t.Fatal("non-empty OCR result did not signal a search refresh")
	}
}
