package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type panelState struct {
	*historyState
	model            Model
	previewOpen      *core.Signal[bool]
	filterMenuOpen   *core.Signal[bool]
	shortcutHelpOpen *core.Signal[bool]
	pinned           *core.Signal[bool]
	searchRef        *core.Ref
}

func newPanelState(cx *core.Scope, model Model) *panelState {
	pinned := model.Pinned
	if pinned == nil {
		pinned = core.NewSignal(cx, false)
	}
	return &panelState{
		historyState:     newHistoryState(cx, model.History),
		model:            model,
		previewOpen:      core.NewSignal(cx, false),
		filterMenuOpen:   core.NewSignal(cx, false),
		shortcutHelpOpen: core.NewSignal(cx, false),
		pinned:           pinned,
		searchRef:        new(core.Ref),
	}
}

// ClipboardPanel returns the view of the borderless clipboard panel. It
// follows the macOS panel: search and tools on top, a list of rich rows and a
// floating preview over the list.
func ClipboardPanel(model Model) func(*core.Scope) core.Node {
	var state *panelState
	return func(cx *core.Scope) core.Node {
		i18n.Watch(cx)
		ui.SetAdapt(cx, ui.Adapt{Touch: ui.TouchAuto, Compact: ui.CompactOff, System: ui.SystemAuto})
		if state == nil {
			state = newPanelState(cx, model)
		}
		cx.Effect(func() {
			i18n.Watch(cx)
			cx.SetTitle(i18n.T(i18n.PanelHistoryLabel))
		})
		focused := false
		cx.Effect(func() {
			switch cx.Env().Lifecycle() {
			case core.LifecycleActive:
				if !focused {
					focused = true
					if state.searchRef != nil {
						state.searchRef.Focus()
					}
				}
			case core.LifecycleInactive:
				if focused {
					focused = false
					state.shortcutHelpOpen.Set(false)
					if !state.pinned.Get() && model.OnFocusLost != nil {
						model.OnFocusLost()
					}
				}
			default:
				focused = false
			}
		})
		bindPanelShortcuts(cx, state)
		colors := ui.ColorsOf(cx)
		card := core.View{
			Style: core.Style{
				Width:        core.Pct(100),
				Height:       core.Pct(100),
				Direction:    core.Column,
				CornerRadius: 16,
				BorderCurve:  core.BorderCurveContinuous,
				BorderWidth:  1,
				Overflow:     core.Hidden,
				MinWidth:     core.Pt(0),
				MinHeight:    core.Pt(0),
			},
			StyleFunc: func() core.Style {
				return core.Style{
					Background:  colors.Surface(),
					BorderColor: colors.Border(),
					Shadows: []core.BoxShadow{
						ui.Shadow(0, 12, 32, -8, ui.Alpha(0x000000, 0.34)),
					},
				}
			},
			Children: []core.Node{
				panelCapsules(cx, state),
				panelHeader(cx, state),
				panelListArea(cx, state),
				panelFooter(cx, state),
				panelDialogs(cx, state),
			},
		}
		return core.View{
			Style:    core.Style{Width: core.Pct(100), Height: core.Pct(100), Padding: core.All(8), Direction: core.Column},
			Children: []core.Node{card},
		}
	}
}

func panelCapsules(cx *core.Scope, state *panelState) core.Node {
	colors := ui.ColorsOf(cx)
	allLabel := func() string { return i18n.T(i18n.PanelAll) }
	favLabel := func() string { return i18n.T(i18n.PanelFavorites) }
	groupAvailable := float64(panelCardWidth-2*panelCapsuleRailPaddingX) -
		float64(panelCapsuleRailChildren*panelCapsuleGap) -
		segmentCapsuleWidth(cx, allLabel(), panelCapsuleLeadingIcon) -
		segmentCapsuleWidth(cx, favLabel(), panelCapsuleLeadingIcon) -
		panelCapsuleActionSize
	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Height:     core.Pt(42),
			Padding:    core.Symmetric(4, 12),
			Gap:        6,
			Borders:    core.Edges{Bottom: 1},
			FlexShrink: core.NoShrink,
		},
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		StyleFunc: func() core.Style {
			return core.Style{BorderColor: colors.Line()}
		},
		Children: []core.Node{
			segmentedButton(cx, segmentButtonSpec{
				symbol:   kubai.Clipboard,
				text:     allLabel,
				testID:   "capsule-all",
				selected: func() bool { return !state.favoriteOnly.Get() && state.groupID.Get() == "" },
				onPress:  func() { state.setCollection("", false) },
			}),
			segmentedButton(cx, segmentButtonSpec{
				symbol:   kubai.Star,
				text:     favLabel,
				testID:   "capsule-favorite",
				selected: func() bool { return state.favoriteOnly.Get() },
				onPress:  func() { state.setCollection("", true) },
			}),
			panelGroupCapsules(cx, state, groupAvailable),
			core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}},
			panelGroupPopover(cx, state),
		},
	}
}

