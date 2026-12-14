//go:build darwin

package macos

import (
	"sync"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

// Settings buttons share one capsule silhouette and one state model. Variants
// only change the visual weight so every page reads as a single hierarchy:
// primary carries the page's main action, outline covers every neutral action
// with a hairline border, destructive marks reset/cleanup operations, link stays
// for navigation-style actions, and icon is the internal glyph-only action.
type settingsButtonVariant int

const (
	settingsButtonPrimary settingsButtonVariant = iota
	settingsButtonOutline
	settingsButtonDestructive
	settingsButtonLink
	settingsButtonIcon
)

const (
	// Settings buttons follow settingsControlHeight so capsules, text fields,
	// popups and switches share one row height across the window.
	settingsButtonHeight   = settingsControlHeight
	settingsButtonTextSize = 13.0
	// settingsButtonPaddingX is the horizontal inset shared by every filled
	// variant; link buttons use the tighter settingsButtonLinkPaddingX because
	// they read as text rather than as a surface.
	settingsButtonPaddingX     = 14.0
	settingsButtonLinkPaddingX = 8.0
	settingsButtonIconSize     = 13.0
	settingsButtonIconGap      = 6.0
	settingsButtonTextSlack    = 4.0
	settingsButtonGap          = 8.0
	// Outline and destructive keep a hairline edge; a full 1pt stroke reads as
	// a heavy ring against the soft settings cards.
	settingsButtonBorderWidth              = 0.5
	settingsButtonOutlineBorderOpacity     = 0.30
	settingsButtonDestructiveBorderOpacity = 0.34
	// settingsIconButtonSize is the square glyph-only action used for inline
	// icon actions such as clearing a shortcut.
	settingsIconButtonSize     = 18.0
	settingsIconButtonGlyph    = 12.0
	settingsButtonFocusWidth   = 2.4
	settingsButtonFocusInset   = 1.2
	settingsButtonDisabledFill = 0.40
	settingsButtonDisabledText = 0.50
)

type settingsButtonState struct {
	variant   settingsButtonVariant
	hover     *transition
	focused   bool
	iconView  objc.ID
	iconSize  float64
	iconOnly  bool
	muted     bool
	minWidth  float64
	rightEdge float64
}

var (
	registerSettingsButtonOnce sync.Once
	settingsButtonClass        objc.Class
	settingsIconViewClass      objc.Class
	settingsButtons            = map[objc.ID]*settingsButtonState{}
)

// settingsButtonSpec describes one settings button. Width is a minimum: the
// capsule never renders narrower than its title, so translated labels cannot
// clip. RightEdge, when set, keeps the trailing edge fixed and lets the button
// grow leftwards.
type settingsButtonSpec struct {
	Title     i18n.Key
	Text      string
	Action    string
	Variant   settingsButtonVariant
	A11y      i18n.Key
	Help      i18n.Key
	Icon      string
	Width     float64
	RightEdge float64
	Target    objc.ID
}

func registerSettingsButtonTargets() {
	var err error
	settingsButtonClass, err = objc.RegisterClass("EcoPasteSettingsButton", class("NSButton"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("drawRect:"), Fn: drawSettingsButton},
			{Cmd: sel("updateTrackingAreas"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, settingsButtonClass, sel("updateTrackingAreas"))
				ensureHoverTracking(self)
			}},
			{Cmd: sel("mouseEntered:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if state := settingsButtons[self]; state != nil && send[bool](self, sel("isEnabled")) {
					state.hover.setTarget(1)
				}
			}},
			{Cmd: sel("mouseExited:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if state := settingsButtons[self]; state != nil {
					state.hover.setTarget(0)
				}
			}},
			{Cmd: sel("setEnabled:"), Fn: func(self objc.ID, _ objc.SEL, enabled bool) {
				sendSuper[objc.ID](self, settingsButtonClass, sel("setEnabled:"), enabled)
				if state := settingsButtons[self]; state != nil && !enabled {
					state.hover.snap(0)
				}
				self.Send(sel("setNeedsDisplay:"), true)
			}},
			{Cmd: sel("highlight:"), Fn: func(self objc.ID, _ objc.SEL, flag bool) {
				sendSuper[objc.ID](self, settingsButtonClass, sel("highlight:"), flag)
				self.Send(sel("setNeedsDisplay:"), true)
			}},
			{Cmd: sel("becomeFirstResponder"), Fn: func(self objc.ID, _ objc.SEL) bool {
				accepted := sendSuper[bool](self, settingsButtonClass, sel("becomeFirstResponder"))
				if state := settingsButtons[self]; state != nil && accepted {
					state.focused = true
					self.Send(sel("setNeedsDisplay:"), true)
				}
				return accepted
			}},
			{Cmd: sel("resignFirstResponder"), Fn: func(self objc.ID, _ objc.SEL) bool {
				accepted := sendSuper[bool](self, settingsButtonClass, sel("resignFirstResponder"))
				if state := settingsButtons[self]; state != nil && accepted {
					state.focused = false
					self.Send(sel("setNeedsDisplay:"), true)
				}
				return accepted
			}},
			{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, settingsButtonClass, sel("viewDidChangeEffectiveAppearance"))
				self.Send(sel("setNeedsDisplay:"), true)
			}},
		})
	if err != nil {
		panic(err)
	}
	settingsIconViewClass, err = objc.RegisterClass("EcoPasteSettingsButtonIcon", class("NSImageView"), nil, nil,
		[]objc.MethodDef{
			// The glyph must never steal the click from its capsule.
			{Cmd: sel("hitTest:"), Fn: func(objc.ID, objc.SEL, CGPoint) objc.ID { return 0 }},
		})
	if err != nil {
		panic(err)
	}
}

