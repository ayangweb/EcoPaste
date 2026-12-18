package desktopui

import (
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
)

// handlePreviewSelection records the preview body's selection reported by the
// selectable text area. An empty selection clears it, matching the platform's
// selection area reporting.
func (s *panelState) handlePreviewSelection(selection core.TextSelection) {
	if selection.Text == "" {
		s.clearPreviewSelection()
		return
	}
	s.previewSelection = selection.Text
	s.previewSelectionID = s.selectedID.Get()
}

func (s *panelState) clearPreviewSelection() {
	s.previewSelection = ""
	s.previewSelectionID = ""
}

// closePreview dismisses the preview overlay, drops its selection, and hands
// focus back to the search field so the panel keeps its keyboard contract
// after the focused preview card unmounts, as macOS does when its popover
// closes.
func (s *panelState) closePreview() {
	wasOpen := s.previewOpen.Get()
	s.clearPreviewSelection()
	s.previewAnchorOff.Set(false)
	s.previewOpen.Set(false)
	if !wasOpen || s.scope == nil || s.scope.Env().Lifecycle() != core.LifecycleActive || s.searchRef == nil {
		return
	}
	// The search field is always mounted in the panel, so restoring its
	// focus here avoids a focusless gap between the preview unmounting and a
	// deferred focus callback running.
	s.searchRef.Focus()
}

// copyPreviewSelection copies only the text selected in the visible preview
// and keeps the preview open, mirroring macOS Command-C on a preview
// selection. It returns false when there is no live selection to copy.
func (s *panelState) copyPreviewSelection() bool {
	if !s.previewOpen.Get() || s.previewSelection == "" || s.previewSelectionID != s.selectedID.Get() {
		return false
	}
	s.copyText(s.previewSelection)
	return true
}

// previewSelectableText wraps preview body text in a selectable area so the
// user can select fragments with the mouse or keyboard and OnTextSelection
// reports them for the copy shortcut.
func previewSelectableText(state *panelState, text core.Text) core.Node {
	return core.View{
		TestID:          "history-preview-text-area",
		Selectable:      true,
		OnTextSelection: state.handlePreviewSelection,
		Style:           core.Style{MinWidth: core.Pt(0)},
		Children:        []core.Node{text},
	}
}

// copyText writes a plain-text fragment through the guarded pasteboard writer
// so selected preview text is not recorded as new clipboard history.
func (s *historyState) copyText(text string) {
	if s.model == nil || text == "" {
		return
	}
	ctx := s.ctx
	go func() {
		err := s.model.CopyText(ctx, text)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("copy desktop preview selection", "module", "desktopui.history", "error", err)
				s.failNotice(i18n.NoticeCopyFailed, err)
				return
			}
			s.notices.success(panelNoticeID, i18n.T(i18n.NoticeCopied))
		})
	}()
}
