//go:build darwin

package macos

import "github.com/ebitengine/purego/objc"

// panelBackdropClass only makes the panel's own surface translucent. The
// frosted material belongs to the window; painting a fill here would put
// a second, opaque layer in front of the desktop blur.
var panelBackdropClass objc.Class

const (
	// panelWindowLevel is NSStatusWindowLevel, one step above the menu bar's
	// NSMainMenuWindowLevel, so both panel windows can pass over it. It is
	// paired with a borderless style: AppKit still clamps a titled window to
	// the visible frame regardless of its level.
	panelWindowLevel = 25
	// panelCornerRadius is the card radius shared by the panel window and the
	// native fixture windows that host the panel outside NSGo's desktop surface.
	panelCornerRadius = 16.0
)

func registerPanelBackdrop() error {
	var err error
	panelBackdropClass, err = objc.RegisterClass("EcoPastePanelBackdrop", class("NSView"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("drawRect:"), Fn: func(self objc.ID, _ objc.SEL, _ CGRect) {
				objc.ID(classNSColor).Send(sel("clearColor")).Send(sel("setFill"))
				objc.ID(class("NSBezierPath")).Send(sel("fillRect:"), bounds(self))
			}},
			{Cmd: sel("hitTest:"), Fn: func(_ objc.ID, _ objc.SEL, _ CGPoint) objc.ID { return 0 }},
		})
	return err
}

// stylePanelWindow rounds a panel window's own surface so it reads as a
// frosted card, not a plain rectangle.
func stylePanelWindow(window objc.ID) {
	if window == 0 {
		return
	}
	// The panel opens transparent (borderless) so AppKit does not clamp it
	// to the visible frame; draw its own rounded card and cast the window
	// shadow from that shape instead of a titled window's frame. NSGo already
	// opens the production panel that way; enforcing it here keeps native
	// fixtures and any other host on the same surface contract.
	window.Send(sel("setOpaque:"), false)
	window.Send(sel("setBackgroundColor:"), objc.ID(classNSColor).Send(sel("clearColor")))
	window.Send(sel("setLevel:"), int64(panelWindowLevel))
	content := window.Send(sel("contentView"))
	if content != 0 {
		content.Send(sel("setWantsLayer:"), true)
		layer := content.Send(sel("layer"))
		layer.Send(sel("setCornerRadius:"), panelCornerRadius)
		layer.Send(sel("setMasksToBounds:"), true)
	}
	window.Send(sel("setHasShadow:"), true)
	window.Send(sel("invalidateShadow"))
}

// attachNavWindow creates the capsule window once the panel view joins
// its window, and keeps it as the panel's child from then on.
func attachNavWindow(p *Panel) {
	window := p.view.Send(sel("window"))
	if window == 0 {
		return
	}
	stylePanelWindow(window)
	if p.nav == nil {
		p.nav = newPanelNav(p, window)
	}
	p.nav.position()
	if p.navVisible() && send[bool](window, sel("isVisible")) {
		p.nav.show()
	} else {
		p.nav.hide()
	}
}

// syncNavVisibility keeps the capsule window in step with the panel.
func syncNavVisibility(p *Panel) {
	if p.nav == nil {
		return
	}
	window := p.view.Send(sel("window"))
	if p.navVisible() && window != 0 && send[bool](window, sel("isVisible")) {
		p.nav.show()
		return
	}
	p.nav.hide()
}
