package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const autostartTimeout = 5 * time.Second

// autostartService keeps system changes and their settings writes in the same
// order. Its public-facing methods wait on workers; only commands run on graph.
type autostartService struct {
	app     *core.Scope
	ctx     context.Context
	gate    chan struct{}
	timeout time.Duration
	query   func(*core.Scope, func(bool))
	set     func(*core.Scope, bool)
}

func newAutostart(app *core.Scope) *autostartService {
	service := &autostartService{
		app: app, gate: make(chan struct{}, 1), timeout: autostartTimeout,
		query: desktop.LaunchAtLogin, set: desktop.SetLaunchAtLogin,
	}
	app.Run(func() { service.ctx = app.Context() })
	return service
}

func (s *autostartService) applySetting(enabled bool, persist func() error) error {
	return s.apply(s.ctx, func() bool { return enabled }, persist)
}

func (s *autostartService) syncStored(ctx context.Context, store *settings.Store) error {
	// Read after acquiring the gate: startup and backup must not replay a state
	// that a newer user edit has already replaced.
	return s.apply(ctx, func() bool { return store.Snapshot().General.AutoStart }, nil)
}

func (s *autostartService) syncAsync(store *settings.Store) {
	go func() {
		if err := s.syncStored(s.ctx, store); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("sync autostart", "module", "app.startup", "error", err)
		}
	}()
}

func (s *autostartService) apply(parent context.Context, requested func() bool, persist func() error) error {
	ctx, cancel := context.WithTimeout(parent, s.timeout)
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	defer cancel()
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.align(ctx, requested()); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if persist != nil {
		return persist()
	}
	return nil
}

func (s *autostartService) align(ctx context.Context, enabled bool) error {
	done := make(chan error, 1)
	var owner *core.Scope
	// The scope pointer is accessed only by graph callbacks, including cleanup.
	defer s.app.Post(func() {
		if owner != nil {
			owner.Dispose()
		}
	})
	s.app.Post(func() {
		if ctx.Err() != nil {
			return
		}
		owner = s.app.Child()
		owner.Run(func() {
			finished := false
			finish := func(on bool) {
				if finished || ctx.Err() != nil || owner.Disposed() {
					return
				}
				finished = true
				var err error
				if on != enabled {
					if enabled {
						err = i18n.Error(i18n.AutostartEnableFailed)
					} else {
						err = i18n.Error(i18n.AutostartNotDisabled)
					}
				}
				done <- err
			}
			if !enabled {
				// A false query also means approval is pending; always attempt to
				// unregister instead of treating that answer as already disabled.
				s.set(owner, false)
				s.query(owner, finish)
				return
			}
			answered := false
			s.query(owner, func(on bool) {
				if answered || ctx.Err() != nil || owner.Disposed() {
					return
				}
				answered = true
				if on {
					finish(true)
					return
				}
				s.set(owner, true)
				s.query(owner, finish)
			})
		})
	})
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
