package desktopapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sound"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

func soundSettingsValues(value settings.Sound) presentation.SoundSettings {
	return presentation.SoundSettings{
		Enabled: value.Enabled, Effect: string(value.Effect), CustomName: value.CustomName,
	}
}

func soundSelection(event sound.Event, values settings.Sounds) settings.Sound {
	if event == sound.Paste {
		return values.Paste
	}
	return values.Copy
}

// desktopSounds owns the desktop runtime's sound selections and serializes
// settings updates with imported-file cleanup.
type desktopSounds struct {
	player    *sound.Player
	store     *settings.Store
	resources string
	mu        sync.Mutex
}

func newDesktopSounds(app *core.Scope, store *settings.Store, resources string) *desktopSounds {
	s := &desktopSounds{player: sound.NewPlayer(app), store: store, resources: resources}
	s.player.Configure(store.Snapshot().Clipboard.Sounds, resources, false)
	return s
}

func (s *desktopSounds) trigger(event sound.Event) {
	if s == nil {
		return
	}
	s.player.Trigger(event)
}

func (s *desktopSounds) Apply(ctx context.Context, event sound.Event, command string, value any) error {
	if s == nil {
		return i18n.Error(i18n.ErrorSoundSave)
	}
	if command == "preview" {
		return s.player.Preview(ctx, event)
	}
	var data []byte
	var name string
	if command == "import" {
		path, ok := value.(string)
		if !ok || !filepath.IsAbs(path) {
			return i18n.Error(i18n.ErrorSoundFile)
		}
		name = filepath.Base(path)
		var err error
		data, err = storage.ReadSoundFile(ctx, path)
		if errors.Is(err, storage.ErrSoundSize) {
			return i18n.Error(i18n.ErrorSoundSize)
		}
		if err != nil {
			return i18n.Error(i18n.ErrorSoundFile)
		}
		if err := s.player.Validate(ctx, data); err != nil {
			return err
		}
	}

	// Keep the stored file and its settings reference consistent, including
	// when both actions import the same bytes or the data root changes.
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	current := s.store.Snapshot().Clipboard.Sounds
	previous := soundSelection(event, current)
	next := previous
	switch command {
	case "enabled":
		enabled, ok := value.(bool)
		if !ok {
			return i18n.Error(i18n.ErrorSoundSave)
		}
		next.Enabled = enabled
	case "effect":
		effect, _ := value.(string)
		next.Effect = settings.SoundEffect(effect)
		if next.Effect == settings.SoundCustom {
			if _, err := storage.ReadSound(ctx, s.resources, next.CustomHash); err != nil {
				return i18n.Error(i18n.ErrorSoundMissing)
			}
		}
	case "import":
		hash, err := storage.SaveSound(ctx, s.resources, data)
		if err != nil {
			return i18n.Error(i18n.ErrorSoundSave)
		}
		next.Effect = settings.SoundCustom
		next.CustomName = name
		next.CustomHash = hash
	case "remove":
		next.CustomName, next.CustomHash = "", ""
		if next.Effect == settings.SoundCustom {
			next.Effect = soundSelection(event, settings.Default().Clipboard.Sounds).Effect
		}
	default:
		return fmt.Errorf(i18n.T(i18n.ErrorUnknownSetting), command)
	}
	updated, err := s.store.Update(map[string]any{
		"clipboard": map[string]any{"sounds": map[string]any{string(event): next}},
	})
	if err != nil {
		s.removeUnusedSound(ctx, current, next.CustomHash)
		return i18n.Error(i18n.ErrorSoundSave)
	}
	s.player.Configure(updated.Clipboard.Sounds, s.resources, false)
	s.removeUnusedSound(ctx, updated.Clipboard.Sounds, previous.CustomHash)
	return nil
}

func (s *desktopSounds) Reload(ctx context.Context, previous settings.Sounds) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.configureLocked(ctx, s.resources, previous)
}

// Rebase reconfigures the player for a new resources directory after the data
// root moves or is overwritten.
func (s *desktopSounds) Rebase(ctx context.Context, resources string, previous settings.Sounds) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resources = resources
	s.configureLocked(ctx, resources, previous)
}

func (s *desktopSounds) configureLocked(ctx context.Context, resources string, previous settings.Sounds) {
	current := s.store.Snapshot().Clipboard.Sounds
	s.player.Configure(current, resources, true)
	s.removeUnusedSound(ctx, current, previous.Copy.CustomHash)
	s.removeUnusedSound(ctx, current, previous.Paste.CustomHash)
}

func (s *desktopSounds) removeUnusedSound(ctx context.Context, values settings.Sounds, hash string) {
	if hash == "" || hash == values.Copy.CustomHash || hash == values.Paste.CustomHash {
		return
	}
	if err := storage.RemoveSound(ctx, s.resources, hash); err != nil {
		slog.Warn("remove unused sound", "module", "desktopapp.sounds", "error", err)
	}
}
