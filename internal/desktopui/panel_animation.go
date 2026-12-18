package desktopui

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// panelFadeDuration mirrors the macOS panel's 0.14s easeOut fade-in.
const panelFadeDuration = 140 * time.Millisecond

// startPanelFadeIn restarts the panel's opacity fade whenever the window
// becomes active. Reduced motion jumps straight to fully visible, matching
// the macOS animateIn early return.
func (s *panelState) startPanelFadeIn(cx *core.Scope) {
	if s.panelFade == nil {
		return
	}
	if core.Untracked(cx, cx.Env().ReduceMotion) {
		s.panelFade.Set(1)
	} else {
		s.panelFade.Set(0)
		// Own the run by the panel scope: the lifecycle effect reruns and would
		// otherwise stop the animation through its own cleanup.
		s.scope.Run(func() {
			cx.StartAnimation(core.Timing(s.panelFade, 1, core.TimingConfig{
				Duration: panelFadeDuration,
				Easing:   core.BezierEasing(core.EaseOut),
			}), nil)
		})
	}
	if s.panelFadeEpoch != nil {
		s.panelFadeEpoch.Update(func(epoch int) int { return epoch + 1 })
	}
}
