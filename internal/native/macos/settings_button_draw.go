//go:build darwin

package macos

import (
	"github.com/ebitengine/purego/objc"
)

func drawSettingsButton(self objc.ID, _ objc.SEL, _ CGRect) {
	state := settingsButtons[self]
	if state == nil {
		return
	}
	rect := bounds(self)
	if rect.Size.Width < 1 || rect.Size.Height < 1 {
		return
	}
	enabled := send[bool](self, sel("isEnabled"))
	pressed := settingsButtonPressed(self)
	hover := 0.0
	if enabled {
		hover = state.hover.value
	}
	radius := settingsButtonCornerRadius(rect.Size.Height)

	fill := settingsButtonFill(state, self, enabled, pressed, hover)
	if fill != 0 {
		fillRoundedRect(rect, radius, fill)
	}
	if border := settingsButtonBorder(state, self, enabled); border != 0 {
		width := settingsButtonBorderWidth
		strokeRoundedRect(
			insetRect(rect, width/2),
			radius-width/2,
			width,
			border,
		)
	}

	textColor := settingsButtonTextColor(state, self, enabled, pressed, hover)
	settingsButtonLayoutIcon(self, state, rect, textColor)
	settingsButtonDrawTitle(self, state, rect, textColor)

	if state.focused && enabled && settingsButtonWindowIsKey(self) {
		strokeRoundedRect(
			insetRect(rect, settingsButtonFocusInset),
			radius-settingsButtonFocusInset,
			settingsButtonFocusWidth,
			objc.ID(classNSColor).Send(sel("keyboardFocusIndicatorColor")),
		)
	}
}

func settingsButtonPressed(button objc.ID) bool {
	cell := button.Send(sel("cell"))
	if cell == 0 {
		return false
	}
	return send[bool](cell, sel("isHighlighted"))
}

func settingsButtonWindowIsKey(button objc.ID) bool {
	window := button.Send(sel("window"))
	return window != 0 && send[bool](window, sel("isKeyWindow"))
}

func settingsButtonCornerRadius(height float64) float64 {
	return height / 2
}

func settingsButtonFill(state *settingsButtonState, view objc.ID, enabled, pressed bool, hover float64) objc.ID {
	switch state.variant {
	case settingsButtonPrimary:
		accent := objc.ID(classNSColor).Send(sel("controlAccentColor"))
		if !enabled {
			return fadeColor(accent, settingsButtonDisabledFill)
		}
		if pressed {
			return blendColors(accent, objc.ID(classNSColor).Send(sel("blackColor")), 0.14)
		}
		return blendColors(accent, objc.ID(classNSColor).Send(sel("whiteColor")), 0.12*hover)
	case settingsButtonOutline:
		return settingsButtonNeutralFill(view, enabled, pressed, hover, 0, 0, 0.05, 0.08, 0.11, 0.15)
	case settingsButtonIcon:
		return settingsButtonNeutralFill(view, enabled, pressed, hover, 0, 0, 0.06, 0.09, 0.13, 0.17)
	case settingsButtonDestructive:
		light, dark := 0.10, 0.15
		if pressed {
			light, dark = 0.24, 0.30
		} else if hover > 0 {
			light = 0.10 + (0.17-0.10)*hover
			dark = 0.15 + (0.24-0.15)*hover
		}
		if !enabled {
			light, dark = 0.05, 0.08
		}
		red := objc.ID(classNSColor).Send(sel("systemRedColor"))
		return settingsButtonAlphaColor(view, red, light, dark)
	}
	return 0
}

// settingsButtonAlphaColor applies an appearance-specific alpha to a semantic
// color, so red states stay legible on both card backgrounds.
func settingsButtonAlphaColor(view objc.ID, color objc.ID, lightAlpha, darkAlpha float64) objc.ID {
	alpha := lightAlpha
	if settingsPopupDark(view) {
		alpha = darkAlpha
	}
	return fadeColor(color, alpha)
}

func settingsButtonNeutralFill(view objc.ID, enabled, pressed bool, hover, lightBase, darkBase, lightHover, darkHover, lightPressed, darkPressed float64) objc.ID {
	light, dark := lightBase, darkBase
	if !enabled {
		light *= settingsButtonDisabledFill
		dark *= settingsButtonDisabledFill
	} else if pressed {
		light, dark = lightPressed, darkPressed
	} else if hover > 0 {
		light = lightBase + (lightHover-lightBase)*hover
		dark = darkBase + (darkHover-darkBase)*hover
	}
	if light <= 0 && dark <= 0 {
		return 0
	}
	// Keep 0 as transparent: neutral fills follow the popup's black/white
	// recipe, which reads correctly on both card appearances.
	if settingsPopupDark(view) {
		return objc.ID(classNSColor).Send(sel("whiteColor")).Send(sel("colorWithAlphaComponent:"), dark)
	}
	return objc.ID(classNSColor).Send(sel("blackColor")).Send(sel("colorWithAlphaComponent:"), light)
}

