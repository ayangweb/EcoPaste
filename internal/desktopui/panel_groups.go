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
	// The group and favorites dots follow macOS systemIndigoColor and
	// systemPinkColor, which each resolve to a lighter or deeper shade for the
	// current appearance.
	groupDotLightHex           = 0x5856D6
	groupDotDarkHex            = 0x5E5CE6
	capsuleFavoriteDotLightHex = 0xFF2D55
	capsuleFavoriteDotDarkHex  = 0xFF375F

	// The capsule widths below mirror segmentedButton so the rail can decide
	// which groups fit before layout.
	panelCapsulePadX             = 11
	panelCapsuleLabelGap         = 6
	panelCapsuleGap              = 5
	panelCapsuleLeadingIcon      = 14
	panelCapsuleLeadingDot       = 10
	panelCapsuleActionSize       = 24
	panelCapsuleRailPaddingLeft  = 12
	panelCapsuleRailPaddingRight = 8
	panelCapsuleRailChildren     = 4
)

func groupDotColor(dark bool) core.Color {
	return pick(dark, groupDotDarkHex, groupDotLightHex)
}

func capsuleFavoriteDotColor(dark bool) core.Color {
	return pick(dark, capsuleFavoriteDotDarkHex, capsuleFavoriteDotLightHex)
}

func panelGroupCapsules(cx *core.Scope, state *panelState, available float64) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		groups := state.groups.Get()
		if len(groups) == 0 {
			return core.View{}
		}
		visible, hidden, overflow := fitGroupCapsules(cx, groups, state.groupID.Get(), available)
		children := make([]core.Node, 0, len(visible)+1)
		for _, group := range visible {
			children = append(children, groupCapsule(cx, state, group))
		}
		if overflow {
			children = append(children, groupOverflowMenu(cx, state, hidden))
		}
		return core.View{
			TestID: "group-capsules",
			Style: core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: panelCapsuleGap,
				FlexShrink: core.NoShrink,
			},
			Children: children,
		}
	})
}

func segmentCapsuleWidth(cx *core.Scope, label string, leading float64) float64 {
	text := float64(cx.MeasureText(label, core.Font{Size: 13, Weight: core.FontWeightNormal}).Width)
	return 2*panelCapsulePadX + leading + panelCapsuleLabelGap + text + 1
}

// fitGroupCapsules picks the group capsules that fit beside the fixed
// collection capsules. The selected group always stays visible; groups that
// do not fit move into the overflow menu so the add button is never pushed
// out of the rail.
func fitGroupCapsules(cx *core.Scope, groups []presentation.GroupOption, selectedID string, available float64) (visible, hidden []presentation.GroupOption, overflow bool) {
	widths := make([]float64, len(groups))
	total := 0.0
	for i, group := range groups {
		widths[i] = segmentCapsuleWidth(cx, groupCapsuleLabel(cx, group.Name), panelCapsuleLeadingDot)
		total += widths[i]
		if i > 0 {
			total += panelCapsuleGap
		}
	}
	if total <= available {
		return groups, nil, false
	}

	budget := available - panelCapsuleActionSize
	shown := make([]bool, len(groups))
	used := 0.0
	for i, group := range groups {
		if group.ID != selectedID || widths[i]+panelCapsuleGap > budget {
			continue
		}
		shown[i] = true
		used += widths[i] + panelCapsuleGap
	}
	for i := range groups {
		if shown[i] || groups[i].ID == selectedID {
			continue
		}
		if used+widths[i]+panelCapsuleGap > budget {
			continue
		}
		shown[i] = true
		used += widths[i] + panelCapsuleGap
	}
	for i, group := range groups {
		if shown[i] {
			visible = append(visible, group)
		} else {
			hidden = append(hidden, group)
		}
	}
	if len(hidden) == 0 {
		return groups, nil, false
	}
	return visible, hidden, true
}

func groupOverflowMenu(cx *core.Scope, state *panelState, hidden []presentation.GroupOption) core.Node {
	items := make([]core.Node, 0, len(hidden))
	for _, group := range hidden {
		items = append(items, ui.MenuItem{
			TextFunc: func() string { return group.Name },
			Leading: core.View{
				Style: core.Style{
					Width: core.Pt(panelCapsuleLeadingIcon), Height: core.Pt(panelCapsuleLeadingIcon),
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{core.View{
					TestID: "group-overflow-dot-" + group.ID,
					Style: core.Style{
						Width: core.Pt(panelCapsuleLeadingDot), Height: core.Pt(panelCapsuleLeadingDot),
						CornerRadius: core.Points(panelCapsuleLeadingDot) / 2,
					},
					StyleFunc: func() core.Style {
						return core.Style{Background: groupDotColor(cx.Dark())}
					},
				}},
			},
			Checked: func() bool { return state.groupID.Get() == group.ID },
			TestID:  "group-overflow-" + group.ID,
			OnSelect: func() {
				state.setCollection(group.ID, false)
			},
		})
	}
	return ui.Menu{
		OnOpenChange: func(open bool, _ base.Reason) {
			if open {
				state.dismissGroupPrompt()
			}
		},
		Face: panelMenuFace(cx, iconButtonSpec{
			icon: iconDots,
			size: panelCapsuleActionSize,
		}),
		Placement: core.PlaceBottom,
		Align:     core.AlignEnd,
		LabelFunc: func() string { return i18n.T(i18n.PanelMoreGroups) },
		TestID:    "group-overflow",
		Children:  items,
	}
}

func groupCapsule(cx *core.Scope, state *panelState, group presentation.GroupOption) core.Node {
	selected := func() bool { return state.groupID.Get() == group.ID }
	button := segmentedButton(cx, segmentButtonSpec{
		dot:      func() core.Color { return groupDotColor(cx.Dark()) },
		text:     func() string { return groupCapsuleLabel(cx, group.Name) },
		label:    func() string { return group.Name },
		testID:   "capsule-group-" + group.ID,
		selected: selected,
		onPress:  func() { state.setCollection(group.ID, false) },
	})
	return ui.ContextMenu{
		OnOpenChange: func(open bool, _ base.Reason) {
			if open {
				state.dismissGroupPrompt()
			}
		},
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
		Children: []core.Node{hintedIcon(state.keyHintHeld, keyHintNewGroup, "key-hint-group-add", func() core.Node {
			return ui.Icon(iconPlus, panelNavIconSize, func() core.Color {
				return panelSecondaryInk(colors.Now(), cx.Dark())
			})
		})},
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
