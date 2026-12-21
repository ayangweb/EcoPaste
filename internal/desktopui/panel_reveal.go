package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

// revealSlack tolerates pixel rounding when deciding whether a row already
// sits fully inside the list viewport.
const revealSlack core.Points = 0.5

// rowRefEntry marks mounted row refs during pruning so a rows update does not
// allocate a keep-set proportional to the loaded history.
type rowRefEntry struct {
	ref  *core.Ref
	keep bool
}

// rowRef returns the stable ref attached to a row's pressable surface so the
// panel can read where the row currently sits in the list viewport.
func (s *historyState) rowRef(id string) *core.Ref {
	if s.rowRefs == nil {
		s.rowRefs = make(map[string]rowRefEntry)
	}
	entry, ok := s.rowRefs[id]
	if !ok || entry.ref == nil {
		entry.ref = new(core.Ref)
		s.rowRefs[id] = entry
	}
	return entry.ref
}

// pruneRowRefs drops refs of rows that left the list.
func (s *historyState) pruneRowRefs(rows []presentation.HistoryRow) {
	if len(s.rowRefs) == 0 {
		return
	}
	for _, row := range rows {
		if entry, ok := s.rowRefs[row.ID]; ok && !entry.keep {
			entry.keep = true
			s.rowRefs[row.ID] = entry
		}
	}
	for id, entry := range s.rowRefs {
		if !entry.keep {
			delete(s.rowRefs, id)
			continue
		}
		entry.keep = false
		s.rowRefs[id] = entry
	}
}

// revealIndex scrolls the list just enough to make row index fully visible,
// matching macOS NSTableView scrollRowToVisible: a row already in view keeps
// the current scroll position, while a row below the viewport lands at its
// bottom and a row above it lands at its top.
func (s *historyState) revealIndex(index int) {
	if s.listRef == nil {
		return
	}
	rows := s.rows.Get()
	if index < 0 || index >= len(rows) {
		return
	}
	viewport, ok := s.listRef.Bounds()
	if !ok || viewport.Size.Height <= 0 {
		return
	}
	card, mounted := s.rowCardBounds(rows[index].ID)
	if mounted {
		top, bottom := card.Origin.Y, card.Origin.Y+card.Size.Height
		viewTop, viewBottom := viewport.Origin.Y, viewport.Origin.Y+viewport.Size.Height
		if top >= viewTop-revealSlack && bottom <= viewBottom+revealSlack {
			return
		}
		if top < viewTop {
			s.listRef.ScrollToIndexAt(index, 0, 0, false)
			return
		}
		s.listRef.ScrollToIndexAt(index, 1, 0, false)
		return
	}
	// The row is outside the rendered window, so it lies either above or
	// below the viewport. Compare it with the row the viewport starts in.
	above := false
	if position, ok := s.listRef.ListPosition(); ok {
		above = index < position.Index
	}
	if above {
		s.listRef.ScrollToIndexAt(index, 0, 0, false)
		return
	}
	s.listRef.ScrollToIndexAt(index, 1, 0, false)
}

// rowCardBounds returns the bounds of the list cell holding a row. The row
// ref measures the content inside the card's vertical padding, while the list
// aligns and reveals whole cells, so the cell is rebuilt around it.
func (s *historyState) rowCardBounds(id string) (core.Bounds, bool) {
	entry, ok := s.rowRefs[id]
	if !ok || entry.ref == nil {
		return core.Bounds{}, false
	}
	content, ok := entry.ref.Bounds()
	if !ok {
		return core.Bounds{}, false
	}
	return core.Bounds{
		Origin: core.Point{X: content.Origin.X, Y: content.Origin.Y - historyRowVerticalPadding},
		Size: core.Size{
			Width:  content.Size.Width,
			Height: max(content.Size.Height+2*historyRowVerticalPadding, historyRowMinHeight),
		},
	}, true
}
