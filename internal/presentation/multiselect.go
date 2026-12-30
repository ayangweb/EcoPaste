package presentation

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"slices"
)

// SelectionItem is enough to act on a row whose page hasn't loaded yet.
type SelectionItem struct {
	ID, Kind, GroupID           string
	Favorite, Pinned, CanDelete bool
}

func (r HistoryRow) SelectionItem() SelectionItem {
	return SelectionItem{ID: r.ID, Kind: r.Kind, GroupID: r.GroupID, Favorite: r.Favorite, Pinned: r.Pinned, CanDelete: r.CanDelete}
}

// MultiSelection keeps click order separate from list order and keyboard
// focus. A non-nil index denotes selection mode, including zero checked rows.
type MultiSelection struct {
	items     []SelectionItem
	positions map[string]int
	anchor    string
}

func (s *MultiSelection) Active() bool           { return s.positions != nil }
func (s *MultiSelection) Len() int               { return len(s.items) }
func (s *MultiSelection) Position(id string) int { return s.positions[id] }
func (s *MultiSelection) Reset()                 { *s = MultiSelection{} }
func (s *MultiSelection) Start(anchor string) {
	*s = MultiSelection{positions: make(map[string]int), anchor: anchor}
}
func (s *MultiSelection) add(item SelectionItem) {
	if item.ID == "" || s.Position(item.ID) > 0 {
		return
	}
	s.items = append(s.items, item)
	s.positions[item.ID] = len(s.items)
}
func (s *MultiSelection) All(items []SelectionItem, anchor string) {
	s.Start(anchor)
	for _, item := range items {
		s.add(item)
	}
}
func (s *MultiSelection) Reverse() {
	slices.Reverse(s.items)
	for i, item := range s.items {
		s.positions[item.ID] = i + 1
	}
}

// Retain drops selected rows that are no longer in a fully loaded result set,
// keeping click order and renumbering the remaining rows. It reports whether
// anything changed.
func (s *MultiSelection) Retain(keep map[string]struct{}) bool {
	if !s.Active() {
		return false
	}
	changed := false
	kept := s.items[:0]
	for _, item := range s.items {
		if _, ok := keep[item.ID]; ok {
			kept = append(kept, item)
			continue
		}
		changed = true
	}
	if !changed {
		return false
	}
	s.items = kept
	s.positions = make(map[string]int, len(kept))
	for i, item := range kept {
		s.positions[item.ID] = i + 1
	}
	if _, ok := keep[s.anchor]; !ok {
		s.anchor = ""
	}
	return true
}

// Shift replaces the previous range so moving back towards a fixed anchor
// shrinks it. Mod+Shift adds a range. An explicit mode starts empty.
func (s *MultiSelection) Click(rows []HistoryRow, focus string, index int, extend, additive bool) {
	if index < 0 || index >= len(rows) {
		return
	}
	target := rows[index].SelectionItem()
	if !s.Active() {
		s.Start(focus)
		if additive && focus != target.ID {
			for _, row := range rows {
				if row.ID == focus {
					s.add(row.SelectionItem())
					break
				}
			}
		}
	}
	if extend {
		start := slices.IndexFunc(rows, func(row HistoryRow) bool { return row.ID == s.anchor })
		if start < 0 {
			start = index
			s.anchor = target.ID
		}
		if !additive {
			s.Start(s.anchor)
		}
		step := 1
		if start > index {
			step = -1
		}
		for i := start; ; i += step {
			s.add(rows[i].SelectionItem())
			if i == index {
				break
			}
		}
		return
	}
	s.anchor = target.ID
	pos := s.Position(target.ID)
	if pos == 0 {
		s.add(target)
		return
	}
	delete(s.positions, target.ID)
	s.items = slices.Delete(s.items, pos-1, pos)
	for i := pos - 1; i < len(s.items); i++ {
		s.positions[s.items[i].ID] = i + 1
	}
}

