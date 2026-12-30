package desktopui

import "github.com/nsgo-dev/nsgo/core"

// NSGo v0.8 removed the ui.Text/ui.Textf/ui.Icon/ui.IconOf element helpers.
// These local equivalents keep the same element shape at the call sites.

func uiText(content string, size core.Points, weight core.FontWeight, c func() core.Color) core.Text {
	return core.Text{
		Content:   content,
		Style:     core.Style{FontSize: size, FontWeight: weight},
		StyleFunc: func() core.Style { return core.Style{Color: c()} },
	}
}

func uiTextf(fn func() string, size core.Points, weight core.FontWeight, c func() core.Color) core.Text {
	t := uiText("", size, weight, c)
	t.ContentFunc = fn
	return t
}

func uiIcon(svg func() *core.SVG, size core.Points, tint func() core.Color) core.Node {
	i := uiIconOf(svg, size, tint).(core.Icon)
	if svg != nil {
		i.SVG = svg()
		i.SVGFunc = nil
	}
	return i
}

func uiIconOf(svg func() *core.SVG, size core.Points, tint func() core.Color) core.Node {
	return core.Icon{
		Style:     core.Style{Width: core.Pt(size), Height: core.Pt(size)},
		StyleFunc: func() core.Style { return core.Style{Color: tint()} },
		SVGFunc:   svg,
	}
}
