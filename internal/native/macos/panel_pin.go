//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

func (p *Panel) togglePinned() {
	p.setPinned(!p.pinned)
}

func (p *Panel) setPinned(pinned bool) {
	p.pinned = pinned
	icon := clipboardIconPin
	label := i18n.T(i18n.PanelPinWindow)
	tint := objc.ID(0)
	if p.pinned {
		icon = clipboardIconPinFilled
		label = i18n.T(i18n.PanelUnpinWindow)
		tint = objc.ID(classNSColor).Send(sel("controlAccentColor"))
	}
	p.pin.Send(sel("setImage:"), clipboardIconImage(icon, panelToolbarIconSize))
	p.pin.Send(sel("setContentTintColor:"), tint)
	text := nsString(label)
	p.pin.Send(sel("setAccessibilityLabel:"), text)
	p.pin.Send(sel("setToolTip:"), text)
	if p.cx != nil {
		p.cx.Emit("pinChanged", p.pinned)
	}
}
