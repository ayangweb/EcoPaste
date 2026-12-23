//go:build windows || linux

package desktopapp

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	settingsTabBarHeight    = 80.0
	settingsMinWindowHeight = 420.0
	settingsMaxWindowHeight = 680.0
	settingsWindowMargin    = 24.0
	settingsResizeDuration  = 180 * time.Millisecond
)

// settingsWindowResizer follows the active page height the way the macOS
// settings window does: minimum 420, maximum 680, capped by the usable work
// area while keeping the window inside it. While the window is visible, the
// frame eases to its new height on the display frame clock instead of jumping.
type settingsWindowResizer struct {
	scope *core.Scope
	// fixedPosition marks platforms where the compositor alone places
	// toplevels (Wayland), so the height must fit below the window's current
	// top edge instead of moving the window back into the work area.
	fixedPosition bool
	watched       bool
	active        bool
	stop          func()
	shown         core.WindowFrame
	target        core.WindowFrame
}

func newSettingsWindowResizer() *settingsWindowResizer {
	return &settingsWindowResizer{}
}

func (r *settingsWindowResizer) resize(scope *core.Scope, pageHeight float64) {
	if scope == nil || pageHeight <= 0 {
		return
	}
	scope.Post(func() { r.apply(scope, pageHeight) })
}

func (r *settingsWindowResizer) apply(scope *core.Scope, pageHeight float64) {
	window := scope.CurrentWindow()
	if window == nil {
		return
	}
	if r.scope != scope {
		r.stopAnimation()
		r.scope = scope
		r.watched = false
		r.shown = core.WindowFrame{}
		r.target = core.WindowFrame{}
	}
	r.watch(scope, window)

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
	// Mid-animation, continue from the frame last sent so retargeting does not
	// step back to a frame report that trails the frame clock.
	anchor := frame
	if r.active {
		anchor = r.shown
	}
	target := settingsTargetFrame(anchor, chrome, pageHeight, workHeight, work, hasWork)
	if r.fixedPosition {
		target = settingsFixedPositionTarget(anchor, target, work, hasWork)
	}
	if r.active && settingsFramesClose(target, r.target) {
		return
	}
	if !r.active && settingsFramesClose(target, frame) {
		return
	}

	if !window.Visible() || scope.Env().ReduceMotion() {
		r.stopAnimation()
		if !settingsFramesClose(target, frame) {
			target.Move = !r.fixedPosition
			desktop.SetWindowFrame(scope, target)
		}
		r.target = target
		r.shown = target
		return
	}

	start := anchor
	move := !settingsPositionClose(start, target)
	r.stopAnimation()
	start.Move = false
	target.Move = move
	r.active = true
	r.target = target
	r.shown = start
	r.stop = scope.Animate(settingsResizeDuration, core.EaseInOut, func(progress float64) {
		next := settingsResizeFrame(start, target, progress)
		next.Move = move
		r.shown = next
		if progress >= 1 {
			r.active = false
			r.stop = nil
		}
		desktop.SetWindowFrame(scope, next)
	})
}

// watch finishes a running resize if the window hides or motion is reduced.
// Frame callbacks pause while a window is hidden, so leaving a half-finished
// frame behind would show the next time the settings window opens.
func (r *settingsWindowResizer) watch(scope *core.Scope, window *core.Window) {
	if r.watched {
		return
	}
	r.watched = true
	scope.Effect(func() {
		if !window.Visible() || scope.Env().ReduceMotion() {
			r.finish(scope)
		}
	})
}

func (r *settingsWindowResizer) finish(scope *core.Scope) {
	if !r.active {
		return
	}
	target := r.target
	r.stopAnimation()
	desktop.SetWindowFrame(scope, target)
	r.shown = target
}

func (r *settingsWindowResizer) stopAnimation() {
	if r.stop != nil {
		r.stop()
		r.stop = nil
	}
	r.active = false
}

func settingsTargetFrame(anchor core.WindowFrame, chrome, pageHeight, workHeight float64, work core.Bounds, hasWork bool) core.WindowFrame {
	next := anchor
	next.Height = core.Points(settingsOuterHeight(pageHeight, chrome, workHeight))
	if hasWork {
		next = fitSettingsFrame(next, work)
	}
	return next
}

// settingsFixedPositionTarget keeps the window anchored where the compositor
// placed it and limits the height to the work area below that position.
func settingsFixedPositionTarget(anchor, target core.WindowFrame, work core.Bounds, hasWork bool) core.WindowFrame {
	target.X = anchor.X
	target.Y = anchor.Y
	if !hasWork {
		return target
	}
	available := float64(work.Origin.Y+work.Size.Height-settingsWindowMargin) - float64(anchor.Y)
	available = max(available, 1)
	if float64(target.Height) > available {
		target.Height = core.Points(available)
	}
	return target
}

func settingsResizeFrame(from, to core.WindowFrame, progress float64) core.WindowFrame {
	p := min(max(progress, 0), 1)
	frame := to
	frame.X = core.Points(float64(from.X) + (float64(to.X)-float64(from.X))*p)
	frame.Y = core.Points(float64(from.Y) + (float64(to.Y)-float64(from.Y))*p)
	frame.Width = core.Points(float64(from.Width) + (float64(to.Width)-float64(from.Width))*p)
	frame.Height = core.Points(float64(from.Height) + (float64(to.Height)-float64(from.Height))*p)
	return frame
}

func settingsFramesClose(a, b core.WindowFrame) bool {
	const tolerance = 0.01
	return math.Abs(float64(a.X-b.X)) < tolerance &&
		math.Abs(float64(a.Y-b.Y)) < tolerance &&
		math.Abs(float64(a.Width-b.Width)) < tolerance &&
		math.Abs(float64(a.Height-b.Height)) < tolerance
}

func settingsPositionClose(a, b core.WindowFrame) bool {
	const tolerance = 0.01
	return math.Abs(float64(a.X-b.X)) < tolerance && math.Abs(float64(a.Y-b.Y)) < tolerance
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
