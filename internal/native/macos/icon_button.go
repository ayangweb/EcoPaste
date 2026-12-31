//go:build darwin

package macos

import (
	"sync"

	"github.com/ebitengine/purego/objc"
)

const (
	iconButtonRadius = 6.0
	// The fill is a low-alpha label tint rather than a semantic label color:
	// on the frosted panel those colors read as a dark chip instead of a
	// hover lift, so hover stays a hint and pressed only steps above it.
	iconButtonHoverAlpha   = 0.06
	iconButtonPressedAlpha = 0.12
)

var (
	iconButtonClass    objc.Class
	iconButtonHovers   = map[objc.ID]*transition{}
	iconButtonCircular = map[objc.ID]bool{}
	iconButtonOnce     sync.Once
	iconButtonError    error
)

// registerIconButtonClass installs the shared hover treatment used by the
// panel's icon-only actions.
func registerIconButtonClass() error {
	iconButtonOnce.Do(func() { iconButtonError = registerIconButton() })
	return iconButtonError
}

func registerIconButton() error {
	var err error
	iconButtonClass, err = objc.RegisterClass("EcoPasteIconButton", class("NSButton"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("drawRect:"), Fn: drawIconButton},
			{Cmd: sel("acceptsFirstMouse:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) bool { return true }},
			{Cmd: sel("updateTrackingAreas"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, iconButtonClass, sel("updateTrackingAreas"))
				ensureHoverTracking(self)
			}},
			{Cmd: sel("mouseEntered:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if hover := iconButtonHovers[self]; hover != nil && send[bool](self, sel("isEnabled")) {
					hover.setTarget(1)
				}
			}},
			{Cmd: sel("mouseExited:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if hover := iconButtonHovers[self]; hover != nil {
					hover.setTarget(0)
				}
			}},
			{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, iconButtonClass, sel("viewDidChangeEffectiveAppearance"))
				self.Send(sel("setNeedsDisplay:"), true)
			}},
		})
	return err
}

func newIconButton() objc.ID {
	button := objc.ID(iconButtonClass).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{})
	iconButtonHovers[button] = newViewTransition(button)
	return button
}

// newCircularIconButton builds an icon button whose hover and pressed fill
// is a circle instead of the rounded square used by the toolbar actions.
func newCircularIconButton() objc.ID {
	button := newIconButton()
	iconButtonCircular[button] = true
	return button
}

// discardIconButton releases the hover transition when the button is torn
// down, so the shared driver keeps no reference to a dead view.
func discardIconButton(button objc.ID) {
	if hover := iconButtonHovers[button]; hover != nil {
		hover.stop()
		delete(iconButtonHovers, button)
	}
	delete(iconButtonCircular, button)
}

func drawIconButton(self objc.ID, _ objc.SEL, _ CGRect) {
	pressed := send[bool](self, sel("isHighlighted")) && send[bool](self, sel("isEnabled"))
	hover := 0.0
	if state := iconButtonHovers[self]; state != nil && send[bool](self, sel("isEnabled")) {
		hover = state.value
	}
	if hover > 0.001 || pressed {
		fraction := hover
		if pressed {
			fraction = 1
		}
		rect := iconButtonBackgroundRect(self)
		fillRoundedRect(rect, iconButtonCornerRadius(self, rect),
			fadeColor(iconButtonFill(pressed), fraction))
	}
	sendSuper[objc.ID](self, iconButtonClass, sel("drawRect:"))
}

func iconButtonCornerRadius(view objc.ID, rect CGRect) float64 {
	if iconButtonCircular[view] {
		return rect.Size.Height / 2
	}
	return iconButtonRadius
}

func iconButtonBackgroundRect(view objc.ID) CGRect {
	rect := bounds(view)
	inset := 2.0
	if rect.Size.Width < 22 || rect.Size.Height < 22 {
		inset = 1
	}
	rect.Origin.X += inset
	rect.Origin.Y += inset
	rect.Size.Width -= 2 * inset
	rect.Size.Height -= 2 * inset
	return rect
}

func iconButtonFill(pressed bool) objc.ID {
	alpha := iconButtonHoverAlpha
	if pressed {
		alpha = iconButtonPressedAlpha
	}
	color := objc.ID(classNSColor).Send(sel("labelColor"))
	return color.Send(sel("colorWithAlphaComponent:"), alpha)
}
