//go:build darwin

package macos

import (
	"sync"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// The status capsule reuses the shared control metrics so permission rows
	// align with switches, inputs, popups and settings buttons.
	permissionPillHeight     = settingsControlHeight
	permissionPillInset      = settingsButtonPaddingX
	permissionPillIconSize   = settingsButtonIconSize
	permissionPillIconGap    = settingsButtonIconGap
	permissionPillTextSize   = settingsButtonTextSize
	permissionPillTextHeight = 16.0
	// NSTextField reserves a little padding around its text; the label frame
	// must include it or the last glyph clips.
	permissionPillTextSlack  = 8.0
	permissionPillFillAlpha  = 0.12
	permissionPillHoverAlpha = 0.20
	permissionPillPressAlpha = 0.28
	// permissionPillBorderAlpha keeps the tinted capsule edges equally legible
	// across green, orange and red status colors.
	permissionPillBorderAlpha = 0.24
)

var (
	registerPermissionPillOnce sync.Once
	permissionPillClass        objc.Class
	permissionPills            = map[objc.ID]*permissionPill{}
)

// permissionPill is one permission's status capsule. A granted permission is a
// static badge; every other state is a button that resets the grant and opens
// the matching System Settings pane. Its contents are laid out by hand because
// a borderless NSButton would draw the symbol and title flush to its left edge.
type permissionPill struct {
	container  objc.ID
	background objc.ID
	icon       objc.ID
	label      objc.ID
	button     objc.ID
	owner      *SettingsView
	name       i18n.Key
	detail     i18n.Key
	action     string
	rowTop     float64
	right      float64
	width      float64
	title      string
	color      objc.ID
	hover      transition
	pressed    bool
	// readOnly marks a granted grant as a static badge: it has no hover or
	// pressed fill and never dispatches the reset action.
	readOnly bool
}

func registerPermissionPillTargets() {
	var err error
	permissionPillClass, err = objc.RegisterClass("EcoPastePermissionPill", class("NSButton"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("updateTrackingAreas"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, permissionPillClass, sel("updateTrackingAreas"))
				ensureHoverTracking(self)
			}},
			{Cmd: sel("mouseEntered:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if pill := permissionPills[self]; pill != nil && !pill.readOnly {
					pill.hover.setTarget(1)
				}
			}},
			{Cmd: sel("mouseExited:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if pill := permissionPills[self]; pill != nil {
					pill.hover.setTarget(0)
				}
			}},
			{Cmd: sel("mouseDown:"), Fn: func(self objc.ID, cmd objc.SEL, event objc.ID) {
				pill := permissionPills[self]
				if pill != nil && pill.readOnly {
					return
				}
				if pill != nil {
					pill.pressed = true
					pill.paint()
				}
				sendSuper[objc.ID](self, permissionPillClass, cmd, event)
				if pill != nil {
					pill.pressed = false
					pill.paint()
				}
			}},
			{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, permissionPillClass, sel("viewDidChangeEffectiveAppearance"))
				if pill := permissionPills[self]; pill != nil {
					pill.paint()
				}
			}},
		})
	if err != nil {
		panic(err)
	}
}

// newPermissionPill builds the capsule and its text control for one permission
// row, anchored to the row's trailing edge.
func (v *SettingsView) newPermissionPill(name, detail i18n.Key, action string, rowTop float64) objc.ID {
	registerPermissionPillOnce.Do(registerPermissionPillTargets)
	container := objc.ID(class("NSView")).Send(sel("new"))
	container.Send(sel("setAccessibilityElement:"), false)

	background := objc.ID(classNSBox).Send(sel("new"))
	background.Send(sel("setBoxType:"), int64(4))
	background.Send(sel("setTitlePosition:"), int64(0))
	background.Send(sel("setBorderWidth:"), 1.0)
	background.Send(sel("setBorderColor:"), objc.ID(classNSColor).Send(sel("clearColor")))
	background.Send(sel("setCornerRadius:"), permissionPillHeight/2)
	background.Send(sel("setAccessibilityHidden:"), true)
	container.Send(sel("addSubview:"), background)
	background.Send(sel("release"))

	icon := objc.ID(class("NSImageView")).Send(sel("new"))
	icon.Send(sel("setAccessibilityHidden:"), true)
	container.Send(sel("addSubview:"), icon)
	icon.Send(sel("release"))

	label := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
	label.Send(sel("setFont:"), systemFont(permissionPillTextSize))
	label.Send(sel("setLineBreakMode:"), int64(4))
	label.Send(sel("setAccessibilityHidden:"), true)
	container.Send(sel("addSubview:"), label)

	button := objc.ID(permissionPillClass).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{})
	button.Send(sel("setBordered:"), false)
	button.Send(sel("setTitle:"), nsString(""))
	button.Send(sel("setFocusRingType:"), int64(1))
	button.Send(sel("setRefusesFirstResponder:"), true)
	container.Send(sel("addSubview:"), button)
	button.Send(sel("release"))
	if action != "" {
		button.Send(sel("setTarget:"), settingsTarget)
		button.Send(sel("setAction:"), sel(action))
		settingsViews[button] = v
	}

	pill := &permissionPill{container: container, background: background, icon: icon,
		label: label, button: button, owner: v, name: name, detail: detail,
		action: action, rowTop: rowTop,
		right: settingsContentX + settingsContentWidth - settingsRowInset}
	pill.hover.view = button
	pill.hover.redraw = pill.paint
	pill.width = pill.measuredWidth(i18n.T(i18n.SettingsAuthorize))
	pill.layout()
	permissionPills[button] = pill
	return button
}

