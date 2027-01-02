package ui

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

type historyPanel struct {
	batchBusy      bool
	cancelMatching context.CancelFunc
	cx             *core.Scope
	ctx            context.Context
	model          HistoryModel
	hide           func()
	ref            *core.Ref
	notices        *windowNotices

	items    *core.Signal[[]presentation.HistoryItem]
	rows     *core.Memo[[]presentation.HistoryRow]
	total    *core.Signal[int64]
	loading  *core.Signal[bool]
	hasMore  *core.Signal[bool]
	preview  *core.Signal[presentation.PreviewContent]
	edit     *core.Signal[presentation.EditContent]
	groups   *core.Signal[[]presentation.GroupOption]
	filter   *core.Signal[string]
	group    *core.Signal[string]
	favorite *core.Signal[bool]

	behavior               presentation.PanelBehavior
	query                  string
	filterValue            string
	groupID                string
	favoriteOnly           bool
	selectedID             string
	pinned                 bool
	scrollTop              atomic.Bool
	pageSize               int
	request                atomic.Int64
	visible                bool
	cancelRequest          context.CancelFunc
	fullDiskAccessNotified bool

	language      i18n.Language
	pendingSearch func() bool
	actions       *itemActions
	dragProvider  func(string) (presentation.DragPayload, bool)
}

func newHistoryPanel(cx *core.Scope, model HistoryModel, hide func()) *historyPanel {
	p := &historyPanel{
		cx: cx, ctx: cx.Context(), model: model, hide: hide, ref: &core.Ref{},
		items:    core.NewSignalFunc(cx, []presentation.HistoryItem(nil), nil),
		total:    core.NewSignal(cx, int64(0)),
		loading:  core.NewSignal(cx, true),
		hasMore:  core.NewSignal(cx, false),
		preview:  core.NewSignal(cx, presentation.PreviewContent{}),
		edit:     core.NewSignal(cx, presentation.EditContent{}),
		groups:   core.NewSignalFunc(cx, []presentation.GroupOption(nil), nil),
		filter:   core.NewSignal(cx, ""),
		group:    core.NewSignal(cx, ""),
		favorite: core.NewSignal(cx, false),
		pageSize: 80,
		language: i18n.Watch(cx),
	}
	p.notices = newWindowNotices(cx, p.ref)
	p.notices.permissions = model
	p.rows = core.NewMemoFunc(cx, func() []presentation.HistoryRow {
		i18n.Watch(cx)
		return presentation.HistoryRows(p.items.Get())
	}, nil)
	opening := presentation.HistoryOpenBehavior{Filter: "preserve", GroupID: "preserve"}
	if model != nil {
		opening = model.OpenBehavior()
	}
	p.filterValue, p.groupID = presentation.OpenSelection(opening, "", "")
	p.actions = &itemActions{
		cx: cx, ctx: p.ctx, model: model, ref: p.ref,
		notices: p.notices, loading: p.loading, preview: p.preview, edit: p.edit,
		pinned: &p.pinned, hide: hide, reload: p.reload,
	}
	if model != nil {
		p.dragProvider = func(id string) (presentation.DragPayload, bool) {
			payload, err := model.Drag(p.ctx, id)
			if err != nil {
				logHistoryFailure("prepare history drag", err)
				cx.Post(func() { p.notices.failure(i18n.NoticeDragFailed, err) })
				return presentation.DragPayload{}, false
			}
			return payload, true
		}
	}
	cx.Cleanup(p.cancelPendingSearch)
	cx.Cleanup(p.cancelLoad)
	cx.Cleanup(p.actions.cancelPreviewRequest)
	cx.Cleanup(p.actions.cancelEditRequest)
	return p
}

