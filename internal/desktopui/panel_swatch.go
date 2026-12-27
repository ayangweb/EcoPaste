package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// The inline color marker follows the macOS history row: a 20pt circle with
// a half-opacity outer ring, placed before the title. Translucent colors sit
// over a checkerboard so their alpha stays readable.
const (
	historyRowColorSwatchSize   = 20
	historyRowColorSwatchGap    = 8
	historyRowColorSwatchRing   = 2
	colorSwatchCheckSize        = 4
	colorSwatchCheckBaseAlpha   = 0.10
	colorSwatchCheckToneAlpha   = 0.28
	historyRowColorSwatchChecks = 5
)

type historyRowSwatch struct {
	color     core.Color
	gradients []core.Gradient
}

func historyRowSwatchFor(item presentation.HistoryRow) (historyRowSwatch, bool) {
	if item.SubKind != "color" {
		return historyRowSwatch{}, false
	}
	value := strings.TrimSpace(item.Title)
	if value == "" {
		return historyRowSwatch{}, false
	}
	if color, err := core.ParseColor(value); err == nil {
		return historyRowSwatch{color: color}, true
	}
	if gradients, err := core.ParseGradients(value); err == nil && len(gradients) > 0 {
		return historyRowSwatch{gradients: gradients}, true
	}
	return historyRowSwatch{}, false
}

func historyRowColorSwatch(cx *core.Scope, itemID string, swatch historyRowSwatch) core.Node {
	colors := ui.ColorsOf(cx)
	checker := historyRowSwatchNeedsChecker(swatch)
	style := core.Style{
		Width: core.Pt(historyRowColorSwatchSize), Height: core.Pt(historyRowColorSwatchSize),
		FlexShrink: core.NoShrink, CornerRadius: core.Points(historyRowColorSwatchSize) / 2,
		BorderCurve: core.BorderCurveContinuous, Overflow: core.Hidden,
	}
	if checker {
		style.Background = ui.Alpha(colors.Text(), colorSwatchCheckBaseAlpha)
	}
	children := make([]core.Node, 0, historyRowColorSwatchChecks*historyRowColorSwatchChecks/2+2)
	if checker {
		tone := ui.Alpha(colors.Text(), colorSwatchCheckToneAlpha)
		for row := 0; row < historyRowColorSwatchChecks; row++ {
			for column := 0; column < historyRowColorSwatchChecks; column++ {
				if (row+column)%2 == 0 {
					continue
				}
				children = append(children, core.View{Style: core.Style{
					Position: core.Absolute,
					Left:     core.Pt(core.Points(column * colorSwatchCheckSize)),
					Top:      core.Pt(core.Points(row * colorSwatchCheckSize)),
					Width:    core.Pt(colorSwatchCheckSize), Height: core.Pt(colorSwatchCheckSize),
					Background: tone,
				}})
			}
		}
	}
	outer := historyRowSwatchCircle(swatch, 0.5)
	outer.Style.Left, outer.Style.Top = core.Pt(0), core.Pt(0)
	outer.Style.Width, outer.Style.Height = core.Pt(historyRowColorSwatchSize), core.Pt(historyRowColorSwatchSize)
	outer.Style.CornerRadius = core.Points(historyRowColorSwatchSize) / 2
	inner := historyRowSwatchCircle(swatch, 1)
	innerSize := historyRowColorSwatchSize - 2*historyRowColorSwatchRing
	inner.Style.Left, inner.Style.Top = core.Pt(historyRowColorSwatchRing), core.Pt(historyRowColorSwatchRing)
	inner.Style.Width, inner.Style.Height = core.Pt(core.Points(innerSize)), core.Pt(core.Points(innerSize))
	inner.Style.CornerRadius = core.Points(innerSize) / 2
	children = append(children, outer, inner)
	return core.View{
		TestID:   "history-color-swatch-" + itemID,
		Style:    style,
		Children: children,
	}
}

func historyRowSwatchCircle(swatch historyRowSwatch, scale float32) core.View {
	style := core.Style{
		Position: core.Absolute, BorderCurve: core.BorderCurveContinuous,
	}
	if scale == 1 {
		if len(swatch.gradients) > 0 {
			style.Gradients = swatch.gradients
		} else {
			style.Background = swatch.color
		}
		return core.View{Style: style}
	}
	if len(swatch.gradients) > 0 {
		gradients := make([]core.Gradient, len(swatch.gradients))
		for index, gradient := range swatch.gradients {
			stops := make([]core.ColorStop, len(gradient.Stops))
			for stopIndex, stop := range gradient.Stops {
				stops[stopIndex] = core.ColorStop{Color: scaledSwatchColor(stop.Color, scale), At: stop.At}
			}
			gradient.Stops = stops
			gradients[index] = gradient
		}
		style.Gradients = gradients
	} else {
		style.Background = scaledSwatchColor(swatch.color, scale)
	}
	return core.View{Style: style}
}

func scaledSwatchColor(color core.Color, scale float32) core.Color {
	red, green, blue, alpha := color.Components()
	hex := uint32(red*255+0.5)<<16 | uint32(green*255+0.5)<<8 | uint32(blue*255+0.5)
	return core.RGBA(hex, float32(alpha)*scale)
}

func historyRowSwatchNeedsChecker(swatch historyRowSwatch) bool {
	if len(swatch.gradients) > 0 {
		for _, gradient := range swatch.gradients {
			for _, stop := range gradient.Stops {
				if _, _, _, alpha := stop.Color.Components(); alpha < 1 {
					return true
				}
			}
		}
		return false
	}
	_, _, _, alpha := swatch.color.Components()
	return alpha < 1
}
