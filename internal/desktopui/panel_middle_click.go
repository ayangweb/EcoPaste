package desktopui

import "github.com/ayangweb/EcoPaste/internal/settings"

// middleClickRow selects the clicked row before using the same copy or paste
// path as the panel's other entry actions. Multi-selection stays unchanged.
func (s *panelState) middleClickRow(id string) {
	if id == "" || s.model.ReadOnly || s.model.History == nil || s.multi.Active() {
		return
	}
	action := s.model.History.PanelOptions().Behavior.MiddleClickAction
	switch action {
	case settings.MiddleClickCopy, settings.MiddleClickPaste, settings.MiddleClickPastePlain:
	default:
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
	switch action {
	case settings.MiddleClickCopy:
		s.copyID(id, false)
	case settings.MiddleClickPaste:
		s.pasteID(id)
	case settings.MiddleClickPastePlain:
		s.pastePlainID(id)
	}
}
