//go:build darwin

package macos

import (
	"sync"

	"github.com/ebitengine/purego/objc"
)

// The source-app rule control shares the settings popups' collapsed select
// surface, but opens its popover instead of an NSMenu.
var (
	registerSettingsAppRuleControlOnce sync.Once
	settingsAppRuleControlClass        objc.Class
)

func registerSettingsAppRuleControl() {
	registerSettingsAppRuleControlOnce.Do(func() {
		var err error
		settingsAppRuleControlClass, err = objc.RegisterClass("EcoPasteSettingsAppRuleControl", class("NSButton"), nil, nil,
			[]objc.MethodDef{
				{Cmd: sel("drawRect:"), Fn: drawSettingsAppRuleControl},
				{Cmd: sel("updateTrackingAreas"), Fn: func(self objc.ID, _ objc.SEL) {
					sendSuper[objc.ID](self, settingsAppRuleControlClass, sel("updateTrackingAreas"))
					ensureHoverTracking(self)
				}},
				{Cmd: sel("mouseEntered:"), Fn: settingsPopupHoverEntered},
				{Cmd: sel("mouseExited:"), Fn: settingsPopupHoverExited},
				{Cmd: sel("mouseDown:"), Fn: func(self objc.ID, cmd objc.SEL, event objc.ID) {
					suppressSettingsPopupHover(self)
					sendSuper[objc.ID](self, settingsAppRuleControlClass, cmd, event)
				}},
				{Cmd: sel("highlight:"), Fn: func(self objc.ID, cmd objc.SEL, flag bool) {
					sendSuper[objc.ID](self, settingsAppRuleControlClass, cmd, flag)
					self.Send(sel("setNeedsDisplay:"), true)
				}},
				{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, cmd objc.SEL) {
					sendSuper[objc.ID](self, settingsAppRuleControlClass, cmd)
					self.Send(sel("setNeedsDisplay:"), true)
				}},
			})
		if err != nil {
			panic(err)
		}
	})
}

func newSettingsAppRuleControl(text string) objc.ID {
	registerSettingsAppRuleControl()
	control := objc.ID(settingsAppRuleControlClass).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{
		Size: CGSize{Width: settingsPopupWidth(text), Height: settingsPopupHeight},
	})
	control.Send(sel("setBordered:"), false)
	control.Send(sel("setFocusRingType:"), int64(1))
	control.Send(sel("setTitle:"), nsString(text))
	control.Send(sel("setAccessibilityRole:"), nsString("AXButton"))
	settingsPopupHovers[control] = newViewTransition(control)
	layoutSettingsAppRuleControl(control, text)
	return control
}

func drawSettingsAppRuleControl(self objc.ID, _ objc.SEL, _ CGRect) {
	drawSettingsSelectSurface(self, goString(self.Send(sel("title"))), settingsPopupHoverValue(self), settingsButtonPressed(self))
}

func setSettingsAppRuleControlTitle(control objc.ID, text string) {
	control.Send(sel("setTitle:"), nsString(text))
	layoutSettingsAppRuleControl(control, text)
	control.Send(sel("setNeedsDisplay:"), true)
}

func layoutSettingsAppRuleControl(control objc.ID, text string) {
	width := settingsPopupWidth(text)
	frame := send[CGRect](control, sel("frame"))
	frame.Origin = CGPoint{
		X: settingsContentWidth - settingsRowInset - width,
		Y: (settingsAppRowHeight - settingsPopupHeight) / 2,
	}
	frame.Size = CGSize{Width: width, Height: settingsPopupHeight}
	control.Send(sel("setFrame:"), frame)
}

func discardSettingsAppRuleControl(control objc.ID) {
	discardSettingsPopup(control)
}
