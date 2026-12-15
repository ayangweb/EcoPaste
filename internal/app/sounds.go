package app

import (
	"context"
	"embed"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/audio"
	"github.com/nsgo-dev/nsgo/core"
)

//go:embed assets/sounds/*.wav
var builtInSounds embed.FS

type soundEvent string

const (
	copySound        soundEvent = "copy"
	pasteSound       soundEvent = "paste"
	maxSoundDuration            = 3 * time.Second
)

// Each selection owns its decode and buffer. Disposing its scope also drops
// late load callbacks, even if both actions share the same decoded source.
type soundClip struct {
	owner   *core.Scope
	setting settings.Sound
	sound   *audio.Sound
	err     error
}

type soundPlayer struct {
	app *core.Scope
	// The clipboard worker only posts the newest event of a burst.
	queued      atomic.Pointer[soundClip]
	copy, paste atomic.Pointer[soundClip]
	// NSGo owns all audio operations on the graph goroutine.
	waiting        *soundClip
	previewResult  chan error
	previewContext context.Context
	active         *soundClip
	playback       *audio.Playback
	lastPlay       time.Time
}

func newSoundPlayer(app *core.Scope) *soundPlayer {
	if err := audio.SetSoundLimits(app, audio.SoundLimits{
		MaxEncodedBytes: storage.MaxSoundBytes, MaxDuration: maxSoundDuration, MaxPlaybacks: 1,
	}); err != nil {
		slog.Warn("set sound limits", "module", "app.sounds", "error", err)
	}
	return &soundPlayer{app: app}
}

func (p *soundPlayer) slot(event soundEvent) *atomic.Pointer[soundClip] {
	if event == pasteSound {
		return &p.paste
	}
	return &p.copy
}

func (p *soundPlayer) configure(cfg settings.Sounds, resources string, reload bool) {
	if p == nil {
		return
	}
	p.app.Post(func() {
		p.prepare(&p.copy, cfg.Copy, resources, reload)
		p.prepare(&p.paste, cfg.Paste, resources, reload)
	})
}

func (p *soundPlayer) prepare(slot *atomic.Pointer[soundClip], setting settings.Sound, resources string, reload bool) {
	if old := slot.Load(); old != nil {
		if old.setting == setting && old.err == nil && !(reload && setting.Effect == settings.SoundCustom) {
			return
		}
		slot.Store(nil)
		if p.waiting == old {
			p.finishRequest(nil)
		}
		if p.active == old {
			p.playback.Stop()
			p.active, p.playback = nil, nil
		}
		old.owner.Dispose()
	}
	if !setting.Enabled {
		return
	}
	clip := &soundClip{owner: p.app.Child(), setting: setting}
	slot.Store(clip)
	finish := func(s *audio.Sound, err error) {
		clip.sound, clip.err = s, err
		if p.waiting == clip {
			p.playReady()
		}
	}
	if setting.Effect != settings.SoundCustom {
		data, err := builtInSounds.ReadFile("assets/sounds/" + string(setting.Effect) + ".wav")
		if err != nil {
			finish(nil, err)
			return
		}
		audio.LoadSound(clip.owner, audio.Source{Data: data}, finish)
		return
	}
	clip.owner.Run(func() {
		ctx := clip.owner.Context()
		go func() {
			data, err := storage.ReadSound(ctx, resources, setting.CustomHash)
			clip.owner.Post(func() {
				if err != nil {
					finish(nil, i18n.Error(i18n.ErrorSoundMissing))
					return
				}
				audio.LoadSound(clip.owner, audio.Source{Data: data}, finish)
			})
		}()
	})
}

// trigger never waits on I/O, decoding or playback. Disabled actions have
// no clip and never enter the graph.
func (p *soundPlayer) trigger(event soundEvent) {
	if p == nil {
		return
	}
	clip := p.slot(event).Load()
	if clip == nil || p.queued.Swap(clip) != nil {
		return
	}
	p.app.Post(func() {
		current := p.queued.Swap(nil)
		if current.owner.Disposed() {
			return
		}
		p.finishRequest(nil)
		p.waiting = current
		p.playReady()
	})
}

func (p *soundPlayer) preview(ctx context.Context, event soundEvent) error {
	done := make(chan error, 1)
	p.app.Post(func() {
		clip := p.slot(event).Load()
		if clip == nil || ctx.Err() != nil {
			done <- nil
			return
		}
		p.finishRequest(nil)
		p.waiting, p.previewResult, p.previewContext = clip, done, ctx
		p.playReady()
	})
	return awaitSound(ctx, done)
}

func (p *soundPlayer) finishRequest(err error) {
	if p.previewResult != nil {
		p.previewResult <- err
	}
	p.waiting, p.previewResult, p.previewContext = nil, nil, nil
}

// During decoding only the latest request survives. Background events
// stay silent on failure, while an explicit preview reports the reason.
func (p *soundPlayer) playReady() {
	clip := p.waiting
	if clip.sound == nil && clip.err == nil {
		return
	}
	if clip.err != nil {
		var err error
		if p.previewResult != nil {
			err = i18n.Error(i18n.ErrorSoundPreview)
			if clip.setting.Effect == settings.SoundCustom && !errors.Is(clip.err, audio.Unavailable) {
				err = i18n.Error(i18n.ErrorSoundMissing)
			}
		}
		p.finishRequest(err)
		return
	}
	defer p.finishRequest(nil)
	now := audio.Now(p.app)
	if p.previewContext != nil {
		if p.previewContext.Err() != nil {
			return
		}
	} else if p.active == clip && now.Sub(p.lastPlay) < 80*time.Millisecond {
		return
	}
	p.playback.Stop()
	p.active, p.lastPlay = clip, now
	p.playback = clip.sound.Play(audio.Voice{Volume: 0.65})
}

// Decode the same bytes that will be saved, while the previous selection
// remains available. Only the settings worker waits for the decoder.
func (p *soundPlayer) validate(ctx context.Context, data []byte) error {
	done := make(chan error, 1)
	var owner *core.Scope
	defer p.app.Post(func() {
		if owner != nil {
			owner.Dispose()
		}
	})
	p.app.Post(func() {
		if ctx.Err() != nil {
			return
		}
		owner = p.app.Child()
		audio.LoadSound(owner, audio.Source{Data: data}, func(s *audio.Sound, err error) {
			switch {
			case errors.Is(err, audio.Unavailable):
				done <- i18n.Error(i18n.ErrorSoundPreview)
			case err != nil || s.Duration() <= 0 || s.Duration() > maxSoundDuration:
				done <- i18n.Error(i18n.ErrorSoundDecode)
			default:
				done <- nil
			}
		})
	})
	return awaitSound(ctx, done)
}

func awaitSound(ctx context.Context, done <-chan error) error {
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return i18n.Error(i18n.ErrorSoundPreview)
		}
		return ctx.Err()
	}
}