func panelHeader(cx *core.Scope, state *panelState) core.Node {
	colors := ui.ColorsOf(cx)
	search := core.View{
		Style: core.Style{Position: core.Relative, FlexGrow: 1, MinWidth: core.Pt(0), Height: core.Pt(32)},
		Children: []core.Node{
			ui.Input{
				Value:       func() string { return state.query.Get() },
				OnChange:    state.setQuery,
				Placeholder: i18n.T(i18n.PanelSearchPlaceholder),
				TestID:      "history-search",
				AutoFocus:   true,
				Ref:         state.searchRef,
				OnSubmit:    func(string) { state.activateSelection() },
				Style: core.Style{
					Height:       core.Pt(32),
					Padding:      core.Edges{Left: 30, Right: 30},
					CornerRadius: 10,
					BorderCurve:  core.BorderCurveContinuous,
					Background:   colors.Field(),
				},
			},
			core.View{
				Style: core.Style{
					Position: core.Absolute, Left: core.Pt(9), Top: core.Pt(0), Bottom: core.Pt(0),
					Width: core.Pt(16), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				},
				PointerEvents: core.PointerEventsNone,
				Children:      []core.Node{kubai.Icon{Symbol: kubai.Search(), Size: 15, Color: colors.Muted()}},
			},
			core.Show{
				When: func() bool { return state.query.Get() != "" },
				Then: func(*core.Scope) core.Node {
					return core.View{
						Style: core.Style{Position: core.Absolute, Right: core.Pt(2), Top: core.Pt(2)},
						Children: []core.Node{kubaiIconButton(cx, iconButtonSpec{
							symbol:  kubai.CircleX,
							label:   func() string { return i18n.T(i18n.CommonCancel) },
							testID:  "history-search-clear",
							size:    24,
							variant: kubai.VariantSoft,
							onPress: func() { state.setQuery("") },
						})},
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
			Checked:  func() bool { return state.filter.Get() == spec.value },
			TestID:   "filter-" + filterName(spec.value),
			OnSelect: func() { state.setFilter(spec.value) },
		})
	}
	filterMenu := ui.Menu{
		Open:         func() bool { return state.filterMenuOpen.Get() },
		OnOpenChange: func(open bool, _ base.Reason) { state.filterMenuOpen.Set(open) },
		Face: kubaiMenuFace(cx, iconButtonSpec{
			symbol:   kubai.Sliders,
			selected: filterActive,
			tint:     func() core.Color { return filterIconColor(colors, filterActive()) },
		}),
		Placement: core.PlaceBottom,
		Align:     core.AlignEnd,
		LabelFunc: filterLabel,
		TestID:    "history-filter",
		Children:  filterItems,
	}

	var tools []core.Node
	tools = append(tools, filterMenu)
	if !state.model.ReadOnly {
		tools = append(tools, kubaiIconButton(cx, iconButtonSpec{
			symbol: func() *kubai.Symbol {
				if state.pinned.Get() {
					return kubai.PinOff()
				}
				return kubai.Pin()
			},
			label:    func() string { return pinLabel(state.pinned.Get()) },
			tooltip:  func() string { return pinLabel(state.pinned.Get()) },
			selected: func() bool { return state.pinned.Get() },
			testID:   "history-pin-window",
			onPress:  func() { state.pinned.Set(!state.pinned.Get()) },
		}))
		tools = append(tools, kubaiIconButton(cx, iconButtonSpec{
			symbol:   kubai.Trash,
			label:    func() string { return i18n.T(i18n.PanelClearHistory) },
			tooltip:  func() string { return i18n.T(i18n.PanelClearHistory) },
			tint:     func() core.Color { return colors.Danger() },
			testID:   "history-clear",
			disabled: func() bool { return state.total.Get() == 0 },
			onPress:  func() { state.clearOpen.Set(true) },
		}))
	}
	if state.model.OpenSettings != nil {
		tools = append(tools, kubaiIconButton(cx, iconButtonSpec{
			symbol:  kubai.Settings,
			label:   func() string { return i18n.T(i18n.SettingsWindowTitle) },
			tooltip: func() string { return i18n.T(i18n.SettingsWindowTitle) },
			testID:  "history-open-settings",
			onPress: state.model.OpenSettings,
		}))
	}

	headerChildren := []core.Node{search}
	headerChildren = append(headerChildren, tools...)
	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Padding:    core.Edges{Left: 12, Right: 10, Top: 8, Bottom: 6},
			Gap:        4,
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

func filterIconColor(colors ui.Colors, active bool) core.Color {
	if active {
		return colors.Accent()
	}
	return colors.Text()
}

func pinLabel(pinned bool) string {
	if pinned {
		return i18n.T(i18n.PanelUnpinWindow)
	}
	return i18n.T(i18n.PanelPinWindow)
}
