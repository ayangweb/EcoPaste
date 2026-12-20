package desktopui

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// settingsPageTransitionDuration mirrors the macOS settings window's 0.18s
// page fade and frame resize animation.
const settingsPageTransitionDuration = 180 * time.Millisecond

// startSettingsPageFade fades the newly selected page in like the macOS
// settings window's animateIn, skipping the fade when the window is hidden or
// reduced motion is on.
func startSettingsPageFade(cx *core.Scope, state *settingsState) {
	if cx == nil || state == nil || state.pageFade == nil {
		return
	}
	window := cx.CurrentWindow()
	if core.Untracked(cx, cx.Env().ReduceMotion) || window == nil || !core.Untracked(cx, window.Visible) {
		state.pageFade.Set(1)
		return
	}
	state.pageFade.Set(0)
	cx.StartAnimation(core.Timing(state.pageFade, 1, core.TimingConfig{
		Duration: settingsPageTransitionDuration,
		Easing:   core.BezierEasing(core.EaseOut),
	}), nil)
}
