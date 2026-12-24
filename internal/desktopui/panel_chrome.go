package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// panelCardSurface and panelCapsuleRailSurface approximate the macOS frosted
// glass surfaces: dark lifts the opaque NSGo surface with a faint blue tint,
// light uses the measured cool gray glass card (#DFE3E7) and a slightly lighter
// capsule rail (#E8EBEE).
func panelCardSurface(p ui.Palette, dark bool) core.Color {
	if dark {
		return panelDarkGlassSurface(p, 0.15)
	}
	return panelLightGlassSurface(p, 0.14)
}

func panelCapsuleRailSurface(p ui.Palette, dark bool) core.Color {
	if dark {
		return panelDarkGlassSurface(p, 0.22)
	}
	return panelLightGlassSurface(p, 0.10)
}

const (
	panelDarkGlassTintHex  = 0x5A7BA6
	panelDarkGlassTintMix  = 0.06
	panelLightGlassTintHex = 0x1A3652
)

func panelDarkGlassSurface(p ui.Palette, lift float32) core.Color {
	lifted := ui.Mix(p.Surface, p.Text, lift)
	return ui.Mix(lifted, core.RGB(panelDarkGlassTintHex), panelDarkGlassTintMix)
}

func panelLightGlassSurface(p ui.Palette, lift float32) core.Color {
	return ui.Mix(p.Surface, core.RGB(panelLightGlassTintHex), lift)
}

func panelCapsules(cx *core.Scope, state *panelState) core.Node {
	colors := ui.ColorsOf(cx)
	allLabel := func() string { return i18n.T(i18n.PanelAll) }
	favLabel := func() string { return i18n.T(i18n.PanelFavorites) }
	groupAvailable := float64(panelCardWidth-panelCapsuleRailPaddingLeft-panelCapsuleRailPaddingRight) -
		float64(panelCapsuleRailChildren*panelCapsuleGap) -
		segmentCapsuleWidth(cx, allLabel(), panelCapsuleLeadingDot) -
		segmentCapsuleWidth(cx, favLabel(), panelCapsuleLeadingDot) -
		panelCapsuleActionSize
	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Height:     core.Pct(100),
			Padding:    core.Edges{Left: panelCapsuleRailPaddingLeft, Right: panelCapsuleRailPaddingRight, Top: 4, Bottom: 4},
			Gap:        panelCapsuleGap,
			FlexShrink: core.NoShrink,
		},
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Children: []core.Node{
			segmentedButton(cx, segmentButtonSpec{
				dot:      func() core.Color { return panelTertiaryInk(colors.Now(), cx.Dark()) },
				text:     allLabel,
				testID:   "capsule-all",
				selected: func() bool { return !state.favoriteOnly.Get() && state.groupID.Get() == "" },
				onPress:  func() { state.setCollection("", false) },
			}),
			segmentedButton(cx, segmentButtonSpec{
				dot:      func() core.Color { return capsuleFavoriteDotColor(cx.Dark()) },
				text:     favLabel,
				testID:   "capsule-favorite",
				selected: func() bool { return state.favoriteOnly.Get() },
				onPress:  func() { state.setCollection("", true) },
			}),
			panelGroupCapsules(cx, state, groupAvailable),
			core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}},
			core.View{
				TestID:   "panel-new-group-slot",
				Style:    core.Style{FlexShrink: core.NoShrink},
				Children: []core.Node{panelGroupAddButton(cx, state)},
			},
		},
	}
}

// searchChange keeps Space as the preview toggle while an empty search field
// has focus, as the macOS search field does, and never swallows a space typed
// inside a query.
func searchChange(state *panelState) func(string) {
	return func(value string) {
		if value == " " && state.query.Get() == "" {
			if !state.shortcutBlocked() {
				state.togglePreview()
			}
			return
		}
		state.setQuery(value)
	}
}

// panelHeaderIconSize matches the macOS panel toolbar's 26pt icon frames.
const panelHeaderIconSize = 26

