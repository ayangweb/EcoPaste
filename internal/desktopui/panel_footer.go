package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func panelFooter(cx *core.Scope, state *panelState) core.Node {
	count := core.Dynamic(func(cx *core.Scope) core.Node {
		i18n.Watch(cx)
		c := ui.ColorsOf(cx)
		return core.Text{
			ContentFunc: func() string {
				if state.selecting() {
					return i18n.Tf(i18n.SelectedCount, state.multi.Len())
				}
				if state.loading.Get() {
					return i18n.T(i18n.PanelLoading)
				}
				return labelCount(state.total.Get())
			},
			MaxLines: 1,
			Style:    core.Style{FontSize: 11},
			StyleFunc: func() core.Style {
				if state.selecting() {
					return core.Style{Color: panelLabelInk(c.Now(), cx.Dark())}
				}
				if state.loading.Get() {
					return core.Style{Color: panelTertiaryInk(c.Now(), cx.Dark())}
				}
				return core.Style{Color: panelSecondaryInk(c.Now(), cx.Dark())}
			},
		}
	})
	right := core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyEnd,
			FlexGrow: 1, MinWidth: core.Pt(0), Gap: 8,
		},
		Children: []core.Node{selectionTools(cx, state), panelShortcutHelp(cx, state)},
	}
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter,
			Height: core.Pt(30), Padding: core.Symmetric(0, 14), Gap: 8,
			FlexShrink: core.NoShrink,
		},
		TestID:   "history-footer",
		Children: []core.Node{count, right},
	}
}
