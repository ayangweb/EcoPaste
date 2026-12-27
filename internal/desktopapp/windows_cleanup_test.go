//go:build windows

package desktopapp

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func newTestWindowsClipboardRuntime(
	t *testing.T,
	cleanupInterval time.Duration,
) (*windowsClipboardRuntime, *fakeClipboardSource, *settings.Store, *database.DB) {
	t.Helper()
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	images := storage.NewImageStore(filepath.Join(dir, "resources"))
	source := &fakeClipboardSource{}
	source.count.Store(1)
	writer := &fakeClipboardWriter{source: source}
	runtime := newWindowsClipboardRuntime(
		db, images, store, sourceapp.NewPolicy(), source, writer, time.Hour, cleanupInterval, nil, nil, nil,
	)
	t.Cleanup(runtime.stop)
	return runtime, source, store, db
}

func TestWindowsClipboardAppliesCaptureLimits(t *testing.T) {
	runtime, source, store, db := newTestWindowsClipboardRuntime(t, time.Hour)
	ctx := context.Background()

	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"capture": map[string]any{"maxTextMb": 1}}}); err != nil {
		t.Fatal(err)
	}
	source.set(clipboard.Payload{Text: strings.Repeat("a", (1<<20)+1)}, clipboard.SourceApp{})
	if _, err := runtime.watcher.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if page, err := db.Page(ctx, database.Query{Limit: 10}); err != nil || page.Total != 0 {
		t.Fatalf("oversized text stored: %+v, %v", page, err)
	}

	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"capture": map[string]any{"maxTextMb": 0, "maxImageMb": 1}}}); err != nil {
		t.Fatal(err)
	}
	source.set(clipboard.Payload{PNG: bytes.Repeat([]byte{1}, (1<<20)+1)}, clipboard.SourceApp{})
	if _, err := runtime.watcher.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if page, err := db.Page(ctx, database.Query{Limit: 10}); err != nil || page.Total != 0 {
		t.Fatalf("oversized image stored: %+v, %v", page, err)
	}

	source.set(clipboard.Payload{Text: "within limit"}, clipboard.SourceApp{})
	if _, err := runtime.watcher.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if page, err := db.Page(ctx, database.Query{Limit: 10}); err != nil || page.Total != 1 {
		t.Fatalf("allowed text not stored: %+v, %v", page, err)
	}
}

func TestWindowsClipboardCleanupFollowsHistoryLimits(t *testing.T) {
	runtime, source, store, db := newTestWindowsClipboardRuntime(t, 15*time.Millisecond)
	ctx := context.Background()
	for _, text := range []string{"one", "two", "three"} {
		source.set(clipboard.Payload{Text: text}, clipboard.SourceApp{})
		if _, err := runtime.watcher.Poll(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for len(runtime.changed) > 0 {
		<-runtime.changed
	}
	select {
	case <-runtime.changed:
		t.Fatal("cleanup ran while all history limits were disabled")
	case <-time.After(40 * time.Millisecond):
	}
	if page, err := db.Page(ctx, database.Query{Limit: 10}); err != nil || page.Total != 3 {
		t.Fatalf("rows with disabled limits = %+v, %v", page, err)
	}

	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"history": map[string]any{"maxCount": 2}}}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-runtime.changed:
	case <-time.After(time.Second):
		t.Fatal("history cleanup did not signal after enabling max count")
	}
	page, err := db.Page(ctx, database.Query{Limit: 10})
	if err != nil || page.Total != 2 {
		t.Fatalf("rows after enabling max count = %+v, %v", page, err)
	}
}

func TestWindowsCleanupWaitsForDataReplacement(t *testing.T) {
	runtime, source, store, db := newTestWindowsClipboardRuntime(t, 15*time.Millisecond)
	ctx := context.Background()
	for _, text := range []string{"one", "two", "three"} {
		source.set(clipboard.Payload{Text: text}, clipboard.SourceApp{})
		if _, err := runtime.watcher.Poll(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for len(runtime.changed) > 0 {
		<-runtime.changed
	}

	runtime.dataMu.Lock()
	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"history": map[string]any{"maxCount": 2}}}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(40 * time.Millisecond)
	if page, err := db.Page(ctx, database.Query{Limit: 10}); err != nil || page.Total != 3 {
		t.Fatalf("cleanup ran while data was locked: %+v, %v", page, err)
	}
	runtime.dataMu.Unlock()

	select {
	case <-runtime.changed:
	case <-time.After(time.Second):
		t.Fatal("history cleanup did not signal after data unlocked")
	}
	if page, err := db.Page(ctx, database.Query{Limit: 10}); err != nil || page.Total != 2 {
		t.Fatalf("rows after guarded cleanup = %+v, %v", page, err)
	}
}
