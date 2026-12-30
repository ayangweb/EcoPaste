package ui

import (
	"context"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func (p *historyPanel) selectResults(token uint64) {
	if p.model == nil || !p.visible || p.pendingSearch != nil {
		return
	}
	if p.cancelMatching != nil {
		p.cancelMatching()
	}
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancelMatching = cancel
	query := presentation.HistoryQuery{Keyword: p.query, Filter: p.filterValue, GroupID: p.groupID, FavoriteOnly: p.favoriteOnly}
	go func() {
		items, err := p.model.MatchingItems(ctx, query)
		p.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			cancel()
			p.cancelMatching = nil
			if err != nil {
				p.notices.failure(i18n.NoticeHistoryLoadFailed, err)
				return
			}
			p.ref.Command("selectionResult", presentation.SelectionResult{Token: token, Items: items})
		})
	}()
}
func (p *historyPanel) applyBatch(req presentation.BatchRequest) {
	if p.batchBusy || p.model == nil || len(req.IDs) == 0 {
		return
	}
	p.batchBusy = true
	go func() {
		changed, err := p.model.Batch(p.ctx, req)
		p.cx.Post(func() {
			p.batchBusy = false
			if p.ctx.Err() != nil {
				return
			}
			if err == nil || changed {
				p.ref.Command("selectionDone", req.Token)
			}
			if changed || err != nil {
				p.reload()
			}
			if err != nil {
				p.actions.reportError(req.Action.Failure(), err)
				return
			}
			paste := req.Action == presentation.BatchPaste
			copyItems := req.Action == presentation.BatchCopy
			if !paste && !copyItems {
				return
			}
			if presentation.HideAfterAction(p.pinned, paste || p.model.PanelOptions().CopyThenHideWindow) && p.hide != nil {
				p.hide()
			}
			if paste {
				p.actions.sendPaste()
			} else {
				p.notices.success(i18n.NoticeCopied)
			}
		})
	}()
}
