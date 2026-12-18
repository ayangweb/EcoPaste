package desktopui

import (
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func iconTile(symbol func() *kubai.Symbol, size core.Points, fg, bg core.Color) core.Node {
	return core.View{
		Style: core.Style{
			Width:          core.Pt(size),
			Height:         core.Pt(size),
			CornerRadius:   size * 0.28,
			BorderCurve:    core.BorderCurveContinuous,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			FlexShrink:     core.NoShrink,
			Background:     bg,
		},
		Children: []core.Node{kubai.Icon{Symbol: symbol(), Size: size * 0.58, Color: fg}},
	}
}

func trimmedTile(symbol func() *kubai.Symbol, tint func(bool) core.Color, dark bool, size core.Points) core.Node {
	fg := tint(dark)
	return iconTile(symbol, size, fg, tintFill(fg, dark))
}

const (
	iconButtonCornerRadius = 6
	// macOS toolbar icon buttons keep hover as a faint label tint (6%) and
	// step up to 12% while pressed, without a resting fill.
	iconButtonHoverAlpha   = 0.06
	iconButtonPressedAlpha = 0.12
)

// iconButtonStateStyle mirrors the macOS EcoPasteIconButton fill. Selected
// buttons carry their state in the icon tint alone, with no resting chip.
func iconButtonStateStyle(text core.Color) core.Style {
	return core.Style{
		Hover:   &core.Style{Background: ui.Alpha(text, iconButtonHoverAlpha)},
		Pressed: &core.Style{Background: ui.Alpha(text, iconButtonPressedAlpha)},
	}
}

type iconButtonSpec struct {
	icon functionalIcon
	// Eagerly resolved SVG draws correctly on the first paint of windows
	// mounted hidden, such as the settings window.
	staticIcon bool
	label      func() string
	testID     string
	selected   func() bool
	disabled   func() bool
	tint       func() core.Color
	onPress    func()
	size       core.Points
	tooltip    func() string
	keyHint    string
	hintHeld   *core.Signal[bool]
}

func panelIconButton(cx *core.Scope, spec iconButtonSpec) core.Node {
	size := spec.size
	if size == 0 {
		size = 28
	}
	colors := ui.ColorsOf(cx)
	btn := base.Button{
		LabelFunc: spec.label,
		Selected:  spec.selected,
		Disabled:  spec.disabled,
		TestID:    spec.testID,
		OnPress: func(core.PressEvent) {
			if spec.onPress != nil {
				spec.onPress()
			}
		},
		Style: core.Style{
			Width:          core.Pt(size),
			Height:         core.Pt(size),
			CornerRadius:   iconButtonCornerRadius,
			BorderCurve:    core.BorderCurveContinuous,
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			FlexShrink:     core.NoShrink,
			Disabled:       &core.Style{Opacity: core.Alpha(0.35)},
		},
		StyleFunc: func() core.Style {
			return iconButtonStateStyle(colors.Text())
		},
		Children: []core.Node{panelIconNode(cx, spec, colors)},
	}
	if spec.tooltip == nil {
		return btn
	}
	return ui.Tooltip{TextFunc: spec.tooltip, Placement: core.PlaceBottom, Trigger: btn}
}

func panelIconNode(cx *core.Scope, spec iconButtonSpec, colors ui.Colors) core.Node {
	tint := func() core.Color { return iconButtonColor(colors, spec) }
	return hintedIcon(spec.hintHeld, spec.keyHint, "key-hint-"+spec.testID, func() core.Node {
		if spec.staticIcon {
			return ui.Icon(spec.icon, panelToolbarIconSize, tint)
		}
		return ui.IconOf(spec.icon, panelToolbarIconSize, tint)
	})
}

// panelMenuFace draws the trigger of a menu (Menus handle the presses and
// accessibility on their wrapper, so the face must not be a button).
func panelMenuFace(cx *core.Scope, spec iconButtonSpec) core.Node {
	size := spec.size
	if size == 0 {
		size = 28
	}
	colors := ui.ColorsOf(cx)
	return core.View{
		Style: core.Style{
			Width:          core.Pt(size),
			Height:         core.Pt(size),
			CornerRadius:   iconButtonCornerRadius,
			BorderCurve:    core.BorderCurveContinuous,
			FlexShrink:     core.NoShrink,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		},
		StyleFunc: func() core.Style {
			style := iconButtonStateStyle(colors.Text())
			style.Expanded = &core.Style{Background: ui.Alpha(colors.Text(), iconButtonHoverAlpha)}
			return style
		},
		Children: []core.Node{hintedIcon(spec.hintHeld, spec.keyHint, "key-hint-"+spec.testID, func() core.Node {
			return ui.IconOf(spec.icon, panelToolbarIconSize, func() core.Color {
				return iconButtonColor(colors, spec)
			})
		})},
	}
}

func iconButtonColor(colors ui.Colors, spec iconButtonSpec) core.Color {
	if spec.tint != nil {
		return spec.tint()
	}
	if spec.selected != nil && spec.selected() {
		return colors.Accent()
	}
	return colors.Muted()
}

type pillVariant uint8

const (
	pillGhost pillVariant = iota
	pillAccent
	pillBordered
	pillDanger
)

type pillButtonSpec struct {
	icon     func(func() core.Color) core.Node
	text     func() string
	testID   string
	variant  pillVariant
	selected func() bool
	disabled func() bool
	onPress  func()
}

func functionalPillIcon(icon functionalIcon) func(func() core.Color) core.Node {
	return func(color func() core.Color) core.Node {
		return ui.IconOf(icon, panelPillIconSize, color)
	}
}

type pillTokens struct {
	fg, rest, hover, pressed, border core.Color
}

func pillTokensFor(spec pillButtonSpec, colors ui.Colors) pillTokens {
	var tokens pillTokens
	switch spec.variant {
	case pillAccent:
		tokens.fg = colors.Accent()
		tokens.rest = ui.Alpha(colors.Accent(), 0.12)
		tokens.hover = ui.Alpha(colors.Accent(), 0.18)
		tokens.pressed = ui.Alpha(colors.Accent(), 0.24)
	case pillDanger:
		tokens.fg = colors.Danger()
		tokens.rest = ui.Alpha(colors.Danger(), 0.09)
		tokens.hover = ui.Alpha(colors.Danger(), 0.15)
		tokens.pressed = ui.Alpha(colors.Danger(), 0.22)
	case pillBordered:
		tokens.fg = colors.Text()
		tokens.rest = colors.Raised()
		tokens.hover = colors.Hover()
		tokens.pressed = colors.Pressed()
		tokens.border = colors.Border()
	default:
		tokens.fg = colors.Muted()
		tokens.hover = ui.Alpha(colors.Text(), 0.07)
		tokens.pressed = ui.Alpha(colors.Text(), 0.12)
	}
	if spec.selected != nil && spec.selected() && (spec.variant == pillGhost || spec.variant == pillBordered) {
		tokens.fg = colors.Accent()
		tokens.rest = ui.Alpha(colors.Accent(), 0.13)
		tokens.hover = ui.Alpha(colors.Accent(), 0.19)
		tokens.pressed = ui.Alpha(colors.Accent(), 0.25)
	}
	return tokens
}

func pillButton(cx *core.Scope, spec pillButtonSpec) core.Node {
	colors := ui.ColorsOf(cx)
	current := func() pillTokens { return pillTokensFor(spec, colors) }
	var children []core.Node
	if spec.icon != nil {
		children = append(children, spec.icon(func() core.Color { return current().fg }))
	}
	children = append(children, core.Text{
		ContentFunc: spec.text,
		MaxLines:    1,
		Style:       core.Style{FontSize: 12, FontWeight: ui.Medium},
		StyleFunc:   func() core.Style { return core.Style{Color: current().fg} },
	})
	return base.Button{
		LabelFunc: spec.text,
		TestID:    spec.testID,
		Disabled:  spec.disabled,
		Selected:  spec.selected,
		OnPress: func(core.PressEvent) {
			if spec.onPress != nil {
				spec.onPress()
			}
		},
		Style: core.Style{
			Height:         core.Pt(28),
			Padding:        core.Symmetric(0, 10),
			CornerRadius:   8,
			BorderCurve:    core.BorderCurveContinuous,
			BorderWidth:    borderWidthFor(spec.variant),
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Gap:            6,
			FlexShrink:     core.NoShrink,
			Disabled:       &core.Style{Opacity: core.Alpha(0.4)},
		},
		StyleFunc: func() core.Style {
			tokens := current()
			return core.Style{
				BorderColor: tokens.border,
				Background:  tokens.rest,
				Hover:       &core.Style{Background: tokens.hover},
				Pressed:     &core.Style{Background: tokens.pressed},
			}
		},
		Children: children,
	}
}

func borderWidthFor(v pillVariant) core.Points {
	if v == pillBordered {
		return 1
	}
	return 0
}

type segmentButtonSpec struct {
	icon     functionalIcon
	dot      func() core.Color
	text     func() string
	label    func() string
	testID   string
	selected func() bool
	onPress  func()
}

// panelCapsuleLabelAlpha is the label opacity of an unselected capsule,
// matching macOS panelNavLabelAlpha.
const panelCapsuleLabelAlpha = 0.66

// capsuleTokens mirrors macOS drawNavCapsule: unselected capsules stay clear
// until hover, selected ones take a white lift over the dark glass and full
// ink while unselected labels keep 66% alpha. The light NSGo surface is pure
// white instead of frosted glass, so light fills use the text tint to remain
// visible.
type capsuleTokens struct {
	rest, hover, ink core.Color
}

func capsuleTokensFor(text core.Color, selected, dark bool) capsuleTokens {
	if dark {
		if selected {
			fill := ui.Alpha(core.RGB(0xFFFFFF), 0.18)
			return capsuleTokens{rest: fill, hover: fill, ink: text}
		}
		return capsuleTokens{
			rest:  ui.Alpha(core.RGB(0xFFFFFF), 0),
			hover: ui.Alpha(core.RGB(0xFFFFFF), 0.08),
			ink:   ui.Alpha(text, panelCapsuleLabelAlpha),
		}
	}
	if selected {
		fill := ui.Alpha(text, 0.10)
		return capsuleTokens{rest: fill, hover: fill, ink: text}
	}
	return capsuleTokens{
		rest:  ui.Alpha(text, 0),
		hover: ui.Alpha(text, 0.07),
		ink:   ui.Alpha(text, panelCapsuleLabelAlpha),
	}
}

func segmentedButton(cx *core.Scope, spec segmentButtonSpec) core.Node {
	colors := ui.ColorsOf(cx)
	selected := func() bool { return spec.selected != nil && spec.selected() }
	ink := func() core.Color { return capsuleTokensFor(colors.Text(), selected(), cx.Dark()).ink }
	label := spec.text
	if spec.label != nil {
		label = spec.label
	}
	return base.Button{
		LabelFunc: label,
		TestID:    spec.testID,
		Selected:  spec.selected,
		OnPress: func(core.PressEvent) {
			if spec.onPress != nil {
				spec.onPress()
			}
		},
		Style: core.Style{
			Height:       core.Pt(30),
			Padding:      core.Symmetric(0, 11),
			CornerRadius: 15,
			BorderCurve:  core.BorderCurveContinuous,
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			Gap:          6,
			FlexShrink:   core.NoShrink,
		},
		StyleFunc: func() core.Style {
			tokens := capsuleTokensFor(colors.Text(), selected(), cx.Dark())
			return core.Style{
				Background: tokens.rest,
				Hover:      &core.Style{Background: tokens.hover},
			}
		},
		Children: []core.Node{
			segmentLeading(spec, ink),
			core.Text{
				ContentFunc: spec.text,
				MaxLines:    1,
				Style:       core.Style{FontSize: 13, FontWeight: ui.Medium},
				StyleFunc:   func() core.Style { return core.Style{Color: ink()} },
			},
		},
	}
}

func segmentLeading(spec segmentButtonSpec, ink func() core.Color) core.Node {
	if spec.dot != nil {
		return core.View{
			TestID: spec.testID + "-dot",
			Style: core.Style{
				Width: core.Pt(panelCapsuleLeadingDot), Height: core.Pt(panelCapsuleLeadingDot),
				CornerRadius: core.Points(panelCapsuleLeadingDot) / 2, FlexShrink: core.NoShrink,
			},
			StyleFunc: func() core.Style {
				return core.Style{Background: spec.dot()}
			},
		}
	}
	if spec.icon == nil {
		return core.View{}
	}
	return ui.IconOf(spec.icon, panelNavIconSize, ink)
}
