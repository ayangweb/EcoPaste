package desktopui

import (
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// singleClickDelay is the double-click window a single click waits through
// only when both click actions are enabled, so a second click can cancel it
// and run the double-click action instead. The panel settings choose one click
// action at a time, so single-click modes run without waiting.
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
	rootRef          *core.Ref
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
	shortcuts          *core.Signal[presentation.PanelShortcuts]
	hoveredID          *core.Signal[string]
	keyScope           *core.Scope
	shortcutRemovers   []func()
	searchDeleteScope  *core.Scope
	searchDelete       []func()
	pendingClick       *pendingClickAction
	groupPromptAnchor  core.Ref
	panelFade          *core.AnimatedValue
	panelFadeStyle     *core.AnimatedStyle
	fadePending        bool
	// The capsule lives in its own native window on Windows, so its fade is a
	// second AnimatedValue owned by the capsule scope's tree and created once
	// when that window first renders.
	capsuleFadeScope *core.Scope
	capsuleFade      *core.AnimatedValue
	capsuleFadeStyle *core.AnimatedStyle
}

func newPanelState(cx *core.Scope, model Model) *panelState {
	pinned := model.Pinned
	if pinned == nil {
		pinned = core.NewSignal(cx, false)
	}
	fade := core.NewAnimatedValue(cx, 0)
	previewOpen := core.NewSignal(cx, false)
	history := newHistoryState(cx, model.History, model.PanelVisible)
	history.previewOpen = previewOpen
	state := &panelState{
		historyState:      history,
		scope:             cx,
		model:             model,
		groupPromptAnchor: core.Ref{},
		panelFade:         fade,
		panelFadeStyle:    &core.AnimatedStyle{Opacity: fade},
		previewOpen:       previewOpen,
		filterMenuOpen:    core.NewSignal(cx, false),
		shortcutHelpOpen:  core.NewSignal(cx, false),
		pinned:            pinned,
		searchRef:         new(core.Ref),
		rootRef:           new(core.Ref),
		listAreaRef:       new(core.Ref),
		previewRef:        new(core.Ref),
		previewImage:      core.NewSignal(cx, previewImageDimensions{}),
		previewViewport:   core.NewSignal(cx, core.Size{}),
		previewAnchorOff:  core.NewSignal(cx, false),
		previewPlacement:  core.NewSignal(cx, core.PlaceRight),
		previewArrowY:     core.NewSignal(cx, float64(previewCardMinHeight)/2),
		display:           core.NewSignal(cx, panelDisplay(model)),
		shortcuts:         core.NewSignal(cx, panelShortcuts(model)),
		hoveredID:         core.NewSignal(cx, ""),
	}
	history.restoreFocus = state.restoreSearchFocus
	history.closePreview = state.closePreview
	history.queryChanged = state.syncSearchDeleteShortcuts
	history.refreshDisplay = state.refreshDisplay
	return state
}

// panelShortcuts reads the panel's current shortcut configuration from the
// history model, falling back to defaults when the model does not provide it.
func panelShortcuts(model Model) presentation.PanelShortcuts {
	if model.History != nil {
		if got := model.History.PanelOptions().Shortcuts; !got.IsZero() {
			return got
		}
	}
	return presentation.DefaultPanelShortcuts()
}

