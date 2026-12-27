//go:build windows

package desktopapp

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

type fakeClipboardSource struct {
	count   atomic.Int64
	mu      sync.Mutex
	payload clipboard.Payload
	source  clipboard.SourceApp
}

func (f *fakeClipboardSource) ChangeCount() int { return int(f.count.Load()) }

func (f *fakeClipboardSource) Read() (clipboard.Payload, clipboard.SourceApp, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.payload, f.source, nil
}

func (f *fakeClipboardSource) set(payload clipboard.Payload, source clipboard.SourceApp) {
	f.mu.Lock()
	f.payload, f.source = payload, source
	f.mu.Unlock()
	f.count.Add(1)
}

type fakeClipboardWriter struct {
	source *fakeClipboardSource
	mu     sync.Mutex
	writes []clipboard.WritePayload
}

func (f *fakeClipboardWriter) Write(payload clipboard.WritePayload) (int, bool, error) {
	f.mu.Lock()
	f.writes = append(f.writes, payload)
	f.mu.Unlock()
	count := f.source.count.Add(1)
	return int(count), true, nil
}

func TestWindowsClipboardCaptureAndSelfWriteGuard(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	images := storage.NewImageStore(filepath.Join(dir, "resources"))
	source := &fakeClipboardSource{}
	source.count.Store(1)
	writer := &fakeClipboardWriter{source: source}
	runtime := newWindowsClipboardRuntime(
		db, images, store, sourceapp.NewPolicy(), source, writer, time.Hour, time.Hour, nil, nil, nil,
	)
	defer runtime.stop()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	source.set(
		clipboard.Payload{Text: "hello windows clipboard"},
		clipboard.SourceApp{ID: `C:\Windows\System32\notepad.exe`, Name: "notepad"},
	)
	captured, err := runtime.watcher.Poll(ctx)
	if err != nil || !captured {
		t.Fatalf("Poll() = %v, %v; want captured", captured, err)
	}
	select {
	case <-runtime.changed:
	case <-ctx.Done():
		t.Fatal("history did not signal after capture")
	}
	history := &windowsHistory{db: db, store: store, images: images, runtime: runtime, changed: runtime.changed}
	pasteCalls := 0
	history.onPaste = func(context.Context) error { pasteCalls++; return nil }
	hideCalls := 0
	history.onHide = func() { hideCalls++ }
	page, err := history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Title != "hello windows clipboard" {
		t.Fatalf("history page = %+v", page)
	}
	if page.Items[0].SourceApp != "notepad" {
		t.Fatalf("source app = %q", page.Items[0].SourceApp)
	}

	entries, err := db.Page(ctx, database.Query{Limit: 10})
	if err != nil || len(entries.Items) != 1 {
		t.Fatalf("stored items = %+v, %v", entries.Items, err)
	}
	item, err := db.FindByID(ctx, entries.Items[0].ID)
	if err != nil || item == nil {
		t.Fatalf("FindByID() = %+v, %v", item, err)
	}
	if err := history.Copy(ctx, page.Items[0].ID, false); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if err := history.Copy(ctx, page.Items[0].ID, true); err != nil {
		t.Fatalf("Copy plain: %v", err)
	}
	writer.mu.Lock()
	if len(writer.writes) != 2 ||
		writer.writes[0].Text != "hello windows clipboard" ||
		writer.writes[1].Text != "hello windows clipboard" {
		t.Fatalf("writer writes = %+v", writer.writes)
	}
	writer.mu.Unlock()
	if hideCalls != 0 {
		t.Fatalf("copy hid the window without the setting: %d", hideCalls)
	}
	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"content": map[string]any{"copyThenHideWindow": true}}}); err != nil {
		t.Fatal(err)
	}
	if err := history.Copy(ctx, page.Items[0].ID, false); err != nil {
		t.Fatalf("Copy then hide: %v", err)
	}
	if hideCalls != 1 {
		t.Fatalf("hide calls = %d, want 1", hideCalls)
	}
	if err := history.Paste(ctx, page.Items[0].ID); err != nil {
		t.Fatalf("Paste: %v", err)
	}
	if pasteCalls != 1 {
		t.Fatalf("paste trigger calls = %d, want 1", pasteCalls)
	}
	writer.mu.Lock()
	if len(writer.writes) != 4 ||
		writer.writes[2].Text != "hello windows clipboard" ||
		writer.writes[3].Text != "hello windows clipboard" {
		t.Fatalf("writer writes after paste = %+v", writer.writes)
	}
	writer.mu.Unlock()

	captured, err = runtime.watcher.Poll(ctx)
	if err != nil || captured {
		t.Fatalf("Poll() after self write = %v, %v; want ignored", captured, err)
	}
	entries, err = db.Page(ctx, database.Query{Limit: 10})
	if err != nil || len(entries.Items) != 1 {
		t.Fatalf("self write created extra row: %+v, %v", entries.Items, err)
	}

	if favorite, err := history.ToggleFavorite(ctx, page.Items[0].ID); err != nil || !favorite {
		t.Fatalf("ToggleFavorite() = %v, %v", favorite, err)
	}
	if pinned, err := history.TogglePinned(ctx, page.Items[0].ID); err != nil || !pinned {
		t.Fatalf("TogglePinned() = %v, %v", pinned, err)
	}
	reloaded, err := history.Preview(ctx, page.Items[0].ID)
	if err != nil || !reloaded.Enabled {
		t.Fatalf("Preview after flags = %+v, %v", reloaded, err)
	}
	stored, err := db.FindByID(ctx, page.Items[0].ID)
	if err != nil || stored == nil || !stored.IsFavorite || !stored.IsPinned {
		t.Fatalf("stored flags = %+v, %v", stored, err)
	}
	if favorite, err := history.ToggleFavorite(ctx, page.Items[0].ID); err != nil || favorite {
		t.Fatalf("ToggleFavorite() off = %v, %v", favorite, err)
	}
	if pinned, err := history.TogglePinned(ctx, page.Items[0].ID); err != nil || pinned {
		t.Fatalf("TogglePinned() off = %v, %v", pinned, err)
	}
	if _, err := history.ToggleFavorite(ctx, page.Items[0].ID); err != nil {
		t.Fatalf("ToggleFavorite() on: %v", err)
	}
	if err := history.Delete(ctx, page.Items[0].ID); err == nil {
		t.Fatal("Delete removed a favorite item")
	}
	if _, err := history.ToggleFavorite(ctx, page.Items[0].ID); err != nil {
		t.Fatalf("ToggleFavorite() off again: %v", err)
	}
	if err := history.Delete(ctx, page.Items[0].ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if gone, err := db.FindByID(ctx, page.Items[0].ID); err != nil || gone != nil {
		t.Fatalf("deleted item still present: %+v, %v", gone, err)
	}

	source.set(clipboard.Payload{Text: "second copy"}, clipboard.SourceApp{ID: "app2", Name: "App 2"})
	captured, err = runtime.watcher.Poll(ctx)
	if err != nil || !captured {
		t.Fatalf("Poll() second = %v, %v", captured, err)
	}
	entries, err = db.Page(ctx, database.Query{Limit: 10})
	if err != nil || len(entries.Items) != 1 {
		t.Fatalf("second capture items = %+v, %v", entries.Items, err)
	}
	favoriteID := entries.Items[0].ID
	if _, err := history.ToggleFavorite(ctx, favoriteID); err != nil {
		t.Fatalf("favorite second item: %v", err)
	}
	source.set(clipboard.Payload{Text: "third copy"}, clipboard.SourceApp{ID: "app3", Name: "App 3"})
	if captured, err = runtime.watcher.Poll(ctx); err != nil || !captured {
		t.Fatalf("Poll() third = %v, %v", captured, err)
	}
	if err := history.Clear(ctx, false); err != nil {
		t.Fatalf("Clear keeping protected: %v", err)
	}
	entries, err = db.Page(ctx, database.Query{Limit: 10})
	if err != nil || len(entries.Items) != 1 || entries.Items[0].ID != favoriteID {
		t.Fatalf("after clearing unprotected = %+v, %v", entries.Items, err)
	}
	if err := history.Clear(ctx, true); err != nil {
		t.Fatalf("Clear all: %v", err)
	}
	entries, err = db.Page(ctx, database.Query{Limit: 10})
	if err != nil || len(entries.Items) != 0 {
		t.Fatalf("after clearing all = %+v, %v", entries.Items, err)
	}
}