// addSettingsButton builds, places and registers one capsule button.
func (v *SettingsView) addSettingsButton(content objc.ID, x, y float64, spec settingsButtonSpec) objc.ID {
	registerSettingsButtonOnce.Do(registerSettingsButtonTargets)
	text := spec.Text
	if spec.Title != "" {
		text = i18n.T(spec.Title)
	}
	button := newSettingsButton(text, spec.Variant, settingsButtonHeight, spec.Width, spec.RightEdge)
	if spec.Icon != "" {
		setSettingsButtonIcon(button, spec.Icon, settingsButtonIconSize)
	}
	target := spec.Target
	if target == 0 {
		target = settingsTarget
	}
	button.Send(sel("setTarget:"), target)
	button.Send(sel("setAction:"), sel(spec.Action))
	button.Send(sel("setAccessibilityLabel:"), nsString(settingsButtonA11yText(spec, text)))
	if spec.Help != "" {
		button.Send(sel("setAccessibilityHelp:"), nsString(i18n.T(spec.Help)))
	}
	if spec.RightEdge > 0 {
		frame := send[CGRect](button, sel("frame"))
		frame.Origin.X = spec.RightEdge - frame.Size.Width
		frame.Origin.Y = y
		button.Send(sel("setFrame:"), frame)
	} else {
		frame := send[CGRect](button, sel("frame"))
		setFrame(button, x, y, frame.Size.Width, frame.Size.Height)
	}
	content.Send(sel("addSubview:"), button)
	settingsViews[button] = v
	v.buttons = append(v.buttons, button)
	if spec.Title != "" || spec.A11y != "" {
		v.bindText(func() {
			if spec.Title != "" {
				setSettingsButtonTitle(button, i18n.T(spec.Title))
			}
			button.Send(sel("setAccessibilityLabel:"), nsString(settingsButtonA11yText(spec, i18n.T(spec.Title))))
		})
	}
	if spec.Help != "" {
		v.bindText(func() {
			button.Send(sel("setAccessibilityHelp:"), nsString(i18n.T(spec.Help)))
		})
	}
	button.Send(sel("release"))
	return button
}

func settingsButtonA11yText(spec settingsButtonSpec, text string) string {
	if spec.A11y != "" {
		return i18n.T(spec.A11y)
	}
	return text
}

