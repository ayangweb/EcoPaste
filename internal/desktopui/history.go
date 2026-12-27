package desktopui

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type historyState struct {
	model               HistoryModel
	scope               *core.Scope
	ctx                 context.Context
	query               *core.Signal[string]
	queryHighlight      *core.Signal[*highlightMatcher]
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
	rowIndex            map[string]int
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
	refreshDisplay      func()
	previewError        error
	previewErrorID      string
	selectedID          *core.Signal[string]
	pendingID           *core.Signal[string]
	deleteOpen          *core.Signal[bool]
	clearOpen           *core.Signal[bool]
	noteOpen            *core.Signal[bool]
	noteTargetID        *core.Signal[string]
	noteText            *core.Signal[string]
	shortcutOpen        *core.Signal[bool]
	shortcutRecording   *core.Signal[bool]
	shortcutTargetID    *core.Signal[string]
	shortcutValue       *core.Signal[string]
	shortcutPending     *core.Signal[string]
	shortcutPreview     *core.Signal[string]
	shortcutError       *core.Signal[string]
	shortcutSubmitting  *core.Signal[bool]
	shortcutRef         *core.Ref
	shortcutDraft       shortcut.Recording
	shortcutSuspended   bool
	notices             *noticeCenter
	selected            *ui.Selection
	listRef             *core.Ref
	rowRefs             map[string]rowRefEntry
	listSeq             atomic.Int64
	previewSeq          atomic.Int64
	groupsSeq           atomic.Int64
	selectionFirst      atomic.Bool
	listCancel          context.CancelFunc
	previewCancel       context.CancelFunc
	previewDirty        bool
	pendingSearch       func() bool
}

// updateReloadQueue collapses bursts of background updates into one posted
// reload. The queued flag clears before the reload runs so updates arriving
// while it is in flight can schedule the next one.
type updateReloadQueue struct {
	queued atomic.Bool
}

