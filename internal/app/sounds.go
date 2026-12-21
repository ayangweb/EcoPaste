package app

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sound"
	"github.com/nsgo-dev/nsgo/core"
)

type soundEvent sound.Event

const (
	copySound        soundEvent = soundEvent(sound.Copy)
	pasteSound       soundEvent = soundEvent(sound.Paste)
	maxSoundDuration            = sound.MaxDuration
)

// soundPlayer keeps the macOS runtime's method names and event type over the
// shared player.
type soundPlayer struct {
	*sound.Player
}

func newSoundPlayer(app *core.Scope) *soundPlayer {
	return &soundPlayer{Player: sound.NewPlayer(app)}
}

func (p *soundPlayer) configure(cfg settings.Sounds, resources string, reload bool) {
	if p == nil {
		return
	}
	p.Player.Configure(cfg, resources, reload)
}

func (p *soundPlayer) trigger(event soundEvent) {
	if p == nil {
		return
	}
	p.Player.Trigger(sound.Event(event))
}

func (p *soundPlayer) preview(ctx context.Context, event soundEvent) error {
	return p.Player.Preview(ctx, sound.Event(event))
}

func (p *soundPlayer) validate(ctx context.Context, data []byte) error {
	return p.Player.Validate(ctx, data)
}
