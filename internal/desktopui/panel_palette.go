package desktopui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// 面板文字墨色对齐 macOS 在浅色磨砂卡片上的实际取值：labelColor 约为
// #232424，secondaryLabelColor 约 60% 强度，tertiaryLabelColor 约 30%。
// NSGo 浅色调色板的 p.Text 为 #333333，比 macOS labelColor 浅，因此面板在
// 浅色下单独派生文字色；深色下 p.Text 已接近 macOS labelColor，沿用调色板。
const (
	panelLightLabelShade = 0.32
	panelSecondaryLight  = 0.60
	panelSecondaryDark   = 0.55
	panelTertiaryLight   = 0.30
	panelTertiaryDark    = 0.30
)

func panelLabelInk(p ui.Palette, dark bool) core.Color {
	if dark {
		return p.Text
	}
	return ui.Mix(p.Text, core.RGB(0x000000), panelLightLabelShade)
}

func panelSecondaryInk(p ui.Palette, dark bool) core.Color {
	if dark {
		return ui.Alpha(panelLabelInk(p, dark), panelSecondaryDark)
	}
	return ui.Alpha(panelLabelInk(p, dark), panelSecondaryLight)
}

func panelTertiaryInk(p ui.Palette, dark bool) core.Color {
	if dark {
		return ui.Alpha(panelLabelInk(p, dark), panelTertiaryDark)
	}
	return ui.Alpha(panelLabelInk(p, dark), panelTertiaryLight)
}
