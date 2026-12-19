package desktopui

import (
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// singleClickDelay is the double-click window a single click waits through, so
// a second click cancels it and runs only the double-click action.
const singleClickDelay = 500 * time.Millisecond

// Panel chrome geometry follows the macOS panel's two windows: a 420x42
// capsule bar above a 420x560 card with a 10pt gap between them.
const (
	PanelMainWidth     = 420
	PanelMainHeight    = 560
	PanelCapsuleWidth  = 420
	PanelCapsuleHeight = 42
	PanelCapsuleGap    = 10

	panelCardWidth            = PanelMainWidth
	panelCardHeight           = PanelMainHeight
	panelCardRadius           = 16
	panelSurfaceBorder        = 1
	panelCapsuleWidth         = PanelCapsuleWidth
	panelCapsuleHeight        = PanelCapsuleHeight
	panelCapsuleRadius        = 21
	panelCapsuleSurfaceHeight = panelCapsuleHeight
	panelCapsuleSurfaceGap    = PanelCapsuleGap
	panelCapsuleSurfaceRadius = panelCapsuleRadius
)

type panelState struct {
	*historyState
	scope            *core.Scope
	model            Model
	previewOpen      *core.Signal[bool]
	filterMenuOpen   *core.Signal[bool]
	shortcutHelpOpen *core.Signal[bool]
	pinned           *core.Signal[bool]
	searchRef        *core.Ref
	listAreaRef      *core.Ref
	previewRef       *core.Ref
	previewImage     *core.Signal[previewImageDimensions]
	previewViewport  *core.Signal[core.Size]
	previewAnchorOff *core.Signal[bool]
	previewPlacement *core.Signal[core.Placement]
	previewArrowY    *core.Signal[float64]
	// previewSelection and previewSelectionID remember the live preview text
	// selection and the entry it belongs to, so a stale selection from a
	// closed or switched preview never overrides the list copy shortcut.
	previewSelection   string
	previewSelectionID string
	previewReported    core.Size
	display            *core.Signal[presentation.PanelDisplay]
	hoveredID          *core.Signal[string]
	keyHintHeld        *core.Signal[bool]
	keyHintFirst       *core.Signal[int]
	keyHintPolling     func()
	keyScope           *core.Scope
	searchDeleteScope  *core.Scope
	searchDelete       []func()
	pendingClick       *time.Timer
	pendingClickID     string
	pendingPaste       bool
	groupPromptAnchor  core.Ref
	panelFade          *core.AnimatedValue
	panelFadeStyle     *core.AnimatedStyle
	panelFadeEpoch     *core.Signal[int]
}

func newPanelState(cx *core.Scope, model Model) *panelState {
	pinned := model.Pinned
	if pinned == nil {
		pinned = core.NewSignal(cx, false)
	}
	fade := core.NewAnimatedValue(cx, 0)
	previewOpen := core.NewSignal(cx, false)
	history := newHistoryState(cx, model.History)
	history.previewOpen = previewOpen
	state := &panelState{
		historyState:      history,
		scope:             cx,
		model:             model,
		groupPromptAnchor: core.Ref{},
		panelFade:         fade,
		panelFadeStyle:    &core.AnimatedStyle{Opacity: fade},
		panelFadeEpoch:    core.NewSignal(cx, 0),
		previewOpen:       previewOpen,
		filterMenuOpen:    core.NewSignal(cx, false),
		shortcutHelpOpen:  core.NewSignal(cx, false),
		pinned:            pinned,
		searchRef:         new(core.Ref),
		listAreaRef:       new(core.Ref),
		previewRef:        new(core.Ref),
		previewImage:      core.NewSignal(cx, previewImageDimensions{}),
		previewViewport:   core.NewSignal(cx, core.Size{}),
		previewAnchorOff:  core.NewSignal(cx, false),
		previewPlacement:  core.NewSignal(cx, core.PlaceRight),
		previewArrowY:     core.NewSignal(cx, float64(previewCardMinHeight)/2),
		display:           core.NewSignal(cx, panelDisplay(model)),
		hoveredID:         core.NewSignal(cx, ""),
		keyHintHeld:       core.NewSignal(cx, false),
		keyHintFirst:      core.NewSignal(cx, 0),
	}
	history.restoreFocus = state.restoreSearchFocus
	history.closePreview = state.closePreview
	history.queryChanged = state.syncSearchDeleteShortcuts
	return state
}

// syncSearchDeleteShortcuts keeps Delete and Backspace removing the selected
// row only while the search field is empty, as macOS does. While a query is
// being edited those keys must stay with the text field, and a KeyAlways
// binding would consume them before the field sees the press.
func (s *panelState) syncSearchDeleteShortcuts() {
	scope := s.keyScope
	if scope == nil {
		return
	}
	if s.searchDeleteScope != scope {
		for _, remove := range s.searchDelete {
			remove()
		}
		s.searchDelete = nil
		s.searchDeleteScope = scope
	}
	if s.query.Get() != "" {
		for _, remove := range s.searchDelete {
			remove()
		}
		s.searchDelete = nil
		return
	}
	if len(s.searchDelete) > 0 {
		return
	}
	options := core.KeyOptions{When: core.KeyAlways, FocusWithin: s.searchRef}
	for _, key := range []string{"backspace", "delete"} {
		s.searchDelete = append(s.searchDelete, scope.OnKeySequenceWith([]string{key}, options, s.deleteSelectedItem))
	}
}

func (s *panelState) deleteSelectedItem() {
	if s.shortcutBlocked() || s.model.ReadOnly {
		return
	}
	if row, ok := s.selectedRow(); !ok || !row.CanDelete {
		return
	}
	s.requestDelete()
}

// restoreSearchFocus returns keyboard ownership to the search field after a
// focused overlay unmounts, matching the macOS panel returning first responder
// to its search field. Hidden panels never take focus from the foreground app.
func (s *panelState) restoreSearchFocus() {
	if s.scope == nil || !s.engaged() || s.searchRef == nil {
		return
	}
	s.searchRef.Focus()
}

// engaged reports whether the panel owns keyboard interaction through either
// its active OS window or the platform's non-activating activation signal.
func (s *panelState) engaged() bool {
	if s.model.PanelActive != nil {
		return s.model.PanelActive.Get()
	}
	return s.scope != nil && s.scope.Env().Lifecycle() == core.LifecycleActive
}

func (s *panelState) setFilterMenuOpen(open bool) {
	wasOpen := s.filterMenuOpen.Get()
	s.filterMenuOpen.Set(open)
	if wasOpen && !open {
		s.restoreSearchFocus()
	}
}

// refreshDisplay keeps row density and note reveal in step with the settings
// that were applied while the panel was hidden.
func (s *panelState) refreshDisplay() {
	next := panelDisplay(s.model)
	if s.display.Get() != next {
		s.display.Set(next)
	}
}

func (s *panelState) setHoveredRow(id string) {
	if id != "" && s.hoveredID.Get() != id {
		s.hoveredID.Set(id)
	}
}

func (s *panelState) clearHoveredRow(id string) {
	if s.hoveredID.Get() == id {
		s.hoveredID.Set("")
	}
}

// clickRow mirrors the macOS table click rules: a click selects the row and
// only runs the configured single or double click action. A double click
// cancels the pending single-click action and runs only the double-click one.
func (s *panelState) clickRow(id string, clicks int) {
	if id == "" {
		return
	}
	rows := s.rows.Get()
	index := -1
	for i, row := range rows {
		if row.ID == id {
			index = i
			break
		}
	}
	s.selectRow(id)
	if s.searchRef != nil {
		s.searchRef.Blur()
	}
	if index >= 0 {
		s.revealIndex(index)
	}
	if s.model.ReadOnly || s.model.History == nil {
		return
	}
	behavior := s.model.History.PanelOptions().Behavior
	switch {
	case clicks == 2:
		s.cancelPendingClick()
		if behavior.DoubleClick {
			s.runClickAction(id, behavior.Paste)
		}
	case clicks == 1 && behavior.SingleClick:
		s.scheduleClickAction(id, behavior.Paste)
	default:
		s.cancelPendingClick()
	}
}

func (s *panelState) scheduleClickAction(id string, paste bool) {
	s.cancelPendingClick()
	s.pendingClickID = id
	s.pendingPaste = paste
	var timer *time.Timer
	timer = time.AfterFunc(singleClickDelay, func() {
		s.scope.Post(func() {
			if s.pendingClick != timer || s.pendingClickID != id {
				return
			}
			paste := s.pendingPaste
			s.cancelPendingClick()
			s.runClickAction(id, paste)
		})
	})
	s.pendingClick = timer
}

func (s *panelState) cancelPendingClick() {
	if s.pendingClick != nil {
		s.pendingClick.Stop()
		s.pendingClick = nil
	}
	s.pendingClickID = ""
}

func (s *panelState) runClickAction(id string, paste bool) {
	if s.model.ReadOnly || s.model.History == nil {
		return
	}
	if paste {
		s.pasteID(id)
		return
	}
	s.copyID(id, false)
}

func (s *panelState) togglePreview() {
	if s.selectedID.Get() == "" {
		return
	}
	next := !s.previewOpen.Get()
	if !next {
		s.closePreview()
		return
	}
	if err := s.previewFailure(s.selectedID.Get()); err != nil {
		s.preview.Set(presentation.HistoryPreview{})
		s.failNotice(i18n.NoticePreviewFailed, err)
		return
	}
	s.hoveredID.Set("")
	s.previewAnchorOff.Set(false)
	s.previewOpen.Set(true)
	s.clearPreviewSelection()
	s.scope.Post(func() {
		if s.previewOpen.Get() && s.previewRef != nil {
			s.previewRef.Focus()
		}
	})
}

// closeTransient dismisses overlays and dialogs when the panel hides so the
// next open starts with the same clean surface as the macOS panel.
func (s *panelState) closeTransient() {
	s.cancelPendingClick()
	s.cancelRequests()
	s.hoveredID.Set("")
	s.previewAnchorOff.Set(false)
	s.previewOpen.Set(false)
	s.clearPreviewSelection()
	s.filterMenuOpen.Set(false)
	s.shortcutHelpOpen.Set(false)
	s.groupPromptOpen.Set(false)
	s.groupPromptName.Set("")
	s.groupPromptRenameID.Set("")
	s.groupDeleteOpen.Set(false)
	s.groupDeleteID.Set("")
	s.deleteOpen.Set(false)
	s.pendingID.Set("")
	s.clearOpen.Set(false)
	s.closeNoteEditor()
	s.notices.dismiss(panelNoticeID)
}

// ClipboardPanel returns the capsule rail and main card stacked in one view,
// for tests and non-Windows shells. Windows opens the two views as separate
// bound windows through ClipboardPanelWindows.
func ClipboardPanel(model Model) func(*core.Scope) core.Node {
	var state *panelState
	return func(cx *core.Scope) core.Node {
		preparePanelScope(cx)
		state = ensurePanelState(cx, model, state)
		return core.View{
			TestID: "panel-windows",
			Style: core.Style{
				Width:     core.Pct(100),
				Height:    core.Pct(100),
				Direction: core.Column,
				Gap:       core.Points(panelCapsuleSurfaceGap),
			},
			Children: []core.Node{
				core.View{
					Style: core.Style{
						Width:      core.Pct(100),
						Height:     core.Pt(panelCapsuleHeight),
						FlexShrink: core.NoShrink,
					},
					Children: []core.Node{panelCapsuleRoot(cx, state)},
				},
				core.View{
					Style: core.Style{
						Width:     core.Pct(100),
						FlexGrow:  1,
						MinHeight: core.Pt(0),
						Direction: core.Column,
					},
					Children: []core.Node{panelMainRoot(cx, state, model)},
				},
			},
		}
	}
}

// ClipboardPanelWindows returns the roots of the two native panel windows:
// the main card and its capsule child. They share one panel state, and only
// the main window carries lifecycle effects and keyboard shortcuts.
// blankListDrag reports whether a point in the main window's points lands on
// the empty background of the history list, which the native window layer
// turns into a window drag just as macOS does for the table background.
func ClipboardPanelWindows(model Model) (main, capsule func(*core.Scope) core.Node, blankListDrag func(x, y float64) bool) {
	var state *panelState
	ensure := func(cx *core.Scope) *panelState {
		preparePanelScope(cx)
		state = ensurePanelState(cx, model, state)
		return state
	}
	main = func(cx *core.Scope) core.Node {
		return panelMainRoot(cx, ensure(cx), model)
	}
	capsule = func(cx *core.Scope) core.Node {
		return panelCapsuleRoot(cx, ensure(cx))
	}
	blankListDrag = func(x, y float64) bool {
		return state != nil && state.blankListDragAt(x, y)
	}
	return main, capsule, blankListDrag
}

func preparePanelScope(cx *core.Scope) {
	i18n.Watch(cx)
	ui.SetAdapt(cx, ui.Adapt{Touch: ui.TouchAuto, Compact: ui.CompactOff, System: ui.SystemAuto})
	// macOS keeps scroll indicators overlaid and visible only while
	// scrolling; NSGo's default Windows indicator stays pinned and bright.
	base.SetScrollbarTheme(cx, ui.ScrollbarTheme(cx))
}

func ensurePanelState(cx *core.Scope, model Model, state *panelState) *panelState {
	if state == nil {
		state = newPanelState(cx, model)
	}
	return state
}

func panelMainRoot(cx *core.Scope, state *panelState, model Model) core.Node {
	cx.Effect(func() {
		i18n.Watch(cx)
		cx.SetTitle(i18n.T(i18n.PanelHistoryLabel))
	})
	focused := false
	cx.Effect(func() {
		lifecycle := cx.Env().Lifecycle()
		active := lifecycle == core.LifecycleActive
		if model.PanelActive != nil {
			// A non-activating platform panel reports keyboard ownership
			// itself; the OS lifecycle may stay Active after it lost the
			// foreground for real, so it cannot be the source of truth.
			active = model.PanelActive.Get()
		}
		if active {
			if !focused {
				focused = true
				state.startPanelFadeIn(cx)
				state.refreshDisplay()
				state.openPanel()
				state.startKeyHintPolling(cx)
				if state.searchRef != nil {
					state.searchRef.Focus()
				}
			}
			return
		}
		if !focused {
			return
		}
		focused = false
		if model.PanelActive != nil || lifecycle == core.LifecycleInactive {
			state.stopKeyHintPolling()
			state.closeTransient()
			if !state.pinned.Get() && model.OnFocusLost != nil {
				model.OnFocusLost()
			}
		}
	})
	bindPanelShortcuts(cx, state)
	colors := ui.ColorsOf(cx)
	card := core.View{
		TestID: "panel-card",
		Style: core.Style{
			Width:     core.Pct(100),
			FlexGrow:  1,
			Direction: core.Column,
			MinWidth:  core.Pt(0),
			MinHeight: core.Pt(0),
		},
		Children: []core.Node{
			panelHeader(cx, state),
			panelListArea(cx, state),
			panelFooter(cx, state),
			panelDialogs(cx, state),
		},
	}
	surface := core.View{
		TestID: "panel-surface",
		Style: core.Style{
			Width:        core.Pct(100),
			FlexGrow:     1,
			Direction:    core.Column,
			CornerRadius: panelCardRadius,
			BorderCurve:  core.BorderCurveContinuous,
			BorderWidth:  panelSurfaceBorder,
			Overflow:     core.Hidden,
			MinWidth:     core.Pt(0),
			MinHeight:    core.Pt(0),
		},
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		StyleFunc: func() core.Style {
			return core.Style{
				Background:  panelCardSurface(colors.Now(), cx.Dark()),
				BorderColor: colors.Border(),
				Shadows: []core.BoxShadow{
					ui.Shadow(0, 12, 32, -8, ui.Alpha(0x000000, 0.34)),
				},
			}
		},
		Children: []core.Node{card},
	}
	anchor := core.View{
		TestID: "group-prompt-anchor",
		Style: core.Style{
			Position: core.Absolute,
			Right:    core.Pt(9),
			Top:      core.Pt(0),
			Width:    core.Pt(1),
			Height:   core.Pt(1),
		},
		PointerEvents: core.PointerEventsNone,
		Ref:           &state.groupPromptAnchor,
	}
	return core.View{
		TestID: "panel-root",
		Style: core.Style{
			Width:     core.Pct(100),
			Height:    core.Pct(100),
			Direction: core.Column,
			Animated:  state.panelFadeStyle,
		},
		Children: []core.Node{
			surface,
			state.notices.toasts(ui.ToastBottom, 30, "panel-notices"),
			anchor,
			panelGroupPrompt(cx, state),
		},
	}
}

func panelCapsuleRoot(cx *core.Scope, state *panelState) core.Node {
	colors := ui.ColorsOf(cx)
	fade := core.NewAnimatedValue(cx, 1)
	fadeStyle := &core.AnimatedStyle{Opacity: fade}
	cx.Effect(func() {
		epoch := state.panelFadeEpoch.Get()
		if epoch == 0 || core.Untracked(cx, cx.Env().ReduceMotion) {
			fade.Set(1)
			return
		}
		fade.Set(0)
		cx.StartAnimation(core.Timing(fade, 1, core.TimingConfig{
			Duration: panelFadeDuration,
			Easing:   core.BezierEasing(core.EaseOut),
		}), nil)
	})
	return core.View{
		TestID: "panel-capsule-rail",
		Style: core.Style{
			Width:        core.Pct(100),
			Height:       core.Pct(100),
			CornerRadius: panelCapsuleSurfaceRadius,
			BorderCurve:  core.BorderCurveContinuous,
			BorderWidth:  panelSurfaceBorder,
			Animated:     fadeStyle,
		},
		StyleFunc: func() core.Style {
			p := colors.Now()
			return core.Style{
				Background:  panelCapsuleRailSurface(p, cx.Dark()),
				BorderColor: p.Border,
				Shadows: []core.BoxShadow{
					ui.Shadow(0, 4, 14, -2, ui.Alpha(0x000000, 0.22)),
				},
			}
		},
		Children: []core.Node{panelCapsules(cx, state)},
	}
}

// panelCardSurface and panelCapsuleRailSurface approximate the macOS two
// panels' dark frosted-glass lift over the opaque NSGo surface; light keeps
// the white card and a faintly tinted rail.
func panelCardSurface(p ui.Palette, dark bool) core.Color {
	if dark {
		return panelDarkGlassSurface(p, 0.15)
	}
	return p.Surface
}

func panelCapsuleRailSurface(p ui.Palette, dark bool) core.Color {
	if dark {
		return panelDarkGlassSurface(p, 0.22)
	}
	return ui.Mix(p.Surface, p.Text, 0.045)
}

const (
	panelDarkGlassTintHex = 0x5A7BA6
	panelDarkGlassTintMix = 0.06
)

func panelDarkGlassSurface(p ui.Palette, lift float32) core.Color {
	lifted := ui.Mix(p.Surface, p.Text, lift)
	return ui.Mix(lifted, core.RGB(panelDarkGlassTintHex), panelDarkGlassTintMix)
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
				dot:      func() core.Color { return colors.Faint() },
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
		Style: core.Style{Position: core.Relative, FlexGrow: 1, MinWidth: core.Pt(0), Height: core.Pt(26)},
		Children: []core.Node{
			ui.Input{
				Value:       func() string { return state.query.Get() },
				OnChange:    searchChange(state),
				Placeholder: i18n.T(i18n.PanelSearchPlaceholder),
				TestID:      "history-search",
				AutoFocus:   true,
				Ref:         state.searchRef,
				OnSubmit:    func(string) { state.activateSelection() },
				Style: core.Style{
					Height:      core.Pt(26),
					Padding:     core.Edges{Left: 0, Right: 26},
					FontSize:    14,
					Background:  transparent,
					BorderColor: transparent,
					Hover:       &core.Style{BorderColor: transparent},
				},
			},
			core.Show{
				When: func() bool { return state.query.Get() != "" },
				Then: func(*core.Scope) core.Node {
					return core.View{
						Style: core.Style{Position: core.Absolute, Right: core.Pt(0), Top: core.Pt(1)},
						Children: []core.Node{panelIconButton(cx, iconButtonSpec{
							icon:    iconCircleX,
							label:   func() string { return i18n.T(i18n.CommonCancel) },
							testID:  "history-search-clear",
							size:    24,
							tint:    func() core.Color { return colors.Muted() },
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
			tint:     func() core.Color { return filterIconColor(colors, filterActive()) },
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
	headerChildren = append(headerChildren, tools...)
	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Padding:    core.Edges{Left: 13, Right: 10, Top: 9, Bottom: 4},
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

func filterIconColor(colors ui.Colors, active bool) core.Color {
	if active {
		return colors.Accent()
	}
	return colors.Muted()
}

func pinLabel(pinned bool) string {
	if pinned {
		return i18n.T(i18n.PanelUnpinWindow)
	}
	return i18n.T(i18n.PanelPinWindow)
}
