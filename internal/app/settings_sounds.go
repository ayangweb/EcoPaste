package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func soundValues(s settings.Sound) presentation.SoundSettings {
	return presentation.SoundSettings{Enabled: s.Enabled, Effect: string(s.Effect), CustomName: s.CustomName}
}

func (event soundEvent) selection(s settings.Sounds) settings.Sound {
	if event == pasteSound {
		return s.Paste
	}
	return s.Copy
}

func (r *clipboardRuntime) applySound(ctx context.Context, event soundEvent, command string, value any) error {
	if command == "preview" {
		return r.sounds.preview(ctx, event)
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
		if err := r.sounds.validate(ctx, data); err != nil {
			return err
		}
	}

	// Protect the file and its settings reference together, including against
	// an import of the same bytes for the other action or a data-root swap.
	r.dataMu.Lock()
	defer r.dataMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	current := r.store.Snapshot().Clipboard.Sounds
	previous := event.selection(current)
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
			if _, err := storage.ReadSound(ctx, r.paths.Resources, next.CustomHash); err != nil {
				return i18n.Error(i18n.ErrorSoundMissing)
			}
		}
	case "import":
		hash, err := storage.SaveSound(ctx, r.paths.Resources, data)
		if err != nil {
			return i18n.Error(i18n.ErrorSoundSave)
		}
		next.Effect = settings.SoundCustom
		next.CustomName = name
		next.CustomHash = hash
	case "remove":
		next.CustomName, next.CustomHash = "", ""
		if next.Effect == settings.SoundCustom {
			next.Effect = event.selection(settings.Default().Clipboard.Sounds).Effect
		}
	default:
		return fmt.Errorf(i18n.T(i18n.ErrorUnknownSetting), command)
	}
	updated, err := r.store.Update(map[string]any{
		"clipboard": map[string]any{"sounds": map[string]any{string(event): next}},
	})
	if err != nil {
		r.removeUnusedSound(ctx, current, next.CustomHash)
		return i18n.Error(i18n.ErrorSoundSave)
	}
	r.sounds.configure(updated.Clipboard.Sounds, r.paths.Resources, false)
	r.removeUnusedSound(ctx, updated.Clipboard.Sounds, previous.CustomHash)
	return nil
}

func (r *clipboardRuntime) removeUnusedSound(ctx context.Context, s settings.Sounds, hash string) {
	if hash == "" || hash == s.Copy.CustomHash || hash == s.Paste.CustomHash {
		return
	}
	if err := storage.RemoveSound(ctx, r.paths.Resources, hash); err != nil {
		slog.Warn("remove unused sound", "module", "app.sounds", "error", err)
	}
}
