//go:build windows

package desktopapp

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	settingsTabBarHeight    = 80.0
	settingsMinWindowHeight = 420.0
	settingsMaxWindowHeight = 680.0
	settingsWindowMargin    = 24.0
)

// resizeSettingsWindow follows the active page height the way the macOS
// settings window does: minimum 420, maximum 680, capped by the usable work
// area while keeping the window inside it.
func resizeSettingsWindow(scope *core.Scope, pageHeight float64) {
	if scope == nil || pageHeight <= 0 {
		return
	}
	scope.Post(func() { applySettingsHeight(scope, pageHeight) })
}

func applySettingsHeight(scope *core.Scope, pageHeight float64) {
	window := scope.CurrentWindow()
	if window == nil {
		return
	}
	frame := window.Frame()
	client := scope.Env().Window()
	if frame.Width <= 0 || frame.Height <= 0 || client.Height <= 0 {
		return
	}
	chrome := max(float64(frame.Height-client.Height), 0)
	work, hasWork := settingsWorkArea(frame, desktop.Monitors(scope))
	workHeight := 0.0
	if hasWork {
		workHeight = float64(work.Size.Height)
	}
	next := frame
	next.Height = core.Points(settingsOuterHeight(pageHeight, chrome, workHeight))
	if hasWork {
		next = fitSettingsFrame(next, work)
	}
	if next.Height == frame.Height && next.X == frame.X && next.Y == frame.Y {
		return
	}
	next.Move = true
	desktop.SetWindowFrame(scope, next)
}

func settingsOuterHeight(pageHeight, chrome, workHeight float64) float64 {
	maxClient := settingsMaxWindowHeight
	if workHeight > 0 {
		maxClient = min(maxClient, workHeight-chrome-2*settingsWindowMargin)
	}
	maxClient = max(maxClient, 1)
	minClient := min(settingsMinWindowHeight, maxClient)
	targetClient := min(max(settingsTabBarHeight+pageHeight, minClient), maxClient)
	return targetClient + chrome
}

func settingsWorkArea(frame core.WindowFrame, displays []core.DisplayInfo) (core.Bounds, bool) {
	if len(displays) == 0 {
		return core.Bounds{}, false
	}
	centerX := frame.X + frame.Width/2
	centerY := frame.Y + frame.Height/2
	for _, display := range displays {
		work := displayWorkArea(display)
		if centerX >= work.Origin.X && centerX <= work.Origin.X+work.Size.Width && centerY >= work.Origin.Y && centerY <= work.Origin.Y+work.Size.Height {
			return work, true
		}
	}
	for _, display := range displays {
		if display.Main {
			return displayWorkArea(display), true
		}
	}
	return displayWorkArea(displays[0]), true
}

func displayWorkArea(display core.DisplayInfo) core.Bounds {
	if display.VisibleFrame.Size.Width > 0 && display.VisibleFrame.Size.Height > 0 {
		return display.VisibleFrame
	}
	return display.Frame
}

func fitSettingsFrame(frame core.WindowFrame, work core.Bounds) core.WindowFrame {
	minX := work.Origin.X + settingsWindowMargin
	maxX := work.Origin.X + work.Size.Width - settingsWindowMargin - frame.Width
	if maxX < minX {
		maxX = minX
	}
	frame.X = min(max(frame.X, minX), maxX)
	minY := work.Origin.Y + settingsWindowMargin
	maxY := work.Origin.Y + work.Size.Height - settingsWindowMargin - frame.Height
	if maxY < minY {
		maxY = minY
	}
	frame.Y = min(max(frame.Y, minY), maxY)
	return frame
}
