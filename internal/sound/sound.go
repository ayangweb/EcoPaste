// Package sound owns built-in and imported clipboard sound effects shared by
// the macOS and Windows apps.
package sound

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

// BuiltIn holds the preset WAV files embedded with the app.
//
//go:embed assets/sounds/*.wav
var BuiltIn embed.FS

type Event string

const (
	Copy  Event = "copy"
	Paste Event = "paste"
)

const MaxDuration = 3 * time.Second

// Each selection owns its decode and buffer. Disposing its scope also drops
// late load callbacks, even if both actions share the same decoded source.
type Clip struct {
	owner   *core.Scope
	setting settings.Sound
	sound   *audio.Sound
	err     error
}

// Player decodes and plays clipboard sound effects on NSGo's audio graph.
type Player struct {
	app *core.Scope
	// The clipboard worker only posts the newest event of a burst.
	queued      atomic.Pointer[Clip]
	Copy, Paste atomic.Pointer[Clip]
	// NSGo owns all audio operations on the graph goroutine.
	waiting        *Clip
	previewResult  chan error
	previewContext context.Context
	active         *Clip
	playback       *audio.Playback
	lastPlay       time.Time
}

// NewPlayer creates a player bounded to one playback and short sounds.
func NewPlayer(app *core.Scope) *Player {
	if err := audio.SetSoundLimits(app, audio.SoundLimits{
		MaxEncodedBytes: storage.MaxSoundBytes, MaxDuration: MaxDuration, MaxPlaybacks: 1,
	}); err != nil {
		slog.Warn("set sound limits", "module", "sound.player", "error", err)
	}
	return &Player{app: app}
}

func (p *Player) slot(event Event) *atomic.Pointer[Clip] {
	if event == Paste {
		return &p.Paste
	}
	return &p.Copy
}

// Configure prepares the configured copy and paste sounds.
func (p *Player) Configure(cfg settings.Sounds, resources string, reload bool) {
	if p == nil {
		return
	}
	p.app.Post(func() {
		p.prepare(&p.Copy, cfg.Copy, resources, reload)
		p.prepare(&p.Paste, cfg.Paste, resources, reload)
	})
}

func (p *Player) prepare(slot *atomic.Pointer[Clip], setting settings.Sound, resources string, reload bool) {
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
	clip := &Clip{owner: p.app.Child(), setting: setting}
	slot.Store(clip)
	finish := func(s *audio.Sound, err error) {
		clip.sound, clip.err = s, err
		if p.waiting == clip {
			p.playReady()
		}
	}
	if setting.Effect != settings.SoundCustom {
		data, err := BuiltIn.ReadFile("assets/sounds/" + string(setting.Effect) + ".wav")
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

// Trigger never waits on I/O, decoding or playback. Disabled actions have
// no clip and never enter the graph.
func (p *Player) Trigger(event Event) {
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

// Preview plays the selected sound for an action and reports decode or
// playback failures.
func (p *Player) Preview(ctx context.Context, event Event) error {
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

func (p *Player) finishRequest(err error) {
	if p.previewResult != nil {
		p.previewResult <- err
	}
	p.waiting, p.previewResult, p.previewContext = nil, nil, nil
}

// During decoding only the latest request survives. Background events
// stay silent on failure, while an explicit preview reports the reason.
func (p *Player) playReady() {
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

// Validate decodes the same bytes that will be saved, while the previous
// selection remains available. Only the settings worker waits for the decoder.
func (p *Player) Validate(ctx context.Context, data []byte) error {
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
			case err != nil || s.Duration() <= 0 || s.Duration() > MaxDuration:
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