func panelHeader(cx *core.Scope, state *panelState) core.Node {
	colors := ui.ColorsOf(cx)
	transparent := ui.Alpha(colors.Text(), 0)
	// The macOS panel draws the search field as plain text directly on the
	// panel surface, with no rim or glyph, and places the toolbar icons to
	// its right with a 10pt gap before the first icon.
	search := core.View{
		// 2pt header gap + 8pt margin gives the macOS 10pt gap between the
		// search field and the first toolbar icon.
		Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Height: core.Pt(26), Margin: core.Edges{Right: 8}},
		Children: []core.Node{
			ui.Input{
				Value:       func() string { return state.query.Get() },
				OnChange:    searchChange(state),
				Placeholder: i18n.T(i18n.PanelSearchPlaceholder),
				TestID:      "history-search",
				AutoFocus:   true,
				Ref:         state.searchRef,
				OnSubmit:    func(string) { state.submitSearch() },
				Style: core.Style{
					Height:      core.Pt(26),
					Padding:     core.Edges{Left: 0, Right: 0},
					FontSize:    14,
					Background:  transparent,
					BorderColor: transparent,
					Hover:       &core.Style{BorderColor: transparent},
				},
				StyleFunc: func() core.Style {
					p := colors.Now()
					dark := cx.Dark()
					return core.Style{
						Color:            panelLabelInk(p, dark),
						PlaceholderColor: panelSecondaryInk(p, dark),
					}
				},
			},
		},
	}

	filterLabel := func() string { return i18n.T(i18n.PanelFilter) }
	filterActive := func() bool { return state.filter.Get() != "" }
	filterSpecs := filterSpecs()
	filterItems := make([]core.Node, 0, len(filterSpecs))
	for _, spec := range filterSpecs {
		if spec.value == "favorite" {
			continue
		}
		spec := spec
		filterItems = append(filterItems, ui.MenuItem{
			TextFunc: spec.label,
			Icon:     spec.menuIcon,
			Checked:  func() bool { return state.filter.Get() == spec.value },
			TestID:   "filter-" + filterName(spec.value),
			OnSelect: func() { state.setFilter(spec.value) },
		})
	}
	filterMenu := ui.Menu{
		Open:         func() bool { return state.filterMenuOpen.Get() },
		OnOpenChange: func(open bool, _ base.Reason) { state.setFilterMenuOpen(open) },
		Face: panelMenuFace(cx, iconButtonSpec{
			icon:     iconFilter,
			size:     panelHeaderIconSize,
			selected: filterActive,
			tint:     func() core.Color { return filterIconColor(colors, cx.Dark(), filterActive()) },
		}),
		Placement: core.PlaceBottom,
		Align:     core.AlignEnd,
		LabelFunc: filterLabel,
		TestID:    "history-filter",
		Children:  filterItems,
	}

	// The header toolbar follows macOS order from left to right: clear
	// history, filter, settings, and window pin at the far right.
	toolbarSlot := func(name string, child core.Node) core.Node {
		return core.View{
			TestID:   "history-toolbar-" + name,
			Style:    core.Style{FlexShrink: core.NoShrink},
			Children: []core.Node{child},
		}
	}
	var tools []core.Node
	if !state.model.ReadOnly {
		tools = append(tools, toolbarSlot("clear", panelIconButton(cx, iconButtonSpec{
			icon:    iconTrash,
			label:   func() string { return i18n.T(i18n.PanelClearHistory) },
			tooltip: func() string { return i18n.T(i18n.PanelClearHistory) },
			testID:  "history-clear",
			size:    panelHeaderIconSize,
			onPress: func() { state.clearOpen.Set(true) },
		})))
	}
	tools = append(tools, toolbarSlot("filter", filterMenu))
	if state.model.OpenSettings != nil {
		tools = append(tools, toolbarSlot("settings", panelIconButton(cx, iconButtonSpec{
			icon:     iconSettings,
			label:    func() string { return i18n.T(i18n.SettingsWindowTitle) },
			tooltip:  func() string { return i18n.T(i18n.SettingsWindowTitle) },
			testID:   "history-open-settings",
			size:     panelHeaderIconSize,
			keyHint:  keyHintSettings,
			hintHeld: state.keyHintHeld,
			onPress:  state.model.OpenSettings,
		})))
	}
	if !state.model.ReadOnly {
		tools = append(tools, toolbarSlot("pin", panelIconButton(cx, iconButtonSpec{
			icon: func() *core.SVG {
				if state.pinned.Get() {
					return iconPinFilled()
				}
				return iconPin()
			},
			label:    func() string { return pinLabel(state.pinned.Get()) },
			tooltip:  func() string { return pinLabel(state.pinned.Get()) },
			selected: func() bool { return state.pinned.Get() },
			testID:   "history-pin-window",
			size:     panelHeaderIconSize,
			keyHint:  keyHintPin,
			hintHeld: state.keyHintHeld,
			onPress:  func() { state.pinned.Set(!state.pinned.Get()) },
		})))
	}

	headerChildren := []core.Node{search}
	headerChildren = append(headerChildren, core.Show{
		When: state.compactCollections,
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 2, FlexShrink: core.NoShrink},
				Children: []core.Node{
					toolbarSlot("collection-all", panelIconButton(cx, iconButtonSpec{
						icon:     iconClipboard,
						label:    func() string { return i18n.T(i18n.PanelAll) },
						tooltip:  func() string { return i18n.T(i18n.PanelAll) },
						selected: func() bool { return !state.favoriteOnly.Get() && state.groupID.Get() == "" },
						testID:   "history-collection-all",
						size:     panelHeaderIconSize,
						onPress:  func() { state.setCollection("", false) },
					})),
					toolbarSlot("collection-favorite", panelIconButton(cx, iconButtonSpec{
						icon:     iconStarFilled,
						label:    func() string { return i18n.T(i18n.PanelFavorites) },
						tooltip:  func() string { return i18n.T(i18n.PanelFavorites) },
						selected: func() bool { return state.favoriteOnly.Get() },
						testID:   "history-collection-favorite",
						size:     panelHeaderIconSize,
						onPress:  func() { state.setCollection("", true) },
					})),
				},
			}
		},
	})
	headerChildren = append(headerChildren, tools...)
	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Padding:    core.Edges{Left: 13, Right: 8.5, Top: 8.5, Bottom: 4.5},
			Gap:        2,
			FlexShrink: core.NoShrink,
		},
		Children: headerChildren,
	}
}

func filterName(value string) string {
	if value == "" {
		return "all"
	}
	return value
}

func filterIconColor(colors ui.Colors, dark, active bool) core.Color {
	if active {
		return colors.Accent()
	}
	return panelSecondaryInk(colors.Now(), dark)
}

func pinLabel(pinned bool) string {
	if pinned {
		return i18n.T(i18n.PanelUnpinWindow)
	}
	return i18n.T(i18n.PanelPinWindow)
}
