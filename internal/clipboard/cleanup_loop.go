package clipboard

import (
	"context"
	"log/slog"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

// HistoryCleanupEnabled reports whether any history limit is configured.
func HistoryCleanupEnabled(policy settings.History) bool {
	return policy.MaxCount > 0 || policy.MaxStorageMB > 0 || RetentionCutoff(policy.Retention, time.Time{}) != nil
}

// StartCleanupLoop applies settings.Clipboard.History limits at startup, when
// the policy changes and periodically while at least one limit is enabled.
// Disabled limits allocate no timer and never touch the database. guard, when
// non-nil, wraps each cleanup call so callers can serialize it with database
// replacement or data root relocation. notify, when non-nil, is called after
// cleanup removed rows so callers can refresh views.
func StartCleanupLoop(
	ctx context.Context,
	service *Service,
	store *settings.Store,
	interval time.Duration,
	now func() time.Time,
	notify func(),
	guard func(func()),
) <-chan struct{} {
	changes, stopChanges := store.Changes()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer stopChanges()
		var timer *time.Timer
		var ticks <-chan time.Time
		defer func() {
			if timer != nil {
				timer.Stop()
			}
		}()
		run := func() {
			if ctx.Err() != nil || !HistoryCleanupEnabled(store.Snapshot().Clipboard.History) {
				return
			}
			var result database.CleanupResult
			var err error
			cleanup := func() { result, err = service.Cleanup(ctx, now()) }
			if guard != nil {
				guard(cleanup)
			} else {
				cleanup()
			}
			if err != nil {
				if ctx.Err() == nil {
					slog.Error("clean clipboard history", "module", "clipboard.cleanup", "error", err)
				}
				return
			}
			if result.Removed > 0 && notify != nil {
				notify()
			}
		}
		configure := func(policy settings.History) {
			if timer != nil {
				timer.Stop()
				timer, ticks = nil, nil
			}
			if !HistoryCleanupEnabled(policy) || ctx.Err() != nil {
				return
			}
			run()
			timer = time.NewTimer(interval)
			ticks = timer.C
		}
		policy := store.Snapshot().Clipboard.History
		configure(policy)
		for {
			select {
			case <-ctx.Done():
				return
			case <-changes:
				next := store.Snapshot().Clipboard.History
				if next != policy {
					policy = next
					configure(policy)
				}
			case <-ticks:
				next := store.Snapshot().Clipboard.History
				if next != policy {
					policy = next
					configure(policy)
					continue
				}
				run()
				timer.Reset(interval)
			}
		}
	}()
	return done
}