func TestWindowsHistoryCopyTextUsesSelfWriteGuard(t *testing.T) {
	env := newAboutTestEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	env.source.set(clipboard.Payload{Text: "seed clip"}, clipboard.SourceApp{})
	if captured, err := env.runtime.watcher.Poll(ctx); err != nil || !captured {
		t.Fatalf("seed Poll() = %v, %v; want captured", captured, err)
	}
	history := &windowsHistory{
		db: env.db, store: env.store, images: env.images,
		runtime: env.runtime, changed: env.runtime.changed,
	}
	if err := history.CopyText(ctx, "selected fragment"); err != nil {
		t.Fatalf("CopyText: %v", err)
	}
	env.writer.mu.Lock()
	if len(env.writer.writes) != 1 || env.writer.writes[0].Text != "selected fragment" {
		env.writer.mu.Unlock()
		t.Fatalf("CopyText writes = %+v", env.writer.writes)
	}
	env.writer.mu.Unlock()
	if captured, err := env.runtime.watcher.Poll(ctx); err != nil || captured {
		t.Fatalf("Poll() after CopyText = %v, %v; want ignored self-write", captured, err)
	}
	entries, err := env.db.Page(ctx, database.Query{Limit: 10})
	if err != nil || len(entries.Items) != 1 {
		t.Fatalf("CopyText created extra history rows: %+v, %v", entries.Items, err)
	}
}