func (p *historyPanel) start() {
	p.watchLanguage()
	p.filter.Set(p.filterValue)
	p.group.Set(p.groupID)
	p.favorite.Set(p.favoriteOnly)
	p.loadGroups(p.groupID, false)
	if window := desktop.CurrentWindow(p.cx); window != nil {
		p.cx.Effect(func() { p.setVisible(window.Visible()) })
	}
	if p.model == nil {
		return
	}
	if updates := p.model.Updates(); updates != nil {
		ctx := p.ctx
		var pending atomic.Bool
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case _, ok := <-updates:
					if !ok {
						return
					}
					if !pending.CompareAndSwap(false, true) {
						continue
					}
					p.cx.Post(func() {
						pending.Store(false)
						p.actions.clearPreview()
						p.reload()
					})
				}
			}
		}()
	}
}

func (p *historyPanel) node() core.Node {
	return core.Native{
		Component: macos.PanelComponent,
		Ref:       p.ref,
		Style:     core.Style{Width: core.Pct(100), Height: core.Pct(100)},
		PropsFunc: func() map[string]any {
			language := i18n.Watch(p.cx)
			behavior := p.behavior
			display := presentation.PanelDisplay{TextMaxLines: 1, ImageMaxHeight: 32, FileMaxCount: 3}
			shortcuts := presentation.DefaultPanelShortcuts()
			if p.model != nil {
				options := p.model.PanelOptions()
				behavior = options.Behavior
				display = options.Display
				if !options.Shortcuts.IsZero() {
					shortcuts = options.Shortcuts
				}
			}
			return map[string]any{
				"language":  string(language),
				"rows":      p.rows.Get(),
				"total":     p.total.Get(),
				"loading":   p.loading.Get(),
				"preview":   p.preview.Get(),
				"edit":      p.edit.Get(),
				"groups":    p.groups.Get(),
				"group":     p.group.Get(),
				"favorite":  p.favorite.Get(),
				"filter":    p.filter.Get(),
				"query":     p.query,
				"behavior":  behavior,
				"drag":      p.dragProvider,
				"display":   display,
				"shortcuts": shortcuts,
			}
		},
		OnEvent: p.handleEvent,
	}
}

func (p *historyPanel) load(keyword, activeFilter, groupID string, favoriteOnly, appendRows bool) {
	if appendRows {
		p.request.Add(1)
	} else {
		p.cancelLoad()
	}
	if p.model == nil {
		p.notices.failure(i18n.NoticeHistoryLoadFailed, i18n.Error(i18n.DatabaseOpenFailed))
		p.loading.Set(false)
		return
	}
	p.loading.Set(true)
	offset := 0
	if appendRows {
		offset = len(p.items.GetUntracked())
	}
	serial := p.request.Load()
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancelRequest = cancel
	go func() {
		defer cancel()
		page, err := p.model.List(ctx, presentation.HistoryQuery{
			Keyword:      keyword,
			Filter:       activeFilter,
			FavoriteOnly: favoriteOnly,
			GroupID:      groupID,
			Limit:        p.pageSize,
			Offset:       offset,
		})
		p.cx.Post(func() {
			if p.ctx.Err() != nil || p.request.Load() != serial {
				return
			}
			p.cancelRequest = nil
			if err != nil {
				logHistoryFailure("load history", err)
				p.notices.failure(i18n.NoticeHistoryLoadFailed, err)
				p.loading.Set(false)
				return
			}
			next := make([]presentation.HistoryItem, 0, len(page.Items)+offset)
			if appendRows {
				next = append(next, p.items.GetUntracked()...)
			}
			if appendRows {
				seen := make(map[string]bool, len(next))
				for _, item := range next {
					seen[item.ID] = true
				}
				for _, item := range page.Items {
					if !seen[item.ID] {
						next = append(next, item)
						seen[item.ID] = true
					}
				}
			} else {
				next = append(next, page.Items...)
			}
			p.items.Set(next)
			p.total.Set(page.Total)
			p.hasMore.Set(page.HasMore && len(next) > offset)
			p.loading.Set(false)
			needsFullDiskAccess := false
			for _, item := range next {
				if item.NeedsFullDiskAccess {
					needsFullDiskAccess = true
					break
				}
			}
			if needsFullDiskAccess && !p.fullDiskAccessNotified {
				p.notices.fullDiskAccessRequired()
			}
			p.fullDiskAccessNotified = needsFullDiskAccess
			// Apply a pending "select first" intent even when the rows did not
			// change, so switching views always starts at the top.
			p.ref.Command("applyPendingSelection", nil)
			if p.scrollTop.Load() {
				p.scrollTop.Store(false)
				p.ref.Command("scrollTop", nil)
			}
		})
	}()
}

