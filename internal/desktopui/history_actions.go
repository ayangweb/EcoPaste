package desktopui

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func (s *historyState) openItem(id string) {
	if s.model == nil || id == "" {
		return
	}
	s.runItemAction(id, i18n.NoticeOpenFailed, s.model.Open)
}

func (s *historyState) revealItem(id string) {
	if s.model == nil || id == "" {
		return
	}
	s.runItemAction(id, i18n.NoticeRevealFailedWindows, s.model.Reveal)
}

func (s *historyState) saveImage(id string) {
	if s.model == nil || id == "" {
		return
	}
	s.runItemAction(id, i18n.NoticeImageSaveFailed, s.model.SaveImage)
}

func (s *historyState) runItemAction(id string, failure i18n.Key, run func(context.Context, string) error) {
	ctx := s.ctx
	go func() {
		err := run(ctx, id)
		s.scope.Post(func() {
			if ctx.Err() != nil || err == nil {
				return
			}
			slog.Error("run desktop history action", "module", "desktopui.history", "error", err)
			s.failNotice(failure, err)
		})
	}()
}

func (s *historyState) openNoteEditor() {
	if s.multi.Active() {
		return
	}
	item, ok := s.selectedItem()
	if !ok || s.model == nil {
		return
	}
	s.noteTargetID.Set(item.ID)
	s.noteText.Set(item.Note)
	s.noteOpen.Set(true)
}

func (s *historyState) closeNoteEditor() {
	wasOpen := s.noteOpen.Get()
	s.noteOpen.Set(false)
	s.noteTargetID.Set("")
	s.noteText.Set("")
	if wasOpen {
		s.returnFocus()
	}
}

func (s *historyState) saveNote() {
	id := s.noteTargetID.Get()
	if id == "" || s.model == nil {
		s.closeNoteEditor()
		return
	}
	text := s.noteText.Get()
	s.closeNoteEditor()
	ctx := s.ctx
	go func() {
		err := s.model.SaveNote(ctx, id, text)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("save desktop history note", "module", "desktopui.history", "error", err)
				s.failNotice(i18n.NoticeNoteSaveFailed, err)
				return
			}
			s.notices.success(panelNoticeID, i18n.T(i18n.NoticeNoteSaved))
			s.reload()
		})
	}()
}

// selectRow moves the selection and loads its preview without changing
// whether the preview overlay is open, matching keyboard navigation in a
// list whose preview follows the selection when it is already visible.
func (s *historyState) selectRow(id string) {
	s.endSelection()
	if id == "" {
		return
	}
	s.selected.Set(id)
	s.selectItem(id)
}

func (s *historyState) moveSelection(delta int) {
	rows := s.rows.Get()
	if len(rows) == 0 {
		return
	}
	current := -1
	if index, ok := s.rowPosition(s.selectedID.Get()); ok {
		current = index
	}
	next := presentation.NextRowIndex(current, delta, len(rows))
	if next < 0 {
		return
	}
	s.selectIndex(next)
}

func (s *historyState) selectIndex(index int) {
	rows := s.rows.Get()
	if index < 0 || index >= len(rows) {
		return
	}
	if s.multi.Active() {
		s.focusSelectionRow(rows[index].ID, index)
		return
	}
	s.selectRow(rows[index].ID)
	s.revealIndex(index)
}

// focusSelectionRow moves the keyboard cursor during selection mode without
// touching the checked set.
func (s *historyState) focusSelectionRow(id string, index int) {
	s.multiKeyboardFocus.Set(true)
	if s.selectedID.Get() != id {
		s.selectedID.Set(id)
	}
	s.revealIndex(index)
}

func (s *historyState) jumpSelection(last bool) {
	rows := s.rows.Get()
	if len(rows) == 0 {
		return
	}
	if last {
		s.selectIndex(len(rows) - 1)
		return
	}
	s.selectIndex(0)
}

func (s *historyState) activateSelection() {
	if s.selectedID.Get() != "" {
		s.pasteItem()
	}
}

// firstVisibleRowIndex returns the list position of the first visible row so
// numbered paste offsets count from what the panel shows.
func (s *historyState) firstVisibleRowIndex() int {
	if s.listRef != nil {
		if position, ok := s.listRef.ListPosition(); ok && position.Index >= 0 {
			return position.Index
		}
	}
	return 0
}

// pasteNth pastes the row at offset from the first visible row, matching the
// macOS visible-digit shortcuts rather than the first rows of the whole list.
func (s *historyState) pasteNth(offset int) {
	if s.multi.Active() {
		return
	}
	rows := s.rows.Get()
	index := s.firstVisibleRowIndex() + offset
	if index < 0 || index >= len(rows) {
		return
	}
	s.selectRow(rows[index].ID)
	s.pasteItem()
}

