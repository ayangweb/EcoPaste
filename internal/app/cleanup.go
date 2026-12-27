package app

import (
	"context"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

const historyCleanupInterval = 15 * time.Minute

// startCleanup observes policy changes; disabled limits allocate no timer and
// perform no cleanup. Enabled limits run at startup, on change and periodically.
func startCleanup(ctx context.Context, runtime *clipboardRuntime, store *settings.Store) <-chan struct{} {
	return startCleanupLoop(ctx, runtime, store, historyCleanupInterval, time.Now)
}

func startCleanupLoop(
	ctx context.Context,
	runtime *clipboardRuntime,
	store *settings.Store,
	interval time.Duration,
	now func() time.Time,
) <-chan struct{} {
	notify := func() {
		runtime.Signal()
		runtime.notifyPrune()
	}
	return clipboard.StartCleanupLoop(ctx, runtime.service, store, interval, now, notify, nil)
}

func historyCleanupEnabled(policy settings.History) bool {
	return clipboard.HistoryCleanupEnabled(policy)
}