func (p *historyPanel) reload() {
	if p.visible {
		p.cancelPendingSearch()
		p.load(p.query, p.filterValue, p.groupID, p.favoriteOnly, false)
	}
}

func (p *historyPanel) cancelLoad() {
	if p.cancelMatching != nil {
		p.cancelMatching()
		p.cancelMatching = nil
	}
	p.request.Add(1)
	if p.cancelRequest != nil {
		p.cancelRequest()
		p.cancelRequest = nil
	}
}

func (p *historyPanel) loadGroups(selectID string, reloadRows bool) {
	if p.model == nil {
		return
	}
	ctx := p.ctx
	go func() {
		nextGroups, err := p.model.Groups(ctx)
		p.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				logHistoryFailure("load history groups", err)
				p.notices.failure(i18n.NoticeGroupLoadFailed, err)
				return
			}
			foundSelected := selectID == ""
			for _, option := range nextGroups {
				if option.ID == selectID {
					foundSelected = true
				}
			}
			p.groups.Set(nextGroups)
			if selectID != "" && foundSelected {
				p.groupID = selectID
				p.filterValue = ""
				p.group.Set(p.groupID)
				p.filter.Set("")
			} else if p.groupID != "" && !presentation.GroupExists(nextGroups, p.groupID) {
				p.groupID = ""
				p.group.Set("")
			}
			if reloadRows {
				p.reload()
			}
		})
	}()
}

func (p *historyPanel) cancelPendingSearch() {
	if p.pendingSearch != nil {
		p.pendingSearch()
		p.pendingSearch = nil
	}
}

// watchLanguage clears a visible preview when the language changes: its
// title and metadata were translated when it opened, while the list is
// rebuilt from its raw items by the panel props.
func (p *historyPanel) watchLanguage() {
	p.cx.Effect(func() {
		language := i18n.Watch(p.cx)
		if language == p.language {
			return
		}
		p.language = language
		p.actions.clearPreview()
	})
}

func (p *historyPanel) actionID(data any) string {
	if value, ok := data.(string); ok && value != "" {
		return value
	}
	return p.selectedID
}

func (p *historyPanel) handleEvent(name string, data any) {
	switch {
	case p.handleListEvent(name, data):
	case p.handleWindowEvent(name, data):
	case p.handleCopyEvent(name, data):
	case p.handleActivationEvent(name, data):
	case p.handleRowEvent(name, data):
	case p.handleGroupEvent(name, data):
	}
}

func (p *historyPanel) handleListEvent(name string, data any) bool {
	switch name {
	case "selectResults":
		token, ok := data.(uint64)
		if ok {
			p.selectResults(token)
		}
	case "batch":
		if req, ok := data.(presentation.BatchRequest); ok {
			p.applyBatch(req)
		}
	case "query":
		text, _ := data.(string)
		if text == p.query {
			return true
		}
		p.cancelPendingSearch()
		p.cancelLoad()
		p.query = text
		p.pendingSearch = p.cx.AfterFunc(120*time.Millisecond, func() {
			p.pendingSearch = nil
			p.reload()
		})
	case "filter":
		value, _ := data.(string)
		if value == p.filterValue {
			return true
		}
		p.filterValue = value
		p.filter.Set(value)
		p.reload()
	case "favorite":
		value, _ := data.(bool)
		if value == p.favoriteOnly && p.groupID == "" {
			return true
		}
		p.favoriteOnly = value
		p.groupID = ""
		p.favorite.Set(value)
		p.group.Set("")
		p.actions.clearPreview()
		p.reload()
	case "group":
		value, _ := data.(string)
		if value == p.groupID && !p.favoriteOnly {
			return true
		}
		p.groupID = value
		p.favoriteOnly = false
		p.group.Set(value)
		p.favorite.Set(false)
		p.actions.clearPreview()
		p.reload()
	case "select":
		p.selectedID, _ = data.(string)
	case "loadMore":
		if p.visible && p.pendingSearch == nil && p.hasMore.GetUntracked() && !p.loading.GetUntracked() {
			p.load(p.query, p.filterValue, p.groupID, p.favoriteOnly, true)
		}
	default:
		return false
	}
	return true
}

