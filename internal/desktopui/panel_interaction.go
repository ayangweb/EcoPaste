package desktopui

import (
	"slices"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// A non-modal popup owns the keyboard until it closes or its scope is
// disposed. Nested popups release only their own claim. Native modals already
// suspend the underlying bindings through NSGo's modal owner rules.
type panelKeyInteraction struct {
	panel  *panelState
	toggle shortcut.Action
	active bool
}

func (s *panelState) panelKeysActive() bool {
	return s.engaged() && (s.model.PanelVisible == nil || s.model.PanelVisible.Get())
}

// restoreSearchFocus returns keyboard ownership to the search field after a
// focused overlay unmounts, matching the macOS panel returning first responder
// to its search field. Hidden panels never take focus from the foreground app.
func (s *panelState) restoreSearchFocus() {
	if s.scope == nil || !s.panelKeysActive() || s.searchRef == nil {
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
	s.closeEditEditor()
	s.closeMoveGroupPicker()
	s.notices.dismiss(panelNoticeID)
	s.resetKeyInteractions()
}

func (s *panelState) newKeyInteraction(cx *core.Scope, toggle shortcut.Action) *panelKeyInteraction {
	interaction := &panelKeyInteraction{panel: s, toggle: toggle}
	cx.Cleanup(func() { interaction.set(false) })
	return interaction
}

func (i *panelKeyInteraction) set(open bool) {
	if i.active == open {
		return
	}
	i.active = open
	if open {
		i.panel.keyInteractions = append(i.panel.keyInteractions, i)
	} else {
		i.panel.keyInteractions = slices.DeleteFunc(i.panel.keyInteractions, func(other *panelKeyInteraction) bool { return other == i })
	}
	i.panel.rebindShortcuts()
}

func (s *panelState) topKeyInteraction() *panelKeyInteraction {
	if len(s.keyInteractions) == 0 {
		return nil
	}
	return s.keyInteractions[len(s.keyInteractions)-1]
}

// popupKeys is the shared lifecycle adapter for menus and popovers. Explicit
// menu actions and buttons do not pass through the panel keyboard gate.
func (s *panelState) popupKeys(cx *core.Scope, toggle shortcut.Action, change func(bool, base.Reason), controlled ...func() bool) func(bool, base.Reason) {
	interaction := s.newKeyInteraction(cx, toggle)
	if len(controlled) > 0 {
		cx.Effect(func() { interaction.set(controlled[0]()) })
	}
	return func(open bool, reason base.Reason) {
		interaction.set(open)
		if change != nil {
			change(open, reason)
		}
	}
}

func (s *panelState) holdComponentKeys(cx *core.Scope) {
	s.newKeyInteraction(cx, "").set(true)
}

func (s *panelState) resetKeyInteractions() {
	for _, interaction := range s.keyInteractions {
		interaction.active = false
	}
	s.keyInteractions = nil
	s.rebindShortcuts()
}
