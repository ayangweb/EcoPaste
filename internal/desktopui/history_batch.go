package desktopui

import (
	"context"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

type batchState struct {
	multi              presentation.MultiSelection
	selectionVersion   *core.Signal[int]
	multiKeyboardFocus *core.Signal[bool]
	matchingCancel     context.CancelFunc
	batchBusy          bool
	pendingDelete      presentation.BatchRequest
}

func (s *historyState) selecting() bool {
	s.selectionVersion.Get()
	return s.multi.Active()
}
func (s *historyState) checked(id string) bool {
	if s.selecting() {
		return s.multi.Position(id) > 0
	}
	return s.selectedID.Get() == id
}
func (s *historyState) showMultiFocus() bool {
	return s.multiKeyboardFocus.Get()
}
func (s *historyState) selectionChanged() {
	if s.matchingCancel != nil {
		s.matchingCancel()
		s.matchingCancel = nil
	}
	s.selectionVersion.Update(func(n int) int { return n + 1 })
}
func (s *historyState) endSelection() {
	if !s.multi.Active() {
		return
	}
	s.multiKeyboardFocus.Set(false)
	s.multi.Reset()
	s.selectionChanged()
	if id := s.selectedID.Get(); id != "" {
		s.selected.Set(id)
		s.loadPreview(id)
	}
}
func (s *panelState) beginSelection() {
	s.cancelPendingClick()
	s.resetPreview()
	s.searchRef.Blur()
	s.multiKeyboardFocus.Set(false)
	s.multi.Start(s.selectedID.Get())
	s.selected.Clear()
	s.selectionChanged()
}
func (s *panelState) selectMultiple(index int, extend, additive bool) {
	s.selectMultipleFocus(index, extend, additive, false)
}
func (s *panelState) selectMultipleFocus(index int, extend, additive, keyboardFocus bool) {
	rows := s.rows.Get()
	if index < 0 || index >= len(rows) || s.model.ReadOnly || s.pendingSearch != nil || s.selectionFirst.Load() {
		return
	}
	s.cancelPendingClick()
	s.resetPreview()
	s.searchRef.Blur()
	s.multi.Click(rows, s.selectedID.Get(), index, extend, additive)
	s.selected.Clear()
	s.selectedID.Set(rows[index].ID)
	s.multiKeyboardFocus.Set(keyboardFocus)
	s.selectionChanged()
	s.revealIndex(index)
}
func (s *panelState) extendSelection(delta int) {
	if s.previewOpen.Get() {
		return
	}
	current, _ := s.rowPosition(s.selectedID.Get())
	s.selectMultipleFocus(presentation.NextRowIndex(current, delta, len(s.rows.Get())), true, false, true)
}
func (s *panelState) selectResults() {
	if s.previewOpen.Get() || s.model.ReadOnly || s.model.History == nil || s.pendingSearch != nil {
		return
	}
	s.beginSelection()
	if int64(len(s.rows.Get())) == s.total.Get() && !s.loading.Get() {
		items := make([]presentation.SelectionItem, 0, len(s.rows.Get()))
		for _, row := range s.rows.Get() {
			items = append(items, row.SelectionItem())
		}
		s.multi.All(items, s.selectedID.Get())
		s.selectionChanged()
		return
	}
	query := s.historyQuery(0)
	ctx, cancel := context.WithCancel(s.ctx)
	s.matchingCancel = cancel
	go func() {
		items, err := s.model.History.MatchingItems(ctx, query)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			cancel()
			s.matchingCancel = nil
			if err != nil {
				s.failNotice(i18n.NoticeHistoryLoadFailed, err)
				s.endSelection()
				return
			}
			s.multi.All(items, s.selectedID.Get())
			s.selectionChanged()
		})
	}()
}
func (s *historyState) requestBatch(action presentation.BatchAction, groupID string) {
	s.requestBatchOrder(action, groupID, false)
}

func (s *historyState) requestBatchOrder(action presentation.BatchAction, groupID string, reverse bool) {
	if s.batchBusy || !s.multi.Active() || s.multi.Len() == 0 {
		return
	}
	req := s.multi.Request(action, groupID)
	if reverse {
		req = s.multi.RequestReverse(action, groupID)
	}
	if action == presentation.BatchDelete {
		if len(req.IDs) == 0 {
			s.failNotice(i18n.NoticeDeleteFailed, i18n.Error(i18n.BatchAllProtected))
			return
		}
		s.pendingDelete = req
		s.deleteOpen.Set(true)
		return
	}
	s.runBatch(req)
}
func (s *historyState) runBatch(req presentation.BatchRequest) {
	s.runBatchAtVersion(req, s.selectionVersion.Get())
}

func (s *historyState) runBatchAtVersion(req presentation.BatchRequest, version int) {
	if s.batchBusy || s.model == nil {
		return
	}
	s.batchBusy = true
	go func() {
		changed, err := s.model.Batch(s.ctx, req)
		s.scope.Post(func() {
			s.batchBusy = false
			if s.ctx.Err() != nil {
				return
			}
			if err != nil {
				s.failNotice(req.Action.Failure(), err)
			} else if req.Action == presentation.BatchCopy {
				s.notices.success(panelNoticeID, i18n.T(i18n.NoticeCopied))
			}
			if version == s.selectionVersion.Get() && (err == nil || changed) {
				s.endSelection()
			}
			if changed || err != nil {
				s.reload()
			}
		})
	}()
}
func (s *historyState) deletePrompt() (string, string) {
	if len(s.pendingDelete.IDs) > 0 {
		return s.pendingDelete.DeletePrompt()
	}
	return i18n.T(i18n.DeleteItemTitle), i18n.T(i18n.DeleteItemDetail)
}
