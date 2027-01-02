package desktopui

import "github.com/ayangweb/EcoPaste/internal/presentation"

func (s *panelState) moveCollection(direction int) {
	groupID, favorite := presentation.AdjacentCollection(s.groups.Get(), s.groupID.Get(), s.favoriteOnly.Get(), direction)
	s.setCollection(groupID, favorite)
}