// BatchRequest freezes the target IDs before confirmation or async dispatch.
type SelectionResult struct {
	Token uint64
	Items []SelectionItem
}
type BatchRequest struct {
	Token     uint64
	IDs       []string
	Action    BatchAction
	GroupID   string
	Reverse   bool
	Protected int
}

type BatchAction uint8

const (
	BatchCopy BatchAction = iota + 1
	BatchPaste
	BatchFavorite
	BatchUnfavorite
	BatchPin
	BatchUnpin
	BatchMove
	BatchDelete
)

func (s *MultiSelection) Request(action BatchAction, groupID string) BatchRequest {
	return s.request(action, groupID, false)
}

// RequestReverse freezes the same target set as Request and asks transfers to
// use the opposite click order without mutating the visible numbering.
func (s *MultiSelection) RequestReverse(action BatchAction, groupID string) BatchRequest {
	return s.request(action, groupID, true)
}

func (s *MultiSelection) request(action BatchAction, groupID string, reverse bool) BatchRequest {
	req := BatchRequest{Action: action, GroupID: groupID, Reverse: reverse, IDs: make([]string, 0, len(s.items))}
	for _, item := range s.items {
		if action == BatchDelete && !item.CanDelete {
			req.Protected++
			continue
		}
		req.IDs = append(req.IDs, item.ID)
	}
	return req
}

// TransferIDs returns the target IDs in write order, reversed when the request
// asks for reverse-order copy or paste.
func (r BatchRequest) TransferIDs() []string {
	if !r.Reverse || (r.Action != BatchCopy && r.Action != BatchPaste) || len(r.IDs) < 2 {
		return r.IDs
	}
	ids := slices.Clone(r.IDs)
	slices.Reverse(ids)
	return ids
}

type BatchOptions struct {
	Favorite, Pin BatchAction
	GroupID       string
	Deletable     int
	Text, Files   bool
}

func (s *MultiSelection) Options() BatchOptions {
	out := BatchOptions{Favorite: BatchUnfavorite, Pin: BatchUnpin}
	for i, item := range s.items {
		if !item.Favorite {
			out.Favorite = BatchFavorite
		}
		if !item.Pinned {
			out.Pin = BatchPin
		}
		if i == 0 {
			out.GroupID = item.GroupID
			out.Text = item.Kind == "text"
			out.Files = item.Kind == "files" || item.Kind == "image"
		} else {
			if item.GroupID != out.GroupID {
				out.GroupID = "\x00"
			}
			out.Text = out.Text && item.Kind == "text"
			out.Files = out.Files && (item.Kind == "files" || item.Kind == "image")
		}
		if item.CanDelete {
			out.Deletable++
		}
	}
	return out
}

// SelectionBadgeFontSize keeps click-order numbers inside the fixed 18pt
// circle when a large result set is selected.
func SelectionBadgeFontSize(position int) float64 {
	switch {
	case position >= 10000:
		return 6.5
	case position >= 1000:
		return 7.5
	case position >= 100:
		return 9
	default:
		return 11.5
	}
}
func (o BatchOptions) TransferLabels() (i18n.Key, i18n.Key) {
	if o.Text {
		return i18n.BatchCopyText, i18n.BatchPasteText
	}
	return i18n.BatchCopyFiles, i18n.BatchPasteFiles
}
func (r BatchRequest) DeletePrompt() (string, string) {
	detail := i18n.T(i18n.DeleteItemDetail)
	if r.Protected > 0 {
		detail = i18n.Tf(i18n.BatchProtected, r.Protected)
	}
	return i18n.Tf(i18n.BatchDeleteTitle, len(r.IDs)), detail
}
func (a BatchAction) Failure() i18n.Key {
	switch a {
	case BatchCopy:
		return i18n.NoticeCopyFailed
	case BatchPaste:
		return i18n.NoticePasteFailed
	case BatchFavorite, BatchUnfavorite:
		return i18n.NoticeFavoriteFailed
	case BatchPin, BatchUnpin:
		return i18n.NoticePinFailed
	case BatchMove:
		return i18n.NoticeGroupMoveFailed
	default:
		return i18n.NoticeDeleteFailed
	}
}
