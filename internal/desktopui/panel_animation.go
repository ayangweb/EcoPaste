package desktopui

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// panelFadeDuration mirrors the macOS panel's 0.14s easeOut fade-in.
const panelFadeDuration = 140 * time.Millisecond

// panelFadeOutDuration is the closing fade's length. It stays shorter than
// the 120ms paste delay so a hide-and-paste finishes hiding the windows before
// the keystroke is injected, and eases in so the card lingers then vanishes.
const panelFadeOutDuration = 100 * time.Millisecond

// capsuleFadeStyleFor returns the capsule window's own opacity fade, created
// once on the capsule scope's tree. Re-rendering the rail (filter changes,
// theme, list updates) must keep the running fade's value instead of binding
// a fresh value, which would show the window at full opacity for a frame.
func (s *panelState) capsuleFadeStyleFor(cx *core.Scope) *core.AnimatedStyle {
	if s.capsuleFadeScope != cx || s.capsuleFadeStyle == nil {
		fade := core.NewAnimatedValue(cx, 0)
		s.capsuleFadeScope = cx
		s.capsuleFade = fade
		s.capsuleFadeStyle = &core.AnimatedStyle{Opacity: fade}
	}
	return s.capsuleFadeStyle
}

// resetPanelFade parks both panel windows at zero opacity and stops any
// running fade. Platforms that keep a hidden window's last composed frame
// call this before showing the panel again, so the window is revealed
// transparent instead of flashing its previous opaque frame.
func (s *panelState) resetPanelFade() {
	if s.panelFade != nil {
		s.panelFade.Set(0)
	}
	if s.capsuleFade != nil {
		s.capsuleFade.Set(0)
	}
}

// requestPanelFadeIn starts the opening fade once the panel has rows to fade
// in. A cold open loads its first history page asynchronously, so the fade's
// wall clock must not start before that page lands: the window would still be
// an empty shell for the first 30–50ms and the real content would then appear
// at partial opacity instead of fading in from zero. A warm reopen already
// holds the previous rows and fades at once.
func (s *panelState) requestPanelFadeIn(cx *core.Scope) {
	if s.panelFade == nil {
		return
	}
	ready := core.Untracked(cx, func() bool {
		return len(s.rows.Get()) > 0 || !s.loading.Get()
	})
	if ready {
		s.fadePending = false
		s.startPanelFadeIn(cx)
		return
	}
	s.fadePending = true
}

// settlePendingPanelFade starts a fade that requestPanelFadeIn deferred until
// the first history page finished loading. It reads loading before checking
// the pending flag so the calling effect stays subscribed to it.
func (s *panelState) settlePendingPanelFade(cx *core.Scope) {
	loading := s.loading.Get()
	if !s.fadePending || loading {
		return
	}
	s.fadePending = false
	s.startPanelFadeIn(cx)
}

// startPanelFadeOut fades both panel windows from their current opacity to
// zero and reports through done whether the main window reached zero opacity.
// The windows stay visible during the fade; the caller hides them after done.
// Reduced motion zeroes both windows and finishes at once.
func (s *panelState) startPanelFadeOut(done func(finished bool)) {
	if s.panelFade == nil {
		if done != nil {
			done(true)
		}
		return
	}
	if core.Untracked(s.scope, s.scope.Env().ReduceMotion) {
		s.resetPanelFade()
		if done != nil {
			done(true)
		}
		return
	}
	finished := false
	finish := func(ok bool) {
		if finished {
			return
		}
		finished = true
		if done != nil {
			done(ok)
		}
	}
	s.runPanelFadeOut(s.scope, s.panelFade, finish)
	if s.capsuleFade != nil && s.capsuleFadeScope != nil {
		s.runPanelFadeOut(s.capsuleFadeScope, s.capsuleFade, nil)
	}
}

func (s *panelState) runPanelFadeOut(scope *core.Scope, fade *core.AnimatedValue, done func(finished bool)) {
	scope.Run(func() {
		scope.StartAnimation(core.Timing(fade, 0, core.TimingConfig{
			Duration: panelFadeOutDuration,
			Easing:   core.BezierEasing(core.EaseIn),
		}), done)
	})
}

// startPanelFadeIn restarts the panel's opacity fade whenever the window is
// revealed again, matching macOS windowDidOrderOnScreen. Regaining focus
// while already visible must not call this. Reduced motion jumps straight to
// fully visible, matching the macOS animateIn early return.
func (s *panelState) startPanelFadeIn(cx *core.Scope) {
	if s.panelFade == nil {
		return
	}
	reduce := core.Untracked(cx, cx.Env().ReduceMotion)
	s.runPanelFade(s.scope, s.panelFade, reduce)
	if s.capsuleFade != nil && s.capsuleFadeScope != nil {
		s.runPanelFade(s.capsuleFadeScope, s.capsuleFade, reduce)
	}
}

func (s *panelState) runPanelFade(scope *core.Scope, fade *core.AnimatedValue, reduce bool) {
	if reduce {
		fade.Set(1)
		return
	}
	fade.Set(0)
	// Own the run by the panel scope: the lifecycle effect reruns and would
	// otherwise stop the animation through its own cleanup.
	scope.Run(func() {
		scope.StartAnimation(core.Timing(fade, 1, core.TimingConfig{
			Duration: panelFadeDuration,
			Easing:   core.BezierEasing(core.EaseOut),
		}), nil)
	})
}
