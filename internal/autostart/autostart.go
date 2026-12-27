// Package autostart keeps the system login item and the stored autoStart
// setting aligned. It runs each change under a single gate so system commands
// and their settings writes never reorder, and all NSGo calls happen on the
// app scope passed to New.
package autostart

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

const defaultTimeout = 5 * time.Second

// Service serializes login-item changes. Its public methods wait on workers;
// dispatches run on the app scope.
type Service struct {
	App     *core.Scope
	Ctx     context.Context
	Gate    chan struct{}
	Timeout time.Duration
	Query   func(*core.Scope, func(bool))
	Set     func(*core.Scope, bool)
}

// New creates a service bound to the app scope's lifetime.
func New(app *core.Scope) *Service {
	service := &Service{
		App: app, Gate: make(chan struct{}, 1), Timeout: defaultTimeout,
		Query: desktop.LaunchAtLogin, Set: desktop.SetLaunchAtLogin,
	}
	app.Run(func() { service.Ctx = app.Context() })
	return service
}

// ApplySetting aligns the system login item with enabled before calling
// persist. A failed or unverified system change skips persistence.
func (s *Service) ApplySetting(enabled bool, persist func() error) error {
	return s.Apply(s.Ctx, func() bool { return enabled }, persist)
}

// SyncStored aligns the system login item with the latest stored setting.
func (s *Service) SyncStored(ctx context.Context, store *settings.Store) error {
	// Read after acquiring the gate: startup and backup must not replay a state
	// that a newer user edit has already replaced.
	return s.Apply(ctx, func() bool { return store.Snapshot().General.AutoStart }, nil)
}

// SyncAsync aligns the system login item without blocking the caller.
func (s *Service) SyncAsync(store *settings.Store) {
	go func() {
		if err := s.SyncStored(s.Ctx, store); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("sync autostart", "module", "app.startup", "error", err)
		}
	}()
}

// Apply waits for the gate, aligns the system state and optionally persists.
func (s *Service) Apply(parent context.Context, requested func() bool, persist func() error) error {
	ctx, cancel := context.WithTimeout(parent, s.Timeout)
	stop := context.AfterFunc(s.Ctx, cancel)
	defer stop()
	defer cancel()
	select {
	case s.Gate <- struct{}{}:
		defer func() { <-s.Gate }()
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

func (s *Service) align(ctx context.Context, enabled bool) error {
	done := make(chan error, 1)
	var owner *core.Scope
	// The scope pointer is accessed only by graph callbacks, including cleanup.
	defer s.App.Post(func() {
		if owner != nil {
			owner.Dispose()
		}
	})
	s.App.Post(func() {
		if ctx.Err() != nil {
			return
		}
		owner = s.App.Child()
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
				s.Set(owner, false)
				s.Query(owner, finish)
				return
			}
			answered := false
			s.Query(owner, func(on bool) {
				if answered || ctx.Err() != nil || owner.Disposed() {
					return
				}
				answered = true
				if on {
					finish(true)
					return
				}
				s.Set(owner, true)
				s.Query(owner, finish)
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
