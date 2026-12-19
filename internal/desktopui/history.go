package desktopui

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type historyState struct {
	model               HistoryModel
	scope               *core.Scope
	ctx                 context.Context
	query               *core.Signal[string]
	filter              *core.Signal[string]
	favoriteOnly        *core.Signal[bool]
	groupID             *core.Signal[string]
	groups              *core.Signal[[]presentation.GroupOption]
	groupPromptOpen     *core.Signal[bool]
	groupPromptName     *core.Signal[string]
	groupPromptRenameID *core.Signal[string]
	groupDeleteOpen     *core.Signal[bool]
	groupDeleteID       *core.Signal[string]
	items               *core.Signal[[]presentation.HistoryItem]
	rows                *core.Signal[[]presentation.HistoryRow]
	total               *core.Signal[int64]
	loading             *core.Signal[bool]
	hasMore             *core.Signal[bool]
	loadingMore         atomic.Bool
	failure             *core.Signal[string]
	preview             *core.Signal[presentation.HistoryPreview]
	previewOpen         *core.Signal[bool]
	closePreview        func()
	restoreFocus        func()
	queryChanged        func()
	previewError        error
	previewErrorID      string
	selectedID          *core.Signal[string]
	pendingID           *core.Signal[string]
	deleteOpen          *core.Signal[bool]
	clearOpen           *core.Signal[bool]
	noteOpen            *core.Signal[bool]
	noteTargetID        *core.Signal[string]
	noteText            *core.Signal[string]
	notices             *noticeCenter
	selected            *ui.Selection
	listRef             *core.Ref
	rowRefs             map[string]*core.Ref
	listSeq             atomic.Int64
	previewSeq          atomic.Int64
	groupsSeq           atomic.Int64
	selectionFirst      atomic.Bool
	listCancel          context.CancelFunc
	previewCancel       context.CancelFunc
	pendingSearch       func() bool
}

func (s *historyState) failNotice(failure i18n.Key, err error) {
	s.notices.notify(panelNoticeID, noticeFailure, i18n.T(failure), noticeDetail(err))
}

func (s *historyState) returnFocus() {
	if s.restoreFocus != nil {
		s.restoreFocus()
	}
}

func (s *historyState) closeClearConfirm() {
	wasOpen := s.clearOpen.Get()
	s.clearOpen.Set(false)
	if wasOpen {
		s.returnFocus()
	}
}

func (s *historyState) closeDeleteConfirm() {
	wasOpen := s.deleteOpen.Get()
	s.deleteOpen.Set(false)
	s.pendingID.Set("")
	if wasOpen {
		s.returnFocus()
	}
}

func noticeDetail(err error) string {
	if err == nil {
		return ""
	}
	return strings.TrimSpace(err.Error())
}

func newHistoryState(cx *core.Scope, model HistoryModel) *historyState {
	state := &historyState{
		model:               model,
		scope:               cx,
		ctx:                 cx.Context(),
		query:               core.NewSignal(cx, ""),
		filter:              core.NewSignal(cx, ""),
		favoriteOnly:        core.NewSignal(cx, false),
		groupID:             core.NewSignal(cx, ""),
		groups:              core.NewSignalFunc(cx, []presentation.GroupOption(nil), nil),
		groupPromptOpen:     core.NewSignal(cx, false),
		groupPromptName:     core.NewSignal(cx, ""),
		groupPromptRenameID: core.NewSignal(cx, ""),
		groupDeleteOpen:     core.NewSignal(cx, false),
		groupDeleteID:       core.NewSignal(cx, ""),
		items:               core.NewSignalFunc(cx, []presentation.HistoryItem(nil), nil),
		rows:                core.NewSignalFunc(cx, []presentation.HistoryRow(nil), nil),
		total:               core.NewSignal(cx, int64(0)),
		loading:             core.NewSignal(cx, false),
		hasMore:             core.NewSignal(cx, false),
		failure:             core.NewSignal(cx, ""),
		preview:             core.NewSignalFunc(cx, presentation.HistoryPreview{}, nil),
		selectedID:          core.NewSignal(cx, ""),
		pendingID:           core.NewSignal(cx, ""),
		deleteOpen:          core.NewSignal(cx, false),
		clearOpen:           core.NewSignal(cx, false),
		noteOpen:            core.NewSignal(cx, false),
		noteTargetID:        core.NewSignal(cx, ""),
		noteText:            core.NewSignal(cx, ""),
		notices:             newNoticeCenter(cx),
		selected:            ui.NewSelection(cx, false),
		listRef:             new(core.Ref),
	}
	if model != nil {
		state.reload()
		state.reloadGroups()
		updates := model.Updates()
		if updates != nil {
			ctx := cx.Context()
			go func() {
				for {
					select {
					case <-ctx.Done():
						return
					case _, open := <-updates:
						if !open {
							return
						}
						cx.Post(func() {
							state.reloadGroups()
							state.reload()
						})
					}
				}
			}()
		}
	}
	return state
}

