//go:build darwin

package macos

import (
	"sync"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// panelPlacement keeps where the clipboard panel opens. It is not
// consumed by a show: a shortcut, the tray icon and a repeated open all
// place the same window the same way.
var panelPlacement struct {
	sync.Mutex
	value presentation.PanelPlacement
	set   bool
}

// SetPanelPlacement records where the clipboard panel opens. It stays in
// effect for every later show until the app sets it again, so showing the
// panel by a shortcut or by the tray icon cannot drift apart.
func SetPanelPlacement(placement presentation.PanelPlacement) {
	panelPlacement.Lock()
	panelPlacement.value = placement
	panelPlacement.set = true
	panelPlacement.Unlock()
}

// currentPlacement returns the placement last set, and whether one was.
func currentPlacement() (presentation.PanelPlacement, bool) {
	panelPlacement.Lock()
	defer panelPlacement.Unlock()
	return panelPlacement.value, panelPlacement.set
}

// PanelFrameOf returns the clipboard panel's current frame.
func PanelFrameOf() (presentation.Rect, bool) {
	var frame presentation.Rect
	var ok bool
	onMain(func() {
		for _, p := range panelsByView {
			window := p.view.Send(sel("window"))
			if window == 0 {
				continue
			}
			frame = panelRect(send[CGRect](window, sel("frame")))
			ok = true
			return
		}
	})
	return frame, ok
}

// applyPlacement moves the panel to its configured position after the
// platform ordered it on screen, overriding the placement the platform
// chose for that particular show: centering the panel under the pointer
// for a shortcut, or under the tray icon for a menu bar click.
func applyPlacement(p *Panel) {
	placement, ok := currentPlacement()
	if !ok {
		return
	}
	window := p.view.Send(sel("window"))
	if window == 0 {
		return
	}
	frame := send[CGRect](window, sel("frame"))
	// Place the panel together with the capsule window above it so the
	// child never ends up off screen.
	size := frame.Size
	if p.navVisible() {
		size.Height += panelNavHeight + panelNavGap
	}
	var saved *presentation.Point
	if placement.HasFrame {
		saved = &presentation.Point{X: placement.Frame.X, Y: placement.Frame.Y}
	}
	origin := presentation.PanelOrigin(placement.Mode, panelSize(size), panelPoint(mouseLocation()), screensBounds(), saved)
	window.Send(sel("setFrameOrigin:"), cgPoint(origin))
}

func mouseLocation() CGPoint {
	return send[CGPoint](objc.ID(class("NSEvent")), sel("mouseLocation"))
}

func screensBounds() []presentation.Screen {
	screens := objc.ID(class("NSScreen")).Send(sel("screens"))
	count := int(send[int64](screens, sel("count")))
	bounds := make([]presentation.Screen, 0, count)
	for i := range count {
		screen := screens.Send(sel("objectAtIndex:"), int64(i))
		bounds = append(bounds, presentation.Screen{
			Frame: panelRect(send[CGRect](screen, sel("frame"))),
		})
	}
	return bounds
}

func panelRect(rect CGRect) presentation.Rect {
	return presentation.Rect{X: rect.Origin.X, Y: rect.Origin.Y, Width: rect.Size.Width, Height: rect.Size.Height}
}

func cgRect(rect presentation.Rect) CGRect {
	return CGRect{Origin: CGPoint{X: rect.X, Y: rect.Y}, Size: CGSize{Width: rect.Width, Height: rect.Height}}
}

func panelSize(size CGSize) presentation.Size {
	return presentation.Size{Width: size.Width, Height: size.Height}
}

func panelPoint(point CGPoint) presentation.Point {
	return presentation.Point{X: point.X, Y: point.Y}
}

func cgPoint(point presentation.Point) CGPoint {
	return CGPoint{X: point.X, Y: point.Y}
}

func cgSize(size presentation.Size) CGSize {
	return CGSize{Width: size.Width, Height: size.Height}
}
