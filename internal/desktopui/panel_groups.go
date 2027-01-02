package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	// groupCapsuleLabelMaxWidth matches macOS panelNavCapsuleTextMax.
	groupCapsuleLabelMaxWidth = 132.0
	// The group and favorites dots follow macOS system colors, which each
	// resolve to a lighter or deeper shade for the current appearance. Custom
	// groups rotate through the system palette in creation order so neighboring
	// groups stay visually distinguishable.
	groupDotLightHex           = 0x5856D6
	groupDotDarkHex            = 0x5E5CE6
	capsuleFavoriteDotLightHex = 0xFF2D55
	capsuleFavoriteDotDarkHex  = 0xFF375F

	panelCapsuleGap              = 5
	panelCapsuleLeadingDot       = 10
	panelCapsuleActionSize       = 24
	panelCapsuleRailPaddingLeft  = 12
	panelCapsuleRailPaddingRight = 8
)

// groupDotPalette mirrors the macOS system color table in panelNavGroupDots;
// the first slot stays indigo for the first custom group.
var groupDotPalette = [presentation.GroupDotPaletteSize]struct {
	lightHex uint32
	darkHex  uint32
}{
	{groupDotLightHex, groupDotDarkHex}, // systemIndigoColor
	{0xFF9500, 0xFF9F0A},                // systemOrangeColor
	{0x30B0C7, 0x40C8E0},                // systemTealColor
	{0x34C759, 0x30D158},                // systemGreenColor
	{0x007AFF, 0x0A84FF},                // systemBlueColor
	{0xAF52DE, 0xBF5AF2},                // systemPurpleColor
	{0xA2845E, 0xAC8E68},                // systemBrownColor
}

func groupDotColor(dark bool, position int) core.Color {
	slot := groupDotPalette[presentation.GroupDotPaletteIndex(position)]
	return pick(dark, slot.darkHex, slot.lightHex)
}

func capsuleFavoriteDotColor(dark bool) core.Color {
	return pick(dark, capsuleFavoriteDotDarkHex, capsuleFavoriteDotLightHex)
}

func groupCapsule(cx *core.Scope, state *panelState, group presentation.GroupOption, position int) core.Node {
	selected := func() bool { return state.groupID.Get() == group.ID }
	button := segmentedButton(cx, segmentButtonSpec{
		dot:      func() core.Color { return groupDotColor(cx.Dark(), position) },
		text:     func() string { return groupCapsuleLabel(cx, group.Name) },
		label:    func() string { return group.Name },
		testID:   "capsule-group-" + group.ID,
		selected: selected,
		onPress:  func() { state.setCollection(group.ID, false) },
	})
	return ui.ContextMenu{
		OnOpenChange: state.popupKeys(cx, "", func(open bool, _ base.Reason) {
			if open {
				state.dismissGroupPrompt()
			}
		}),
		Trigger: button,
		TestID:  "group-menu-" + group.ID,
		Children: []core.Node{
			ui.MenuItem{
				TextFunc: func() string { return i18n.T(i18n.PanelRenameGroup) },
				Icon:     iconPencil,
				TestID:   "group-rename-" + group.ID,
				OnSelect: func() { state.openRenameGroup(group) },
			},
			ui.MenuItem{
				TextFunc: func() string { return i18n.T(i18n.PanelDeleteGroup) },
				Icon:     iconTrash,
				Variant:  ui.MenuItemDanger,
				TestID:   "group-delete-" + group.ID,
				OnSelect: func() { state.openDeleteGroup(group) },
			},
		},
	}
}

func groupCapsuleLabel(cx *core.Scope, name string) string {
	trimmed := strings.TrimSpace(name)
	return truncateLabelToWidth(trimmed, groupCapsuleLabelMaxWidth, func(label string) float64 {
		return float64(cx.MeasureText(label, core.Font{Size: 13, Weight: core.FontWeightNormal}).Width)
	})
}

func truncateLabelToWidth(label string, maxWidth float64, measure func(string) float64) string {
	if label == "" || measure(label) <= maxWidth {
		return label
	}
	runes := []rune(label)
	for n := len(runes) - 1; n > 0; n-- {
		candidate := string(runes[:n]) + "…"
		if measure(candidate) <= maxWidth {
			return candidate
		}
	}
	return "…"
}

