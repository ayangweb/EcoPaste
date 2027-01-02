//go:build darwin

package macos

import "github.com/ayangweb/EcoPaste/internal/presentation"

func (p *Panel) stepCollection(direction int) {
	group, favorite := presentation.AdjacentCollection(p.groups, p.groupID, p.favoriteOnly, direction)
	p.selectCollection(group, favorite)
}

// Keep mouse and keyboard selection on one path so search and content filters
// stay intact and the selected capsule is revealed before the model reloads.
func (p *Panel) selectCollection(group string, favorite bool) {
	if p.groupID != group || p.favoriteOnly != (group == "" && favorite) {
		p.markSelectionFirst()
	}
	p.groupID, p.favoriteOnly = group, group == "" && favorite
	if p.nav != nil {
		p.nav.applySelection(p.groupID, p.favoriteOnly)
	}
	p.updateEmptyState()
	if group != "" {
		p.cx.Emit("group", group)
		return
	}
	p.cx.Emit("favorite", favorite)
}
