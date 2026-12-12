//go:build darwin

package macos

import "github.com/ebitengine/purego/objc"

func drawNavCapsule(self objc.ID, _ objc.SEL, _ CGRect) {
	nav := navsByCapsule[self]
	if nav == nil {
		return
	}
	index := int(send[int64](self, sel("tag")))
	if index < 0 || index >= len(nav.items) {
		return
	}
	item := nav.items[index]
	capsuleRect := bounds(self)
	selected := nav.isSelected(item)
	hover := 0.0
	if state := navCapsuleHovers[self]; state != nil {
		hover = state.value
	}
	if selected {
		fillRoundedRect(capsuleRect, panelNavCapsuleH/2, navCapsuleFill(self, true))
	} else if hover > 0.001 {
		fillRoundedRect(capsuleRect, panelNavCapsuleH/2, fadeColor(navCapsuleFill(self, false), hover))
	}

	dotRect := CGRect{
		Origin: CGPoint{X: nav.pad, Y: (capsuleRect.Size.Height - panelNavDotSize) / 2},
		Size:   CGSize{Width: panelNavDotSize, Height: panelNavDotSize},
	}
	dotColor := objc.ID(classNSColor).Send(sel(item.dot))
	path := objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithOvalInRect:"), dotRect)
	dotColor.Send(sel("setFill"))
	path.Send(sel("fill"))

	label := capsuleLabel(item.label)
	textColor := objc.ID(classNSColor).Send(sel("labelColor"))
	if !selected {
		textColor = textColor.Send(sel("colorWithAlphaComponent:"), panelNavLabelAlpha)
	}
	attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
	attributes.Send(sel("setObject:forKey:"), systemFont(panelNavTitleSize), nsString("NSFont"))
	attributes.Send(sel("setObject:forKey:"), textColor, nsString("NSColor"))
	textSize := send[CGSize](nsString(label), sel("sizeWithAttributes:"), attributes)
	textX := nav.pad + panelNavDotSize + panelNavDotLabelGap
	textRect := CGRect{
		Origin: CGPoint{X: textX, Y: (capsuleRect.Size.Height - textSize.Height) / 2},
		Size:   CGSize{Width: capsuleRect.Size.Width - textX - nav.pad, Height: textSize.Height},
	}
	nsString(label).Send(sel("drawInRect:withAttributes:"), textRect, attributes)
}

func navCapsuleFill(view objc.ID, selected bool) objc.ID {
	color := objc.ID(classNSColor).Send(sel("whiteColor"))
	if appearanceIsDark(view) {
		if selected {
			return color.Send(sel("colorWithAlphaComponent:"), 0.18)
		}
		return color.Send(sel("colorWithAlphaComponent:"), 0.08)
	}
	if selected {
		return color.Send(sel("colorWithAlphaComponent:"), 0.62)
	}
	return color.Send(sel("colorWithAlphaComponent:"), 0.30)
}

func navSurfaceTint(view objc.ID) objc.ID {
	color := objc.ID(classNSColor).Send(sel("whiteColor"))
	if appearanceIsDark(view) {
		return color.Send(sel("colorWithAlphaComponent:"), 0.06)
	}
	return color.Send(sel("colorWithAlphaComponent:"), 0.16)
}