func newSettingsButton(text string, variant settingsButtonVariant, height, minWidth, rightEdge float64) objc.ID {
	button := objc.ID(settingsButtonClass).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{
		Size: CGSize{Width: settingsButtonMeasuredWidth(variant, text, minWidth, 0), Height: height},
	})
	button.Send(sel("setBordered:"), false)
	button.Send(sel("setFocusRingType:"), int64(0))
	button.Send(sel("setFont:"), settingsButtonFont(variant))
	button.Send(sel("setTitle:"), nsString(text))
	button.Send(sel("setAccessibilityRole:"), nsString("AXButton"))
	state := &settingsButtonState{
		variant:   variant,
		minWidth:  minWidth,
		rightEdge: rightEdge,
		hover:     newViewTransition(button),
	}
	settingsButtons[button] = state
	return button
}

// newSettingsIconButton builds the square glyph-only action used inside inputs.
// It shares the capsule state model, so hover, pressed and focus feedback match
// the text buttons, but it deliberately has no border.
func newSettingsIconButton(symbol string, size float64, muted bool) objc.ID {
	registerSettingsButtonOnce.Do(registerSettingsButtonTargets)
	button := objc.ID(settingsButtonClass).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{
		Size: CGSize{Width: size, Height: size},
	})
	button.Send(sel("setBordered:"), false)
	button.Send(sel("setFocusRingType:"), int64(0))
	button.Send(sel("setRefusesFirstResponder:"), true)
	state := &settingsButtonState{
		variant:  settingsButtonIcon,
		iconOnly: true,
		muted:    muted,
		hover:    newViewTransition(button),
	}
	settingsButtons[button] = state
	setSettingsButtonIcon(button, symbol, settingsIconButtonGlyph)
	return button
}

func setSettingsButtonIcon(button objc.ID, symbol string, size float64) {
	state := settingsButtons[button]
	if state == nil || symbol == "" {
		return
	}
	image := systemSymbol(symbol)
	if image == 0 {
		return
	}
	image.Send(sel("setSize:"), CGSize{Width: size, Height: size})
	view := objc.ID(settingsIconViewClass).Send(sel("new"))
	view.Send(sel("setImage:"), image)
	view.Send(sel("setImageScaling:"), int64(2))
	view.Send(sel("setAccessibilityHidden:"), true)
	button.Send(sel("addSubview:"), view)
	view.Send(sel("release"))
	state.iconSize = size
	state.iconView = view
	if !state.iconOnly {
		title := goString(button.Send(sel("title")))
		width := settingsButtonMeasuredWidth(state.variant, title, state.minWidth, size)
		frame := send[CGRect](button, sel("frame"))
		frame.Size.Width = width
		if state.rightEdge > 0 {
			frame.Origin.X = state.rightEdge - width
		}
		button.Send(sel("setFrame:"), frame)
	}
}

func setSettingsButtonTitle(button objc.ID, text string) {
	button.Send(sel("setTitle:"), nsString(text))
	state := settingsButtons[button]
	if state == nil || state.iconOnly {
		return
	}
	width := settingsButtonMeasuredWidth(state.variant, text, state.minWidth, state.iconSize)
	frame := send[CGRect](button, sel("frame"))
	frame.Size.Width = width
	if state.rightEdge > 0 {
		frame.Origin.X = state.rightEdge - width
	}
	button.Send(sel("setFrame:"), frame)
}

func settingsButtonMeasuredWidth(variant settingsButtonVariant, text string, minWidth, iconSize float64) float64 {
	padding := settingsButtonPaddingX
	if variant == settingsButtonLink {
		padding = settingsButtonLinkPaddingX
	}
	width := 2*padding + settingsTextWidth(text, systemFont(settingsButtonTextSize)) + settingsButtonTextSlack
	if iconSize > 0 {
		width += iconSize + settingsButtonIconGap
	}
	return max(minWidth, width)
}

func settingsButtonFont(variant settingsButtonVariant) objc.ID {
	weight := 0.0
	if variant == settingsButtonPrimary {
		weight = 0.23
	}
	return objc.ID(classNSFont).Send(sel("systemFontOfSize:weight:"), settingsButtonTextSize, weight)
}

func discardSettingsButton(button objc.ID) {
	state := settingsButtons[button]
	if state == nil {
		return
	}
	state.hover.stop()
	delete(settingsButtons, button)
}

func (v *SettingsView) closeSettingsButtons() {
	for _, button := range v.buttons {
		discardSettingsButton(button)
		delete(settingsViews, button)
	}
	v.buttons = nil
}