func panelGroupAddButton(cx *core.Scope, state *panelState) core.Node {
	colors := ui.ColorsOf(cx)
	label := func() string { return i18n.T(i18n.PanelNewGroup) }
	buttonStyle := ui.Themed(cx, func() core.Style {
		hover := panelLabelInk(colors.Now(), cx.Dark())
		rest := core.Color(0)
		if state.groupPromptOpen.Get() {
			rest = ui.Alpha(hover, iconButtonHoverAlpha)
		}
		return core.Style{
			Background: rest,
			Hover:      &core.Style{Background: ui.Alpha(hover, iconButtonHoverAlpha)},
			Pressed:    &core.Style{Background: ui.Alpha(hover, iconButtonPressedAlpha)},
			Expanded:   &core.Style{Background: ui.Alpha(hover, iconButtonHoverAlpha)},
		}
	})
	plus := core.View{
		TestID:        "group-add",
		Role:          core.RoleButton,
		LabelFunc:     label,
		Expanded:      state.groupPromptOpen.Get,
		ShowsExpanded: true,
		OnPress: func(core.PressEvent) {
			if state.groupPromptOpen.GetUntracked() {
				state.setGroupPromptOpen(false)
				return
			}
			state.openCreateGroup()
		},
		Style: core.Style{
			Width:          core.Pt(panelCapsuleActionSize),
			Height:         core.Pt(panelCapsuleActionSize),
			CornerRadius:   panelCapsuleActionSize / 2,
			BorderCurve:    core.BorderCurveContinuous,
			FlexShrink:     core.NoShrink,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Disabled:       &core.Style{Opacity: core.Alpha(0.35)},
		},
		StyleFunc: buttonStyle,
		Children:  []core.Node{uiIcon(iconPlus, panelNavIconSize, func() core.Color { return panelSecondaryInk(colors.Now(), cx.Dark()) })},
	}
	return ui.Tooltip{TextFunc: label, Placement: core.PlaceBottom, Trigger: plus}
}

// panelGroupPrompt draws the group create/rename popover in the main window,
// anchored at its top-right corner. The capsule window stays non-activating,
// so the field keeps the keyboard in the main window.
func panelGroupPrompt(cx *core.Scope, state *panelState) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{
		When: state.groupPromptOpen.Get,
		Then: func(cx *core.Scope) core.Node {
			state.holdComponentKeys(cx)
			promptStyle := ui.Themed(cx, func() core.Style {
				return ui.FinOf(cx).Menu().Over(core.Style{
					CornerRadius: 12,
					BorderWidth:  1,
					Color:        ui.ColorsOf(cx).Text(),
				}).Merge(core.Style{
					Padding: core.All(12),
					Gap:     8,
					Width:   core.Pt(260),
				})
			})
			return core.Overlay{
				Anchor:    &state.groupPromptAnchor,
				Placement: core.PlaceBottom,
				Align:     core.AlignEnd,
				Offset:    4,
				Margin:    8,
				Role:      core.RoleDialog,
				OnPressOutside: func(core.Point) {
					state.setGroupPromptOpen(false)
				},
				OnCancel: func() {
					state.setGroupPromptOpen(false)
				},
				StyleFunc: promptStyle,
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string {
							if state.groupPromptRenameID.Get() != "" {
								return i18n.T(i18n.GroupRenameTitle)
							}
							return i18n.T(i18n.GroupNewTitle)
						},
						MaxLines:  1,
						Style:     core.Style{FontSize: 13, FontWeight: ui.Semibold},
						StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} },
					},
					ui.Input{
						Value:       state.groupPromptName.Get,
						OnChange:    func(value string) { state.groupPromptName.Set(value) },
						Placeholder: i18n.T(i18n.GroupNamePlaceholder),
						TestID:      "group-name-input",
						AutoFocus:   true,
						OnSubmit:    func(string) { state.submitGroupPrompt() },
						Style: core.Style{
							Height:       core.Pt(32),
							Padding:      core.Edges{Left: 10, Right: 10},
							CornerRadius: 8,
							BorderCurve:  core.BorderCurveContinuous,
						},
						StyleFunc: func() core.Style { return core.Style{Background: colors.Field()} },
					},
				},
			}
		},
	}
}
