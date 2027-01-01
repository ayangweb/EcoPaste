package desktopui

import "github.com/nsgo-dev/nsgo/core"

func (s *panelState) searchSelectionChanged(selection core.TextRange) {
	if s.searchSelection == selection {
		return
	}
	s.searchSelection = selection
	s.rebindShortcuts()
}

func (s *panelState) searchCompositionChanged(composition core.Composition) {
	if s.searchComposing == composition.Composing {
		return
	}
	s.searchComposing = composition.Composing
	s.rebindShortcuts()
}
