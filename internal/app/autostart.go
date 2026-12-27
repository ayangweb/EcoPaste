package app

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/autostart"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
)

// autostartService keeps the macOS app-facing names over the shared service.
type autostartService struct {
	*autostart.Service
}

func newAutostart(app *core.Scope) *autostartService {
	return &autostartService{Service: autostart.New(app)}
}

func (s *autostartService) applySetting(enabled bool, persist func() error) error {
	return s.ApplySetting(enabled, persist)
}

func (s *autostartService) syncStored(ctx context.Context, store *settings.Store) error {
	return s.SyncStored(ctx, store)
}

func (s *autostartService) syncAsync(store *settings.Store) {
	s.SyncAsync(store)
}