// searchDebounce matches the macOS panel: keystrokes within 120ms coalesce
// into a single history query.
const searchDebounce = 120 * time.Millisecond

const historyPageSize = 80

func (s *historyState) cancelPendingSearch() {
	if s.pendingSearch != nil {
		s.pendingSearch()
		s.pendingSearch = nil
	}
}

func (s *historyState) cancelListRequest() {
	s.listSeq.Add(1)
	if s.listCancel != nil {
		s.listCancel()
		s.listCancel = nil
	}
}

func (s *historyState) cancelPreviewRequest() {
	s.previewSeq.Add(1)
	if s.previewCancel != nil {
		s.previewCancel()
		s.previewCancel = nil
	}
}

// cancelRequests drops queued and in-flight history work when the panel
// hides; the next open reloads from scratch.
func (s *historyState) cancelRequests() {
	s.cancelPendingSearch()
	s.cancelListRequest()
	s.loadingMore.Store(false)
	s.loading.Set(false)
}

func (s *historyState) historyQuery(offset int) presentation.HistoryQuery {
	return presentation.HistoryQuery{
		Keyword:      strings.TrimSpace(s.query.Get()),
		Filter:       s.filter.Get(),
		FavoriteOnly: s.favoriteOnly.Get(),
		GroupID:      s.groupID.Get(),
		Limit:        historyPageSize,
		Offset:       offset,
	}
}

func (s *historyState) reload() {
	if s.model == nil {
		return
	}
	s.cancelPendingSearch()
	prevID := s.selectedID.Get()
	prevIndex := -1
	for index, row := range s.rows.Get() {
		if row.ID == prevID {
			prevIndex = index
			break
		}
	}
	selectFirst := s.selectionFirst.Swap(false)
	s.cancelListRequest()
	seq := s.listSeq.Load()
	s.loadingMore.Store(false)
	s.hasMore.Set(false)
	query := s.historyQuery(0)
	ctx, cancel := context.WithCancel(s.ctx)
	s.listCancel = cancel
	s.loading.Set(true)
	go func() {
		defer cancel()
		page, err := s.model.List(ctx, query)
		s.scope.Post(func() {
			if s.listSeq.Load() != seq || s.ctx.Err() != nil {
				return
			}
			s.listCancel = nil
			s.loading.Set(false)
			if err != nil {
				slog.Error("load desktop history", "module", "desktopui.history", "error", err)
				s.failure.Set(i18n.T(i18n.NoticeHistoryLoadFailed))
				return
			}
			s.failure.Set("")
			s.hasMore.Set(page.HasMore && len(page.Items) > 0)
			s.items.Set(page.Items)
			s.rows.Set(presentation.HistoryRows(page.Items))
			s.total.Set(page.Total)
			s.syncSelection(prevID, prevIndex, selectFirst)
		})
	}()
}

// loadMore appends the next page when the list nears its end, like the macOS
// panel. Selection and the preview stay untouched; only the tail grows.
func (s *historyState) loadMore() {
	if s.model == nil || s.loading.Get() || !s.hasMore.Get() || s.loadingMore.Load() {
		return
	}
	items := s.items.Get()
	if len(items) == 0 {
		return
	}
	seq := s.listSeq.Load()
	query := s.historyQuery(len(items))
	ctx, cancel := context.WithCancel(s.ctx)
	s.listCancel = cancel
	s.loadingMore.Store(true)
	go func() {
		defer cancel()
		page, err := s.model.List(ctx, query)
		s.scope.Post(func() {
			if s.listSeq.Load() != seq || s.ctx.Err() != nil {
				return
			}
			s.listCancel = nil
			s.loadingMore.Store(false)
			if err != nil {
				slog.Error("load more desktop history", "module", "desktopui.history", "error", err)
				s.hasMore.Set(false)
				s.failNotice(i18n.NoticeHistoryLoadFailed, err)
				return
			}
			current := s.items.Get()
			merged := make([]presentation.HistoryItem, 0, len(current)+len(page.Items))
			merged = append(merged, current...)
			seen := make(map[string]struct{}, len(current))
			for _, item := range current {
				seen[item.ID] = struct{}{}
			}
			for _, item := range page.Items {
				if _, exists := seen[item.ID]; exists {
					continue
				}
				seen[item.ID] = struct{}{}
				merged = append(merged, item)
			}
			if len(merged) != len(current) {
				s.items.Set(merged)
				s.rows.Set(presentation.HistoryRows(merged))
			}
			s.total.Set(page.Total)
			s.hasMore.Set(page.HasMore && len(page.Items) > 0)
		})
	}()
}

