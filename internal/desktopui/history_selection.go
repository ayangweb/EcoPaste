package desktopui

import (
	"context"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"log/slog"
)

// syncSelection keeps the selected row across refreshes, selects the first row
// after filters change or the panel resets, and replaces a deleted row with
// its neighbor like the macOS table.
func (s *historyState) syncSelection(prevID string, prevIndex int, selectFirst bool) {
	rows := s.rows.Get()
	s.pruneRowRefs(rows)
	if s.multi.Active() && !selectFirst && len(rows) > 0 {
		if _, ok := s.rowPosition(s.selectedID.Get()); !ok {
			index := s.selectionIndex(rows, "", prevIndex, false)
			s.selectedID.Set(rows[index].ID)
		}
		s.pruneSelection(rows)
		return
	}
	if s.multi.Active() {
		s.endSelection()
	}
	index := s.selectionIndex(rows, prevID, prevIndex, selectFirst)
	if index < 0 {
		if s.selectedID.Get() != "" || len(s.selected.Keys()) > 0 {
			s.clearSelection()
		}
		return
	}
	if selectFirst && s.listRef != nil {
		s.listRef.ScrollToIndex(0, false)
	}
	id := rows[index].ID
	if s.selectedID.Get() == id {
		return
	}
	s.selected.Set(id)
	s.loadPreview(id)
}

// pruneSelection drops checked rows that vanished from a fully loaded result
// set, matching the macOS panel; partial result sets keep off-page selection.
func (s *historyState) pruneSelection(rows []presentation.HistoryRow) {
	if !s.multi.Active() || s.loading.Get() || int64(len(rows)) != s.total.Get() {
		return
	}
	keep := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		keep[row.ID] = struct{}{}
	}
	if s.multi.Retain(keep) {
		s.selectionChanged()
	}
}

func (s *historyState) selectItem(id string) {
	s.loadPreview(id)
}

func (s *historyState) previewVisible() bool {
	return s.previewOpen != nil && s.previewOpen.Get()
}

func (s *historyState) previewFailure(id string) error {
	if s.previewError == nil || s.previewErrorID != id {
		return nil
	}
	return s.previewError
}

func (s *historyState) loadPreview(id string) {
	if s.model == nil || id == "" || s.multi.Active() {
		return
	}
	s.selectedID.Set(id)
	s.previewError = nil
	s.previewErrorID = id
	s.previewDirty = false
	s.cancelPreviewRequest()
	seq := s.previewSeq.Load()
	ctx, cancel := context.WithCancel(s.ctx)
	s.previewCancel = cancel
	go func() {
		defer cancel()
		preview, err := s.model.Preview(ctx, id)
		s.scope.Post(func() {
			if s.previewSeq.Load() != seq || s.ctx.Err() != nil {
				return
			}
			s.previewCancel = nil
			if err != nil {
				slog.Error("load desktop preview", "module", "desktopui.history", "error", err)
				s.preview.Set(presentation.HistoryPreview{})
				s.previewError = err
				s.previewErrorID = id
				if s.previewVisible() {
					if s.closePreview != nil {
						s.closePreview()
					} else {
						s.previewOpen.Set(false)
					}
					s.failNotice(i18n.NoticePreviewFailed, err)
				}
				return
			}
			s.previewError = nil
			s.previewErrorID = ""
			s.preview.Set(preview)
		})
	}()
}

func (s *historyState) clearSelection() {
	s.selectedID.Set("")
	s.selected.Clear()
	s.preview.Set(presentation.HistoryPreview{})
	s.previewDirty = false
	s.cancelPreviewRequest()
	s.closeNoteEditor()
	s.closeEditEditor()
}

func (s *historyState) openNoteEditorFor(id string) {
	if id == "" {
		return
	}
	s.selectRow(id)
	s.openNoteEditor()
}

func (s *historyState) rowPosition(id string) (int, bool) {
	if id == "" || s.rowIndex == nil {
		return 0, false
	}
	rows := s.rows.Get()
	index, ok := s.rowIndex[id]
	if !ok || index < 0 || index >= len(rows) {
		return 0, false
	}
	return index, true
}

func (s *historyState) selectionIndex(rows []presentation.HistoryRow, currentID string, previousIndex int, selectFirst bool) int {
	if len(rows) == 0 {
		return -1
	}
	if selectFirst {
		return 0
	}
	if currentID != "" {
		if index, ok := s.rowIndex[currentID]; ok && index >= 0 && index < len(rows) {
			return index
		}
	}
	if previousIndex < 0 {
		return 0
	}
	if previousIndex >= len(rows) {
		return len(rows) - 1
	}
	return previousIndex
}

func (s *historyState) selectedRow() (presentation.HistoryRow, bool) {
	index, ok := s.rowPosition(s.selectedID.Get())
	if !ok {
		return presentation.HistoryRow{}, false
	}
	return s.rows.Get()[index], true
}
