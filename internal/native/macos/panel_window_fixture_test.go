//go:build darwin

package macos

import (
	"testing"

	"github.com/ebitengine/purego/objc"
)

// The fixture material mirrors desktop.WindowMaterialSidebar as NSGo applies
// it to the production panel window: NSVisualEffectMaterial.sidebar, blending
// behind the window, active.
const (
	fixtureMaterialSidebar        = 7
	fixtureBlendingBehindWindow   = 0
	fixtureMaterialStateActive    = 1
	fixtureViewWidthHeightSizable = 2 | 16
)

// newPanelFixtureWindow hosts the real panel in the window shape the app
// shows: a transparent, borderless floating panel whose sidebar material sits
// behind a rounded card with AppKit's window shadow. Visual fixtures use it
// instead of a bare NSWindow so they show the product's chrome, not a plain
// white rectangle.
func newPanelFixtureWindow(t *testing.T, panel *Panel, frame CGRect) objc.ID {
	t.Helper()
	return newPanelCardFixtureWindow(t, panel.view, frame)
}

// newPanelCardFixtureWindow hosts content in the panel's card chrome for
// visual fixtures whose content is not a full Panel, such as feedback cards.
func newPanelCardFixtureWindow(t *testing.T, content objc.ID, frame CGRect) objc.ID {
	t.Helper()
	window := objc.ID(keyablePanelFixtureClass()).Send(sel("alloc")).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		frame, uint64(windowStyleNonactivating), uint64(2), false)
	window.Send(sel("setReleasedWhenClosed:"), false)
	window.Send(sel("setMovable:"), false)
	window.Send(sel("setFloatingPanel:"), true)
	window.Send(sel("setHidesOnDeactivate:"), false)

	card := objc.ID(class("NSView")).Send(sel("new"))
	card.Send(sel("setAutoresizesSubviews:"), true)
	setFrame(card, 0, 0, frame.Size.Width, frame.Size.Height)

	effect := objc.ID(class("NSVisualEffectView")).Send(sel("new"))
	effect.Send(sel("setMaterial:"), int64(fixtureMaterialSidebar))
	effect.Send(sel("setBlendingMode:"), int64(fixtureBlendingBehindWindow))
	effect.Send(sel("setState:"), int64(fixtureMaterialStateActive))
	effect.Send(sel("setAutoresizingMask:"), uint64(fixtureViewWidthHeightSizable))
	setFrame(effect, 0, 0, frame.Size.Width, frame.Size.Height)
	card.Send(sel("addSubview:"), effect)
	effect.Send(sel("release"))

	content.Send(sel("setAutoresizingMask:"), uint64(fixtureViewWidthHeightSizable))
	setFrame(content, 0, 0, frame.Size.Width, frame.Size.Height)
	card.Send(sel("addSubview:"), content)

	window.Send(sel("setContentView:"), card)
	stylePanelWindow(window)
	card.Send(sel("release"))
	return window
}

// showPanelFixtureWindow orders the fixture on screen without activating the
// test host, the way desktop.OpenPanel shows the non-activating production
// panel.
func showPanelFixtureWindow(window objc.ID) {
	window.Send(sel("orderFrontRegardless"))
}

// TestPanelFixtureWindowMatchesProductChrome pins the fixture to the window
// chrome the production panel gets from desktop.OpenPanel plus
// stylePanelWindow, so a visual fixture cannot drift back to a bare, opaque
// rectangle.
func TestPanelFixtureWindowMatchesProductChrome(t *testing.T) {
	onMain(func() {
		panel := NewPanel(nil).(*Panel)
		panel.cx = previewTestEmitter(func(string, any) {})
		defer panel.Close()
		window := newPanelFixtureWindow(t, panel, CGRect{Size: CGSize{Width: 420, Height: 560}})
		defer func() {
			window.Send(sel("close"))
			window.Send(sel("release"))
		}()
		showPanelFixtureWindow(window)
		if objc.Send[bool](window, sel("isOpaque")) {
			t.Error("fixture window is opaque; AppKit would paint square corners around the card")
		}
		background := window.Send(sel("backgroundColor"))
		if background == 0 || objc.Send[float64](background, sel("alphaComponent")) != 0 {
			t.Error("fixture window does not have a clear background")
		}
		if !objc.Send[bool](window, sel("hasShadow")) {
			t.Error("fixture window has no shadow")
		}
		if level := objc.Send[int64](window, sel("level")); level != panelWindowLevel {
			t.Errorf("fixture window level = %d, want %d", level, panelWindowLevel)
		}
		if mask := objc.Send[uint64](window, sel("styleMask")); mask&uint64(1|2|4|8) != 0 {
			t.Errorf("fixture window style mask = %d, want a borderless panel", mask)
		}

		content := window.Send(sel("contentView"))
		layer := content.Send(sel("layer"))
		if radius := objc.Send[float64](layer, sel("cornerRadius")); radius != panelCornerRadius {
			t.Errorf("content corner radius = %.1f, want %.1f", radius, panelCornerRadius)
		}
		if !objc.Send[bool](layer, sel("masksToBounds")) {
			t.Error("content layer does not clip to its rounded corners")
		}

		subviews := content.Send(sel("subviews"))
		if count := objc.Send[int64](subviews, sel("count")); count != 2 {
			t.Fatalf("content subviews = %d, want the material and the panel", count)
		}
		effect := subviews.Send(sel("objectAtIndex:"), int64(0))
		if !objc.Send[bool](effect, sel("isKindOfClass:"), objc.ID(class("NSVisualEffectView"))) {
			t.Fatalf("first content subview is not the sidebar material")
		}
		if material := objc.Send[int64](effect, sel("material")); material != fixtureMaterialSidebar {
			t.Errorf("material = %d, want %d", material, fixtureMaterialSidebar)
		}
		if blending := objc.Send[int64](effect, sel("blendingMode")); blending != fixtureBlendingBehindWindow {
			t.Errorf("blending mode = %d, want %d", blending, fixtureBlendingBehindWindow)
		}
		if state := objc.Send[int64](effect, sel("state")); state != fixtureMaterialStateActive {
			t.Errorf("material state = %d, want %d", state, fixtureMaterialStateActive)
		}
		if panel.nav == nil || !objc.Send[bool](panel.nav.window, sel("isVisible")) {
			t.Error("fixture did not show the production navigation capsule")
		}
	})
}