// openPanel applies the configured open behavior. On macOS the same reset
// runs whenever the panel becomes visible rather than only when it is created.
func (s *historyState) openPanel() {
	if s.model == nil {
		s.reload()
		return
	}
	opening := s.model.OpenBehavior()
	nextFilter, nextGroup := presentation.OpenSelection(opening, s.filter.Get(), s.groupID.Get())
	reset := opening.ResetsView()
	if reset {
		s.favoriteOnly.Set(false)
		s.query.Set("")
		if s.queryChanged != nil {
			s.scope.Post(s.queryChanged)
		}
	}
	filterChanged := nextFilter != s.filter.Get()
	if filterChanged {
		s.filter.Set(nextFilter)
	}
	groupChanged := nextGroup != s.groupID.Get()
	if groupChanged {
		s.groupID.Set(nextGroup)
	}
	if opening.ScrollTop || reset || filterChanged || groupChanged {
		s.selectionFirst.Store(true)
	}
	s.reload()
	s.reloadGroups()
}

func (s *historyState) setCollection(groupID string, favorite bool) {
	s.dismissGroupPrompt()
	if s.groupID.Get() == groupID && s.favoriteOnly.Get() == favorite {
		return
	}
	s.groupID.Set(groupID)
	s.favoriteOnly.Set(favorite)
	s.selectionFirst.Store(true)
	s.reload()
}

func (s *historyState) setFilter(value string) {
	if s.filter.Get() == value {
		return
	}
	s.filter.Set(value)
	s.selectionFirst.Store(true)
	s.reload()
}

func (s *historyState) setQuery(value string) {
	if s.query.Get() == value {
		return
	}
	s.query.Set(value)
	if s.queryChanged != nil {
		s.queryChanged()
	}
	s.selectionFirst.Store(true)
	s.cancelPendingSearch()
	s.cancelListRequest()
	s.loadingMore.Store(false)
	s.loading.Set(false)
	s.pendingSearch = s.scope.AfterFunc(searchDebounce, func() {
		s.pendingSearch = nil
		s.reload()
	})
}

// syncSelection keeps the selected row across refreshes, selects the first row
// after filters change or the panel resets, and replaces a deleted row with
// its neighbor like the macOS table.
func (s *historyState) syncSelection(prevID string, prevIndex int, selectFirst bool) {
	rows := s.rows.Get()
	s.pruneRowRefs(rows)
	index := presentation.SelectionIndex(rows, prevID, prevIndex, selectFirst)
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
	if s.model == nil || id == "" {
		return
	}
	s.selectedID.Set(id)
	s.previewError = nil
	s.previewErrorID = id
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
	s.cancelPreviewRequest()
	s.closeNoteEditor()
}

func (s *historyState) openNoteEditorFor(id string) {
	if id == "" {
		return
	}
	s.selectRow(id)
	s.openNoteEditor()
}

func (s *historyState) selectedRow() (presentation.HistoryRow, bool) {
	id := s.selectedID.Get()
	for _, row := range s.rows.Get() {
		if row.ID == id {
			return row, true
		}
	}
	return presentation.HistoryRow{}, false
}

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
	s.runItemAction(id, i18n.NoticeRevealFailed, s.model.Reveal)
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
	id := s.selectedID.Get()
	for i, row := range rows {
		if row.ID == id {
			current = i
			break
		}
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
	s.selectRow(rows[index].ID)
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

// pasteNth pastes the row at offset from the first visible row, matching the
// macOS visible-digit shortcuts rather than the first rows of the whole list.
func (s *historyState) pasteNth(offset int) {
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
	for _, item := range s.items.Get() {
		if item.ID == id {
			return item, true
		}
	}
	return presentation.HistoryItem{}, false
}

func (s *historyState) requestDelete() {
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
	s.pasteID(s.selectedID.Get())
}

func (s *historyState) pasteID(id string) {
	if s.model == nil || id == "" {
		return
	}
	ctx := s.ctx
	go func() {
		err := s.model.Paste(ctx, id)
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
		return strings.Replace(text, "%d", formatInt(total), 1)
	}
	if strings.Contains(text, "%s") {
		return strings.Replace(text, "%s", formatInt(total), 1)
	}
	return text + " " + formatInt(total)
}

func formatInt(value int64) string {
	if value == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	negative := value < 0
	if negative {
		value = -value
	}
	for value > 0 {
		i--
		digits[i] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		i--
		digits[i] = '-'
	}
	return string(digits[i:])
}