func (s *panelState) deleteSelectedItem() {
	if s.shortcutBlocked() || s.model.ReadOnly {
		return
	}
	if row, ok := s.selectedRow(); !s.multi.Active() && (!ok || !row.CanDelete) {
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

// refreshDisplay keeps row density, note reveal and shortcuts in step with
// the settings that were applied while the panel was hidden.
func (s *panelState) refreshDisplay() {
	next := panelDisplay(s.model)
	if s.display.Get() != next {
		s.display.Set(next)
	}
	nextShortcuts := panelShortcuts(s.model)
	if s.shortcuts.Get() != nextShortcuts {
		s.shortcuts.Set(nextShortcuts)
		s.rebindShortcuts()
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
	index, found := s.rowPosition(id)
	s.selectRow(id)
	if s.searchRef != nil {
		s.searchRef.Blur()
	}
	if found {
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
		// The click action settings never enable single and double click
		// together, so waiting for a second click only adds latency unless a
		// double-click action could still replace this one.
		if behavior.DoubleClick {
			s.scheduleClickAction(id, behavior.Paste)
			return
		}
		s.cancelPendingClick()
		s.runClickAction(id, behavior.Paste)
	default:
		s.cancelPendingClick()
	}
}

// middleClickRow pastes a row as plain text when middle-click support is
// enabled. Multi-selection keeps its existing middle-click behaviour.
func (s *panelState) middleClickRow(id string) {
	if id == "" || s.model.ReadOnly || s.model.History == nil || s.multi.Active() ||
		!s.model.History.PanelOptions().Behavior.MiddleClick {
		return
	}
	index, found := s.rowPosition(id)
	s.cancelPendingClick()
	s.selectRow(id)
	if s.searchRef != nil {
		s.searchRef.Blur()
	}
	if found {
		s.revealIndex(index)
	}
	s.pastePlainID(id)
}

// pendingClickAction is the single-click action waiting to see whether a
// second click replaces it. Arm it on the panel scope so its timer runs on the
// app clock (virtual in tests) and is stopped automatically when the panel
// closes.
type pendingClickAction struct {
	id    string
	paste bool
	stop  func() bool
}

func (s *panelState) scheduleClickAction(id string, paste bool) {
	s.cancelPendingClick()
	pending := &pendingClickAction{id: id, paste: paste}
	s.scope.Run(func() {
		pending.stop = s.scope.AfterFunc(singleClickDelay, func() {
			if s.pendingClick != pending {
				return
			}
			s.cancelPendingClick()
			s.runClickAction(pending.id, pending.paste)
		})
	})
	s.pendingClick = pending
}

func (s *panelState) cancelPendingClick() {
	if s.pendingClick != nil {
		if s.pendingClick.stop != nil {
			s.pendingClick.stop()
		}
		s.pendingClick = nil
	}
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
	if s.multi.Active() {
		if index, ok := s.rowPosition(s.selectedID.Get()); ok {
			s.selectMultipleFocus(index, false, false, true)
		}
		return
	}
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
	if s.preview.Get().Kind == "" {
		s.loadPreview(s.selectedID.Get())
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
	s.endSelection()
	s.pendingDelete = presentation.BatchRequest{}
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
// prepareShow parks both windows at zero opacity so a platform that keeps the
// last composed frame while hidden can clear it before showing the panel.
// fadeOut fades both windows down to zero opacity and reports when the fade
// ends, so the host can keep the windows visible while they fade out and hide
// them once it finishes.
func ClipboardPanelWindows(model Model) (main, capsule func(*core.Scope) core.Node, blankListDrag func(x, y float64) bool, prepareShow func(), fadeOut func(done func(finished bool))) {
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
	prepareShow = func() {
		if state != nil {
			state.resetPanelFade()
		}
	}
	fadeOut = func(done func(finished bool)) {
		if state == nil {
			if done != nil {
				done(true)
			}
			return
		}
		state.startPanelFadeOut(done)
	}
	return main, capsule, blankListDrag, prepareShow, fadeOut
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
	language := i18n.Current()
	cx.Effect(func() {
		next := i18n.Watch(cx)
		if next == language {
			return
		}
		language = next
		state.resetPreview()
	})
	focused := false
	revealed := false
	active := func() bool {
		if model.PanelActive != nil {
			// A non-activating platform panel reports keyboard ownership
			// itself; the OS lifecycle may stay Active after it lost the
			// foreground for real, so it cannot be the source of truth.
			return model.PanelActive.Get()
		}
		return cx.Env().Lifecycle() == core.LifecycleActive
	}
	// The opening reset and fade belong to the window being revealed. A pinned
	// panel that loses and regains keyboard ownership stays visible the whole
	// time, so treating that focus change as a reveal replays the opacity
	// animation and reloads the list for no reason.
	cx.Effect(func() {
		visible := false
		if model.PanelVisible != nil {
			visible = model.PanelVisible.Get()
		} else {
			visible = active()
		}
		if visible {
			if revealed {
				return
			}
			revealed = true
			state.refreshDisplay()
			state.openPanel()
			state.requestPanelFadeIn(cx)
			return
		}
		if revealed {
			revealed = false
			state.fadePending = false
			// Transient state belongs to a visible session, so it clears when the
			// panel hides rather than when a pinned panel merely loses focus.
			state.closeTransient()
		}
	})
	cx.Effect(func() {
		if active() {
			if focused {
				return
			}
			focused = true
			if state.searchRef != nil {
				state.searchRef.Focus()
			}
			return
		}
		if !focused {
			return
		}
		focused = false
		// A pinned panel that loses keyboard ownership stays visible, so like the
		// macOS panel it keeps selection and overlays until it hides.
		if model.PanelActive != nil || cx.Env().Lifecycle() == core.LifecycleInactive {
			if !state.pinned.Get() {
				state.fadePending = false
				if model.OnFocusLost != nil {
					model.OnFocusLost()
				}
			}
		}
	})
	// A cold open waits for the first history page before fading in; see
	// requestPanelFadeIn. Runs the deferred fade once that page lands.
	cx.Effect(func() {
		state.settlePendingPanelFade(cx)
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
	// Each panel window is a transparent surface sized exactly to its rounded
	// card, and Windows draws no system shadow around a transparent panel.
	// NSGo clips view box shadows to the window rectangle, so an outer shadow
	// on the card would only show through the corner gaps between the rounded
	// card and the rectangular window bounds as dark right-angle wedges. The
	// card keeps its rounded fill and border without a clipped outer shadow.
	surfaceStyle := ui.Themed(cx, func() core.Style {
		return core.Style{
			Background:  panelCardSurface(colors.Now(), cx.Dark()),
			BorderColor: colors.Border(),
		}
	})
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
		Desktop:   core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		StyleFunc: surfaceStyle,
		Children:  []core.Node{card},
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
		Ref:    state.rootRef,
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
	fadeStyle := state.capsuleFadeStyleFor(cx)
	// The capsule window is the same size-to-content transparent panel as the
	// main card; it draws no outer shadow for the same clipped-corner reason.
	railStyle := ui.Themed(cx, func() core.Style {
		p := colors.Now()
		return core.Style{
			Background:  panelCapsuleRailSurface(p, cx.Dark()),
			BorderColor: p.Border,
		}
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
		StyleFunc: railStyle,
		Children:  []core.Node{panelCapsules(cx, state)},
	}
}
