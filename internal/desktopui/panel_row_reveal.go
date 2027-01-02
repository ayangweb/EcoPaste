package desktopui

import (
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

const historyRowRevealDuration = 180 * time.Millisecond

// The active layer alone supplies natural height. Both layers keep the same
// available width and their own text, file or image layout throughout a fade.
// Animating the layout commit also moves metadata and the following cards.
func historyRowHoverContent(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, dark bool) core.Node {
	revealed := core.Untracked(cx, func() bool { return state.hoveredID.Get() == item.ID })
	active := core.NewSignal(cx, revealed)
	moving := core.NewSignal(cx, false)
	initial := 0.0
	if revealed {
		initial = 1
	}
	fade := core.NewAnimatedValue(cx, initial)
	noteFade := core.Sub(core.Constant(1), fade)
	var generation uint64
	cx.Effect(func() {
		reveal := state.hoveredID.Get() == item.ID
		reduce := cx.Env().ReduceMotion()
		cx.Untrack(func() {
			if reveal == active.Get() && (!reduce || !moving.Get()) {
				return
			}
			generation++
			token := generation
			target := 0.0
			if reveal {
				target = 1
			}
			if reduce {
				fade.Set(target)
				moving.Set(false)
				active.Set(reveal)
				return
			}
			cx.AnimateLayout(core.LayoutAnimation{Update: &core.LayoutTransition{
				Curve: core.LayoutEaseOut, Duration: historyRowRevealDuration,
			}})
			moving.Set(true)
			active.Set(reveal)
			// The row scope owns the run so a hover reversal continues from the
			// currently drawn opacity instead of disposing the previous effect.
			cx.Run(func() {
				cx.StartAnimation(core.Timing(fade, target, core.TimingConfig{
					Duration: historyRowRevealDuration, Easing: core.BezierEasing(core.EaseOut),
				}), func(finished bool) {
					if finished && generation == token {
						moving.Set(false)
					}
				})
			})
		})
	})
	layer := func(original bool, opacity core.AnimatedNode, content core.Node) core.Node {
		name := "note"
		if original {
			name = "original"
		}
		return core.View{
			TestID: "history-row-reveal-" + name + "-" + item.ID,
			Style: core.Style{
				Width: core.Pct(100), MinWidth: core.Pt(0),
				PointerEvents: core.PointerEventsNone,
				Animated:      &core.AnimatedStyle{Opacity: opacity},
			},
			StyleFunc: func() core.Style {
				if active.Get() == original {
					return core.Style{Position: core.Relative}
				}
				s := core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0)}
				if !moving.Get() {
					s.Visibility = core.VisibilityHidden
				}
				return s
			},
			AccessibilityElementsHidden: func() bool { return active.Get() != original },
			Children:                    []core.Node{content},
		}
	}
	return core.View{
		TestID: "history-row-reveal-" + item.ID,
		Style: core.Style{
			Width: core.Pct(100), MinWidth: core.Pt(0),
			Position: core.Relative, Overflow: core.Hidden,
		},
		Children: []core.Node{
			layer(false, noteFade, historyRowNote(cx, state, item, display, dark)),
			layer(true, fade, historyRowContent(cx, state, item, display, true, dark)),
		},
	}
}
