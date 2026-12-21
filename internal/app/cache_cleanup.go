package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/ayangweb/EcoPaste/internal/cachecleanup"
)

const (
	cacheCleanupInterval    = cachecleanup.Interval
	cacheCleanupGracePeriod = cachecleanup.GracePeriod
)

// startCacheCleanup sweeps unreferenced clipboard cache in the background.
// The loop owns its schedule and does not depend on the settings window or
// any user action. It runs once at startup, then on every interval.
func startCacheCleanup(ctx context.Context, runtime *clipboardRuntime) <-chan struct{} {
	return startCacheCleanupLoop(ctx, runtime, cacheCleanupInterval)
}

func startCacheCleanupLoop(ctx context.Context, runtime *clipboardRuntime, interval time.Duration) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		run := func() {
			if ctx.Err() != nil {
				return
			}
			if _, _, err := runtime.cleanCache(ctx); err != nil && ctx.Err() == nil {
				slog.Error("clean clipboard cache", "module", "app.cache_cleanup", "error", err)
			}
		}
		run()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
	return done
}