func (q *updateReloadQueue) request(post func(func()), run func()) {
	if !q.queued.CompareAndSwap(false, true) {
		return
	}
	post(func() {
		q.queued.Store(false)
		run()
	})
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

func newHistoryState(cx *core.Scope, model HistoryModel, visible *core.Signal[bool]) *historyState {
	state := &historyState{
		model:               model,
		scope:               cx,
		ctx:                 cx.Context(),
		query:               core.NewSignal(cx, ""),
		queryHighlight:      core.NewSignalFunc(cx, (*highlightMatcher)(nil), equalHighlightMatchers),
		filter:              core.NewSignal(cx, ""),
		favoriteOnly:        core.NewSignal(cx, false),
		groupID:             core.NewSignal(cx, ""),
		groups:              core.NewSignalFunc(cx, []presentation.GroupOption(nil), slices.Equal),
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
		preview:             core.NewSignalFunc(cx, presentation.HistoryPreview{}, func(a, b presentation.HistoryPreview) bool { return a == b }),
		selectedID:          core.NewSignal(cx, ""),
		pendingID:           core.NewSignal(cx, ""),
		deleteOpen:          core.NewSignal(cx, false),
		clearOpen:           core.NewSignal(cx, false),
		noteOpen:            core.NewSignal(cx, false),
		noteTargetID:        core.NewSignal(cx, ""),
		noteText:            core.NewSignal(cx, ""),
		shortcutOpen:        core.NewSignal(cx, false),
		shortcutRecording:   core.NewSignal(cx, false),
		shortcutTargetID:    core.NewSignal(cx, ""),
		shortcutValue:       core.NewSignal(cx, ""),
		shortcutPending:     core.NewSignal(cx, ""),
		shortcutPreview:     core.NewSignal(cx, ""),
		shortcutError:       core.NewSignal(cx, ""),
		shortcutSubmitting:  core.NewSignal(cx, false),
		shortcutRef:         new(core.Ref),
		notices:             newNoticeCenter(cx),
		selected:            ui.NewSelection(cx, false),
		listRef:             new(core.Ref),
	}
	if model != nil {
		if visible == nil || visible.Get() {
			state.reload()
			state.reloadGroups()
		}
		updates := model.Updates()
		if updates != nil {
			ctx := cx.Context()
			var queue updateReloadQueue
			go func() {
				for {
					select {
					case <-ctx.Done():
						return
					case _, open := <-updates:
						if !open {
							return
						}
						queue.request(cx.Post, func() {
							// A hidden panel reloads from scratch when it opens
							// again, so applying background updates only repeats
							// queries nobody can see.
							if visible != nil && !visible.Get() {
								return
							}
							// Clipboard updates cannot change groups; group
							// actions reload them explicitly after mutating.
							// Settings changes arrive through the same channel
							// and may alter row density or note reveal.
							if state.refreshDisplay != nil {
								state.refreshDisplay()
							}
							state.resetPreview()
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

func (s *historyState) cancelPreviewRequest() bool {
	s.previewSeq.Add(1)
	if s.previewCancel == nil {
		return false
	}
	s.previewCancel()
	s.previewCancel = nil
	return true
}

// cancelRequests drops queued and in-flight history work when the panel
// hides; the next open reloads from scratch.
func (s *historyState) cancelRequests() {
	s.cancelPendingSearch()
	s.cancelListRequest()
	if s.cancelPreviewRequest() {
		s.preview.Set(presentation.HistoryPreview{})
		s.previewDirty = true
	}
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

// resetPreview clears and closes any open preview after a data change,
// collection switch or language change, matching macOS clearPreview.
func (s *historyState) resetPreview() {
	s.cancelPreviewRequest()
	s.preview.Set(presentation.HistoryPreview{})
	s.previewError = nil
	s.previewErrorID = ""
	s.previewDirty = false
	if s.closePreview != nil {
		s.closePreview()
	} else if s.previewOpen != nil {
		s.previewOpen.Set(false)
	}
}

func (s *historyState) reload() {
	if s.model == nil {
		return
	}
	s.cancelPendingSearch()
	prevID := s.selectedID.Get()
	prevIndex, _ := s.rowPosition(prevID)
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
			s.rowIndex = make(map[string]int, len(page.Items))
			for index, item := range page.Items {
				s.rowIndex[item.ID] = index
			}
			previousRows := s.rows.Get()
			nextRows := presentation.HistoryRows(page.Items)
			// A keyed ui.List keeps the previously visible rows anchored in
			// place when items are inserted above them. At the very top that
			// would push the newly arrived row above the viewport, so remember
			// to return the list to the top once the new rows are applied.
			restoreTop := !selectFirst && s.listAtTop() && len(previousRows) > 0 &&
				len(nextRows) > 0 && previousRows[0].ID != nextRows[0].ID
			s.items.Set(page.Items)
			s.rows.Set(nextRows)
			s.total.Set(page.Total)
			s.syncSelection(prevID, prevIndex, selectFirst)
			if restoreTop {
				s.listRef.ScrollTo(core.Point{}, false)
			}
			if s.previewDirty && s.selectedID.Get() != "" {
				s.loadPreview(s.selectedID.Get())
			}
		})
	}()
}

// listAtTop reports whether the list viewport rests at the very top, showing
// its top padding before the first row.
func (s *historyState) listAtTop() bool {
	if s.listRef == nil {
		return false
	}
	position, ok := s.listRef.ListPosition()
	return ok && position.Index == 0 && position.Offset <= 0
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
			added := make([]presentation.HistoryItem, 0, len(page.Items))
			if s.rowIndex == nil {
				s.rowIndex = make(map[string]int, len(current)+len(page.Items))
				for index, item := range current {
					s.rowIndex[item.ID] = index
				}
			}
			for _, item := range page.Items {
				if _, exists := s.rowIndex[item.ID]; exists {
					continue
				}
				s.rowIndex[item.ID] = len(current) + len(added)
				added = append(added, item)
			}
			if len(added) > 0 {
				merged := make([]presentation.HistoryItem, 0, len(current)+len(added))
				merged = append(merged, current...)
				merged = append(merged, added...)
				currentRows := s.rows.Get()
				addedRows := presentation.HistoryRows(added)
				rows := make([]presentation.HistoryRow, 0, len(currentRows)+len(addedRows))
				rows = append(rows, currentRows...)
				rows = append(rows, addedRows...)
				s.items.Set(merged)
				s.rows.Set(rows)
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
		s.setQueryValue("")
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
	s.resetPreview()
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

func (s *historyState) setQueryValue(value string) {
	s.query.Set(value)
	s.queryHighlight.Set(compileHighlightQuery(value))
}

func (s *historyState) setQuery(value string) {
	if s.query.Get() == value {
		return
	}
	s.setQueryValue(value)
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