func (p *historyPanel) setVisible(visible bool) {
	if p.visible == visible {
		return
	}
	p.visible = visible
	if !visible {
		p.fullDiskAccessNotified = false
		p.cancelPendingSearch()
		p.cancelLoad()
		p.actions.clearPreview()
		p.actions.clearEdit()
		p.loading.Set(false)
		p.ref.Command("cancelInteractions", nil)
		return
	}
	if p.model == nil {
		p.reload()
		return
	}
	opening := p.model.OpenBehavior()
	if opening.DefaultPinned {
		p.pinned = true
		p.ref.Command("setWindowPinned", true)
	}
	nextFilter, nextGroup := presentation.OpenSelection(opening, p.filterValue, p.groupID)
	if opening.ResetsView() {
		// A reset drops the whole browsing state, including the favorites
		// capsule and the search query.
		p.favoriteOnly = false
		p.favorite.Set(false)
		p.query = ""
		p.ref.Command("clearSearch", nil)
	}
	if nextFilter != p.filterValue {
		p.filterValue = nextFilter
		p.filter.Set(nextFilter)
	}
	if nextGroup != p.groupID {
		p.groupID = nextGroup
		p.group.Set(nextGroup)
	}
	if opening.ScrollTop {
		p.scrollTop.Store(true)
		p.ref.Command("selectFirstOnOpen", nil)
	}
	p.reload()
}

func (p *historyPanel) handleWindowEvent(name string, data any) bool {
	switch name {
	case "openSettings":
		if p.model != nil {
			tab, _ := data.(string)
			p.model.OpenSettings(tab)
		}
	case "pinChanged":
		p.pinned, _ = data.(bool)
	case "toggleWindowPinned":
		if p.ref != nil {
			p.ref.Command("toggleWindowPinned", nil)
		}
	case "hide":
		if p.hide != nil {
			p.hide()
		}
	case "blurHide":
		if !p.pinned && p.hide != nil {
			p.hide()
		}
	default:
		return false
	}
	return true
}

func (p *historyPanel) handleCopyEvent(name string, data any) bool {
	switch name {
	case "copy":
		p.actions.copy(p.actionID(data), false)
	case "copyPlain":
		p.actions.copy(p.actionID(data), true)
	default:
		return false
	}
	return true
}

func (p *historyPanel) handleActivationEvent(name string, data any) bool {
	switch name {
	case "activate":
		p.actions.activate(p.actionID(data))
	case "activatePlain":
		p.actions.activatePlain(p.actionID(data))
	case "activateSingleClick":
		p.actions.activateSingleClick(p.actionID(data))
	case "activateDoubleClick":
		p.actions.activateDoubleClick(p.actionID(data))
	default:
		return false
	}
	return true
}

func (p *historyPanel) handleRowEvent(name string, data any) bool {
	handler, ok := historyRowEvents[name]
	if !ok {
		return false
	}
	handler(p, data)
	return true
}

func (p *historyPanel) handleGroupEvent(name string, data any) bool {
	handler, ok := historyGroupEvents[name]
	if !ok {
		return false
	}
	handler(p, data)
	return true
}