func (p *permissionPill) apply(status core.PermissionStatus) {
	symbol, title, colorName := permissionPillContent(status)
	p.title = title
	p.color = objc.ID(classNSColor).Send(sel(colorName))

	image := systemSymbol(symbol)
	image.Send(sel("setSize:"), CGSize{Width: permissionPillIconSize, Height: permissionPillIconSize})
	image.Send(sel("setTemplate:"), true)
	p.icon.Send(sel("setImage:"), image)
	p.icon.Send(sel("setContentTintColor:"), p.color)

	p.label.Send(sel("setTextColor:"), p.color)
	p.label.Send(sel("setStringValue:"), nsString(title))

	label := i18n.T(p.name) + " " + title
	actionable := permissionPillActionable(status)
	p.readOnly = !actionable
	p.hover.snap(0)
	p.pressed = false
	p.button.Send(sel("setEnabled:"), actionable)
	if actionable {
		p.button.Send(sel("setTarget:"), settingsTarget)
		p.button.Send(sel("setAction:"), sel(p.action))
		p.button.Send(sel("setAccessibilityRole:"), nsString("AXButton"))
		p.button.Send(sel("setAccessibilityLabel:"), nsString(label))
		p.button.Send(sel("setAccessibilityHelp:"),
			nsString(i18n.Tf(i18n.SettingsOpenSystemSettingsA11y, i18n.T(p.name))))
	} else {
		p.button.Send(sel("setTarget:"), objc.ID(0))
		p.button.Send(sel("setAction:"), objc.SEL(0))
		p.button.Send(sel("setAccessibilityRole:"), nsString("AXStaticText"))
		p.button.Send(sel("setAccessibilityLabel:"), nsString(label))
		p.button.Send(sel("setAccessibilityHelp:"), nsString(i18n.T(p.detail)))
	}

	p.width = p.measuredWidth(title)
	p.layout()
	p.paint()
}

// layout places the capsule at the row's trailing edge and centers its icon and
// text inside it.
func (p *permissionPill) layout() {
	x := p.right - p.width
	y := p.rowTop + (settingsPermissionRowHeight-permissionPillHeight)/2
	setFrame(p.container, x, y, p.width, permissionPillHeight)
	setFrame(p.background, 0, 0, p.width, permissionPillHeight)
	setFrame(p.button, 0, 0, p.width, permissionPillHeight)
	setFrame(p.icon, permissionPillInset,
		(permissionPillHeight-permissionPillIconSize)/2,
		permissionPillIconSize, permissionPillIconSize)
	setFrame(p.label, permissionPillInset+permissionPillIconSize+permissionPillIconGap,
		(permissionPillHeight-permissionPillTextHeight)/2,
		p.width-2*permissionPillInset-permissionPillIconSize-permissionPillIconGap,
		permissionPillTextHeight)
}

// measuredWidth makes the capsule hug its label, with equal leading and
// trailing insets around the symbol and text.
func (p *permissionPill) measuredWidth(text string) float64 {
	return permissionPillInset*2 + permissionPillIconSize + permissionPillIconGap +
		settingsTextWidth(text, systemFont(permissionPillTextSize)) + permissionPillTextSlack
}

func (p *permissionPill) paint() {
	if p.color == 0 {
		return
	}
	alpha := permissionPillFillAlpha
	if p.pressed {
		alpha = permissionPillPressAlpha
	} else if p.hover.value > 0 {
		alpha = permissionPillFillAlpha + (permissionPillHoverAlpha-permissionPillFillAlpha)*p.hover.value
	}
	p.background.Send(sel("setFillColor:"), p.color.Send(sel("colorWithAlphaComponent:"), alpha))
	p.background.Send(sel("setBorderColor:"),
		p.color.Send(sel("colorWithAlphaComponent:"), permissionPillBorderAlpha))
}

func (p *permissionPill) close() {
	p.hover.stop()
	delete(permissionPills, p.button)
}

func permissionPillContent(status core.PermissionStatus) (symbol, title, colorName string) {
	switch status {
	case core.PermissionGranted, core.PermissionNotGated:
		return "checkmark", permissionText(status), "systemGreenColor"
	case core.PermissionLimited:
		return "arrow.up.right", i18n.T(i18n.SettingsAuthorize), "systemOrangeColor"
	case core.PermissionUnknown, core.PermissionUnavailable:
		return "arrow.up.right", i18n.T(i18n.SettingsAuthorize), "secondaryLabelColor"
	default:
		return "arrow.up.right", i18n.T(i18n.SettingsAuthorize), "systemRedColor"
	}
}

func permissionText(status core.PermissionStatus) string {
	key := i18n.PermissionUnknown
	switch status {
	case core.PermissionGranted:
		key = i18n.PermissionGranted
	case core.PermissionDenied:
		key = i18n.PermissionNotGranted
	case core.PermissionNotAsked:
		key = i18n.PermissionNotAsked
	case core.PermissionUnavailable:
		key = i18n.PermissionUnavailable
	case core.PermissionLimited:
		key = i18n.PermissionLimited
	case core.PermissionNotGated:
		key = i18n.PermissionNotGated
	}
	return i18n.T(key)
}

func permissionPillActionable(status core.PermissionStatus) bool {
	return status != core.PermissionGranted && status != core.PermissionNotGated
}

// permissionPillTitleText reports the capsule text, for tests and accessibility.
func permissionPillTitleText(control objc.ID) string {
	if pill := permissionPills[control]; pill != nil {
		return pill.title
	}
	return ""
}