func (s *historyState) selectedItem() (presentation.HistoryItem, bool) {
	id := s.selectedID.Get()
	index, ok := s.rowPosition(id)
	if !ok {
		return presentation.HistoryItem{}, false
	}
	items := s.items.Get()
	if index >= len(items) {
		return presentation.HistoryItem{}, false
	}
	return items[index], true
}

func (s *historyState) requestDelete() {
	if s.multi.Active() {
		s.requestBatch(presentation.BatchDelete, "")
		return
	}
	item, ok := s.selectedItem()
	if !ok || !item.CanDelete {
		return
	}
	s.pendingID.Set(item.ID)
	if item.DeleteConfirm {
		s.deleteOpen.Set(true)
		return
	}
	s.deleteSelected()
}

func (s *historyState) requestDeleteFor(id string) {
	if id == "" {
		return
	}
	s.selectRow(id)
	s.requestDelete()
}

func (s *historyState) deleteSelected() {
	if len(s.pendingDelete.IDs) > 0 {
		req := s.pendingDelete
		s.closeDeleteConfirm()
		s.runBatch(req)
		return
	}
	if s.model == nil {
		return
	}
	id := s.pendingID.Get()
	if id == "" {
		id = s.selectedID.Get()
	}
	if id == "" {
		return
	}
	s.closeDeleteConfirm()
	if s.closePreview != nil {
		s.closePreview()
	}
	ctx := s.ctx
	go func() {
		err := s.model.Delete(ctx, id)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("delete desktop history item", "module", "desktopui.history", "error", err)
				s.failNotice(i18n.NoticeDeleteFailed, err)
				return
			}
			s.reload()
		})
	}()
}

func (s *historyState) clearHistory(all bool) {
	if s.model == nil {
		return
	}
	s.closeClearConfirm()
	ctx := s.ctx
	go func() {
		err := s.model.Clear(ctx, all)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("clear desktop history", "module", "desktopui.history", "error", err)
				s.failNotice(i18n.NoticeHistoryClearFailed, err)
				return
			}
			s.clearSelection()
			s.reload()
		})
	}()
}

func (s *historyState) toggle(favorite bool) {
	if s.multi.Active() {
		opts := s.multi.Options()
		action := opts.Pin
		if favorite {
			action = opts.Favorite
		}
		s.requestBatch(action, "")
		return
	}
	if s.model == nil {
		return
	}
	id := s.selectedID.Get()
	if id == "" {
		return
	}
	ctx := s.ctx
	go func() {
		var err error
		if favorite {
			_, err = s.model.ToggleFavorite(ctx, id)
		} else {
			_, err = s.model.TogglePinned(ctx, id)
		}
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("update desktop history flag", "module", "desktopui.history", "error", err)
				if favorite {
					s.failNotice(i18n.NoticeFavoriteFailed, err)
				} else {
					s.failNotice(i18n.NoticePinFailed, err)
				}
				return
			}
			s.reload()
		})
	}()
}

func (s *historyState) pasteItem() {
	if s.multi.Active() {
		s.requestBatch(presentation.BatchPaste, "")
		return
	}
	s.pasteID(s.selectedID.Get())
}

func (s *historyState) pasteID(id string) {
	s.pasteIDAs(id, false)
}

func (s *historyState) pastePlainID(id string) {
	s.pasteIDAs(id, true)
}

func (s *historyState) pasteIDAs(id string, plain bool) {
	if s.model == nil || id == "" {
		return
	}
	ctx := s.ctx
	paste := s.model.Paste
	if plain {
		paste = s.model.PastePlain
	}
	go func() {
		err := paste(ctx, id)
		s.scope.Post(func() {
			if ctx.Err() != nil || err == nil {
				return
			}
			slog.Error("paste desktop history item", "module", "desktopui.history", "error", err)
			s.failNotice(i18n.NoticePasteFailed, err)
		})
	}()
}

func (s *historyState) copyItem(plain bool) {
	if s.multi.Active() {
		s.requestBatch(presentation.BatchCopy, "")
		return
	}
	s.copyID(s.selectedID.Get(), plain)
}

func (s *historyState) copyID(id string, plain bool) {
	if s.model == nil || id == "" {
		return
	}
	ctx := s.ctx
	go func() {
		err := s.model.Copy(ctx, id, plain)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("copy desktop history item", "module", "desktopui.history", "error", err)
				s.failNotice(i18n.NoticeCopyFailed, err)
				return
			}
			s.notices.success(panelNoticeID, i18n.T(i18n.NoticeCopied))
		})
	}()
}

func labelCount(total int64) string {
	text := i18n.T(i18n.PanelCount)
	if strings.Contains(text, "%d") {
		return strings.Replace(text, "%d", strconv.FormatInt(total, 10), 1)
	}
	if strings.Contains(text, "%s") {
		return strings.Replace(text, "%s", strconv.FormatInt(total, 10), 1)
	}
	return text + " " + strconv.FormatInt(total, 10)
}