func settingsButtonBorder(state *settingsButtonState, view objc.ID, enabled bool) objc.ID {
	switch state.variant {
	case settingsButtonOutline:
		opacity := settingsButtonOutlineBorderOpacity
		if !enabled {
			opacity *= settingsButtonDisabledFill
		}
		return fadeColor(settingsSeparatorColor(), opacity)
	case settingsButtonDestructive:
		opacity := settingsButtonDestructiveBorderOpacity
		if !enabled {
			opacity *= settingsButtonDisabledFill
		}
		red := objc.ID(classNSColor).Send(sel("systemRedColor"))
		return settingsButtonAlphaColor(view, red, opacity, opacity)
	}
	return 0
}

func settingsButtonTextColor(state *settingsButtonState, view objc.ID, enabled, pressed bool, hover float64) objc.ID {
	label := objc.ID(classNSColor).Send(sel("labelColor"))
	secondary := objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	accent := objc.ID(classNSColor).Send(sel("controlAccentColor"))
	if !enabled {
		if state.variant == settingsButtonPrimary {
			return fadeColor(objc.ID(classNSColor).Send(sel("whiteColor")), settingsButtonDisabledText)
		}
		return fadeColor(label, settingsButtonDisabledText)
	}
	switch state.variant {
	case settingsButtonPrimary:
		return objc.ID(classNSColor).Send(sel("whiteColor"))
	case settingsButtonDestructive:
		red := objc.ID(classNSColor).Send(sel("systemRedColor"))
		if pressed {
			return blendColors(red, objc.ID(classNSColor).Send(sel("blackColor")), 0.12)
		}
		return red
	case settingsButtonLink:
		if pressed {
			return blendColors(accent, objc.ID(classNSColor).Send(sel("blackColor")), 0.12)
		}
		return blendColors(accent, objc.ID(classNSColor).Send(sel("whiteColor")), 0.16*hover)
	}
	if state.muted {
		return secondary
	}
	return label
}

// settingsButtonLayoutIcon centers the optional glyph beside the title and
// keeps its tint in sync with the variant's text color.
func settingsButtonLayoutIcon(self objc.ID, state *settingsButtonState, rect CGRect, textColor objc.ID) {
	if state.iconView == 0 {
		return
	}
	iconSize := state.iconSize
	if iconSize <= 0 {
		iconSize = settingsButtonIconSize
	}
	x := (rect.Size.Width - iconSize) / 2
	if !state.iconOnly {
		text := goString(self.Send(sel("title")))
		textWidth := settingsTextWidth(text, settingsButtonFont(state.variant))
		group := textWidth + iconSize + settingsButtonIconGap
		x = (rect.Size.Width - group) / 2
	}
	frame := CGRect{
		Origin: CGPoint{X: x, Y: (rect.Size.Height - iconSize) / 2},
		Size:   CGSize{Width: iconSize, Height: iconSize},
	}
	if send[CGRect](state.iconView, sel("frame")) != frame {
		state.iconView.Send(sel("setFrame:"), frame)
	}
	state.iconView.Send(sel("setContentTintColor:"), textColor)
}

func settingsButtonDrawTitle(self objc.ID, state *settingsButtonState, rect CGRect, color objc.ID) {
	if state.iconOnly {
		return
	}
	text := goString(self.Send(sel("title")))
	if text == "" {
		return
	}
	font := settingsButtonFont(state.variant)
	attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
	attributes.Send(sel("setObject:forKey:"), font, nsString("NSFont"))
	attributes.Send(sel("setObject:forKey:"), color, nsString("NSColor"))
	size := send[CGSize](nsString(text), sel("sizeWithAttributes:"), attributes)
	group := size.Width
	if state.iconView != 0 {
		group += state.iconSize + settingsButtonIconGap
	}
	x := (rect.Size.Width - group) / 2
	if state.iconView != 0 {
		x += state.iconSize + settingsButtonIconGap
	}
	y := (rect.Size.Height - size.Height) / 2
	nsString(text).Send(sel("drawAtPoint:withAttributes:"), CGPoint{X: x, Y: y}, attributes)
}

func strokeRoundedRect(rect CGRect, radius, width float64, color objc.ID) {
	path := objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithRoundedRect:xRadius:yRadius:"),
		rect, radius, radius)
	path.Send(sel("setLineWidth:"), width)
	color.Send(sel("setStroke"))
	path.Send(sel("stroke"))
}

func insetRect(rect CGRect, inset float64) CGRect {
	rect.Origin.X += inset
	rect.Origin.Y += inset
	rect.Size.Width -= 2 * inset
	rect.Size.Height -= 2 * inset
	return rect
}
