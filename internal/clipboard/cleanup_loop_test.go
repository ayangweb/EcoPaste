package clipboard

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func openCleanupLoopTest(t *testing.T) (*Service, *settings.Store) {
	t.Helper()
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	service := &Service{
		DB:       db,
		Images:   storage.NewImageStore(filepath.Join(root, "resources")),
		Settings: func() settings.Clipboard { return store.Snapshot().Clipboard },
	}
	return service, store
}

func captureTexts(t *testing.T, service *Service, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if _, captured, err := service.Capture(context.Background(), Payload{Text: text}, SourceApp{}); err != nil || !captured {
			t.Fatalf("Capture(%q) = %v, %v", text, captured, err)
		}
	}
}

func totalRows(t *testing.T, service *Service) int {
	t.Helper()
	page, err := service.DB.Page(context.Background(), database.Query{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	return int(page.Total)
}

func waitForCleanup(t *testing.T, notified <-chan struct{}) {
	t.Helper()
	select {
	case <-notified:
	case <-time.After(time.Second):
		t.Fatal("cleanup did not notify")
	}
}

func TestCleanupLoopAppliesLimitsOnStartupAndChanges(t *testing.T) {
	service, store := openCleanupLoopTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	notified := make(chan struct{}, 8)
	done := StartCleanupLoop(ctx, service, store, 15*time.Millisecond, time.Now, func() {
		select {
		case notified <- struct{}{}:
		default:
		}
	}, nil)
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("cleanup loop did not stop")
		}
	})

	captureTexts(t, service, "one", "two", "three")
	select {
	case <-notified:
		t.Fatal("cleanup ran while all limits were disabled")
	case <-time.After(40 * time.Millisecond):
	}
	if got := totalRows(t, service); got != 3 {
		t.Fatalf("rows with disabled limits = %d, want 3", got)
	}

	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"history": map[string]any{"maxCount": 2}}}); err != nil {
		t.Fatal(err)
	}
	waitForCleanup(t, notified)
	if got := totalRows(t, service); got != 2 {
		t.Fatalf("rows after enabling maxCount = %d, want 2", got)
	}

	captureTexts(t, service, "four")
	waitForCleanup(t, notified)
	if got := totalRows(t, service); got != 2 {
		t.Fatalf("rows after periodic cleanup = %d, want 2", got)
	}

	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"history": map[string]any{"maxCount": 0}}}); err != nil {
		t.Fatal(err)
	}
	for len(notified) > 0 {
		<-notified
	}
	captureTexts(t, service, "five")
	select {
	case <-notified:
		t.Fatal("cleanup ran after disabling all limits")
	case <-time.After(40 * time.Millisecond):
	}
	if got := totalRows(t, service); got != 3 {
		t.Fatalf("rows after disabling limits = %d, want 3", got)
	}
}

func TestCleanupLoopIgnoresUnrelatedSettings(t *testing.T) {
	service, store := openCleanupLoopTest(t)
	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"history": map[string]any{"maxCount": 1}}}); err != nil {
		t.Fatal(err)
	}
	captureTexts(t, service, "one", "two")
	notified := make(chan struct{}, 4)
	ctx, cancel := context.WithCancel(context.Background())
	done := StartCleanupLoop(ctx, service, store, time.Hour, time.Now, func() {
		select {
		case notified <- struct{}{}:
		default:
		}
	}, nil)
	t.Cleanup(func() {
		cancel()
		<-done
	})
	waitForCleanup(t, notified)
	if got := totalRows(t, service); got != 1 {
		t.Fatalf("startup cleanup rows = %d, want 1", got)
	}
	if _, err := store.Update(map[string]any{"appearance": map[string]any{"theme": "dark"}}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-notified:
		t.Fatal("unrelated setting triggered cleanup")
	case <-time.After(30 * time.Millisecond):
	}
}

func TestCleanupLoopRunsUnderGuardBeforeNotifying(t *testing.T) {
	service, store := openCleanupLoopTest(t)
	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"history": map[string]any{"maxCount": 1}}}); err != nil {
		t.Fatal(err)
	}
	captureTexts(t, service, "one", "two")
	notified := make(chan struct{}, 4)
	violation := make(chan struct{}, 1)
	var guarding atomic.Bool
	var guardCalls atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	done := StartCleanupLoop(ctx, service, store, time.Hour, time.Now, func() {
		if guarding.Load() {
			violation <- struct{}{}
		}
		select {
		case notified <- struct{}{}:
		default:
		}
	}, func(run func()) {
		guardCalls.Add(1)
		guarding.Store(true)
		run()
		guarding.Store(false)
	})
	t.Cleanup(func() {
		cancel()
		<-done
	})
	waitForCleanup(t, notified)
	select {
	case <-violation:
		t.Fatal("notified before the cleanup guard finished")
	default:
	}
	if guardCalls.Load() != 1 {
		t.Fatalf("guard calls = %d, want 1", guardCalls.Load())
	}
	if got := totalRows(t, service); got != 1 {
		t.Fatalf("rows after guarded cleanup = %d, want 1", got)
	}
}

func TestHistoryCleanupEnabled(t *testing.T) {
	cases := []struct {
		name    string
		history settings.History
		want    bool
	}{
		{"defaults", settings.History{Retention: settings.Retention{Unit: settings.RetentionForever}}, false},
		{"zero retention", settings.History{Retention: settings.Retention{Unit: settings.RetentionHours}}, false},
		{"retention", settings.History{Retention: settings.Retention{Value: 1, Unit: settings.RetentionDays}}, true},
		{"max count", settings.History{MaxCount: 10}, true},
		{"max storage", settings.History{MaxStorageMB: 1}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HistoryCleanupEnabled(tc.history); got != tc.want {
				t.Fatalf("HistoryCleanupEnabled(%+v) = %v, want %v", tc.history, got, tc.want)
			}
		})
	}
}
