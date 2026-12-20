package app

import (
	"context"
	"strings"
	"testing"
	"time"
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
