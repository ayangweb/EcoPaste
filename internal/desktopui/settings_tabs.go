package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func settingsTabBar(cx *core.Scope, drag bool, selected *core.Signal[string], onSelect func(string)) core.Node {
	colors := ui.ColorsOf(cx)
	tabs := settingsTabs()
	buttons := make([]core.Node, 0, len(tabs))
	for _, tab := range tabs {
		tab := tab
		title := func() string {
			i18n.Watch(cx)
			return i18n.T(tab.title)
		}
		buttons = append(buttons, core.View{
			TestID: "settings-tab-" + settingsTabID(tab),
			StyleFunc: func() core.Style {
				return settingsTabButtonStyle(selected.Get() == tab.id, colors, cx.Dark())
			},
			Role:      core.RoleTab,
			LabelFunc: title,
			OnPress: func(core.PressEvent) {
				selected.Set(tab.id)
				if onSelect != nil {
					onSelect(tab.id)
				}
			},
			Children: []core.Node{
				settingsTabIcon(tab, selected),
				core.Text{
					ContentFunc: title,
					StyleFunc: func() core.Style {
						return settingsTabTextStyle(selected.Get() == tab.id, colors)
					},
				},
			},
		})
	}
	view := core.View{
		TestID: "settings-tab-bar",
		Style: core.Style{
			Direction:      core.Row,
			Height:         core.Pt(80),
			Padding:        core.Symmetric(6, 4),
			Gap:            2,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Borders:        core.Edges{Bottom: 1},
			FlexShrink:     core.NoShrink,
		},
		StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} },
		Children:  buttons,
	}
	if drag {
		view.Desktop = core.DesktopViewProps{WindowDrag: core.WindowDragOn}
	}
	return view
}

func settingsTabButtonStyle(active bool, colors ui.Colors, dark bool) core.Style {
	return core.Style{
		Direction:      core.Column,
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		Width:          core.Pt(64),
		Height:         core.Pt(64),
		Gap:            2,
		CornerRadius:   13,
		Background:     settingsTabBackground(active, colors, dark),
	}
}

func settingsTabTextStyle(active bool, colors ui.Colors) core.Style {
	return core.Style{
		FontSize:   11,
		FontWeight: core.FontWeightMedium,
		Color:      settingsTabColor(active, colors),
	}
}

func settingsTabIcon(tab settingsTab, selected *core.Signal[string]) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		active := func() bool { return selected.Get() == tab.id }
		return core.View{
			Style: core.Style{Position: core.Relative, Width: core.Pt(32), Height: core.Pt(32)},
			Children: []core.Node{
				core.View{
					StyleFunc: func() core.Style {
						style := settingsTabIconLayerStyle()
						if active() {
							style.Opacity = core.Alpha(0)
						} else {
							style.Opacity = core.Alpha(1)
						}
						return style
					},
					Children: []core.Node{
						kubai.Icon{Symbol: tab.icon(), Size: 22, Color: settingsTabIconColor(false, colors), Hovered: active},
					},
				},
				core.Show{
					When: active,
					Then: func(*core.Scope) core.Node {
						return core.View{
							Style: settingsTabIconLayerStyle(),
							Children: []core.Node{
								kubai.Icon{Symbol: tab.icon(), Size: 22, Color: settingsTabIconColor(true, colors), Hovered: func() bool { return true }},
							},
						}
					},
				},
			},
		}
	})
}

func settingsTabIconLayerStyle() core.Style {
	return core.Style{
		Position:       core.Absolute,
		Top:            core.Pt(0),
		Left:           core.Pt(0),
		Width:          core.Pt(32),
		Height:         core.Pt(32),
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
	}
}

func settingsTabBackground(active bool, colors ui.Colors, dark bool) core.Color {
	if !active {
		return 0
	}
	alpha := float32(0.13)
	if dark {
		alpha = 0.20
	}
	return ui.Alpha(colors.Accent(), alpha)
}

// settingsTabIconColor 返回标签图标颜色。Kubai 图标按参考蓝的相对明暗重新着色，
// 传入带透明度的 Muted 会按预乘后的分量计算，导致未选中图标浅色下偏深、深色下偏亮；
// 先按页面底色合成为不透明色，让图标与下方标签文字的观感一致。
func settingsTabIconColor(active bool, colors ui.Colors) core.Color {
	if active {
		return colors.Accent()
	}
	return colors.Muted().Over(colors.Background())
}

func settingsTabColor(active bool, colors ui.Colors) core.Color {
	if active {
		return colors.Accent()
	}
	return colors.Muted()
}
