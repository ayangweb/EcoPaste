package desktopui

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type historyState struct {
	model      HistoryModel
	scope      *core.Scope
	ctx        context.Context
	query      *core.Signal[string]
	filter     *core.Signal[string]
	items      *core.Signal[[]presentation.HistoryItem]
	rows       *core.Signal[[]presentation.HistoryRow]
	total      *core.Signal[int64]
	loading    *core.Signal[bool]
	failure    *core.Signal[string]
	preview    *core.Signal[presentation.HistoryPreview]
	selectedID *core.Signal[string]
	pendingID  *core.Signal[string]
	deleteOpen *core.Signal[bool]
	clearOpen  *core.Signal[bool]
	notice     *core.Signal[string]
	selected   *ui.Selection
	listSeq    atomic.Int64
	previewSeq atomic.Int64
}

func newHistoryState(cx *core.Scope, model HistoryModel) *historyState {
	state := &historyState{
		model:      model,
		scope:      cx,
		ctx:        cx.Context(),
		query:      core.NewSignal(cx, ""),
		filter:     core.NewSignal(cx, ""),
		items:      core.NewSignalFunc(cx, []presentation.HistoryItem(nil), nil),
		rows:       core.NewSignalFunc(cx, []presentation.HistoryRow(nil), nil),
		total:      core.NewSignal(cx, int64(0)),
		loading:    core.NewSignal(cx, false),
		failure:    core.NewSignal(cx, ""),
		preview:    core.NewSignalFunc(cx, presentation.HistoryPreview{}, nil),
		selectedID: core.NewSignal(cx, ""),
		pendingID:  core.NewSignal(cx, ""),
		deleteOpen: core.NewSignal(cx, false),
		clearOpen:  core.NewSignal(cx, false),
		notice:     core.NewSignal(cx, ""),
		selected:   ui.NewSelection(cx, false),
	}
	if model != nil {
		state.reload(cx)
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
						cx.Post(func() { state.reload(cx) })
					}
				}
			}()
		}
	}
	return state
}

func (s *historyState) reload(cx *core.Scope) {
	if s.model == nil {
		return
	}
	seq := s.listSeq.Add(1)
	query := presentation.HistoryQuery{
		Keyword: strings.TrimSpace(s.query.Get()),
		Filter:  s.filter.Get(),
		Limit:   100,
	}
	ctx := s.ctx
	s.loading.Set(true)
	go func() {
		page, err := s.model.List(ctx, query)
		s.scope.Post(func() {
			if s.listSeq.Load() != seq || ctx.Err() != nil {
				return
			}
			s.loading.Set(false)
			if err != nil {
				slog.Error("load desktop history", "module", "desktopui.history", "error", err)
				s.failure.Set(i18n.T(i18n.NoticeHistoryLoadFailed))
				return
			}
			s.failure.Set("")
			s.items.Set(page.Items)
			s.rows.Set(presentation.HistoryRows(page.Items))
			s.total.Set(page.Total)
		})
	}()
}

func (s *historyState) selectItem(cx *core.Scope, id string) {
	if s.model == nil || id == "" {
		return
	}
	s.selectedID.Set(id)
	s.notice.Set("")
	ctx := s.ctx
	seq := s.previewSeq.Add(1)
	go func() {
		preview, err := s.model.Preview(ctx, id)
		s.scope.Post(func() {
			if s.previewSeq.Load() != seq || ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("load desktop preview", "module", "desktopui.history", "error", err)
				s.preview.Set(presentation.HistoryPreview{})
				return
			}
			s.preview.Set(preview)
		})
	}()
}

func (s *historyState) clearSelection() {
	s.preview.Set(presentation.HistoryPreview{})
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
	s.deleteOpen.Set(false)
	s.pendingID.Set("")
	s.notice.Set("")
	ctx := s.ctx
	go func() {
		err := s.model.Delete(ctx, id)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("delete desktop history item", "module", "desktopui.history", "error", err)
				s.notice.Set(i18n.T(i18n.NoticeDeleteFailed))
				return
			}
			if s.selectedID.Get() == id {
				s.selectedID.Set("")
				s.preview.Set(presentation.HistoryPreview{})
			}
			s.reload(s.scope)
		})
	}()
}

func (s *historyState) clearHistory(all bool) {
	if s.model == nil {
		return
	}
	s.clearOpen.Set(false)
	s.notice.Set("")
	ctx := s.ctx
	go func() {
		err := s.model.Clear(ctx, all)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("clear desktop history", "module", "desktopui.history", "error", err)
				s.notice.Set(i18n.T(i18n.NoticeHistoryClearFailed))
				return
			}
			s.selectedID.Set("")
			s.selected.Clear()
			s.preview.Set(presentation.HistoryPreview{})
			s.reload(s.scope)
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
	s.notice.Set("")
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
					s.notice.Set(i18n.T(i18n.NoticeFavoriteFailed))
				} else {
					s.notice.Set(i18n.T(i18n.NoticePinFailed))
				}
				return
			}
			s.reload(s.scope)
		})
	}()
}

func (s *historyState) pasteItem() {
	if s.model == nil {
		return
	}
	id := s.selectedID.Get()
	if id == "" {
		return
	}
	s.notice.Set("")
	ctx := s.ctx
	go func() {
		err := s.model.Paste(ctx, id)
		s.scope.Post(func() {
			if ctx.Err() != nil || err == nil {
				return
			}
			slog.Error("paste desktop history item", "module", "desktopui.history", "error", err)
			s.notice.Set(i18n.T(i18n.NoticePasteFailed))
		})
	}()
}

func (s *historyState) copyItem(cx *core.Scope, plain bool) {
	if s.model == nil {
		return
	}
	id := s.selectedID.Get()
	if id == "" {
		return
	}
	s.notice.Set("")
	ctx := s.ctx
	go func() {
		err := s.model.Copy(ctx, id, plain)
		s.scope.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("copy desktop history item", "module", "desktopui.history", "error", err)
				s.notice.Set(i18n.T(i18n.NoticeCopyFailed))
				return
			}
			s.notice.Set(i18n.T(i18n.NoticeCopied))
		})
	}()
}

func newHistoryPage(cx *core.Scope, model Model) func(*core.Scope) core.Node {
	state := newHistoryState(cx, model.History)
	return func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		i18n.Watch(cx)
		search := ui.Input{
			Value: func() string { return state.query.Get() },
			OnChange: func(value string) {
				state.query.Set(value)
				state.reload(cx)
			},
			Placeholder: i18n.T(i18n.PanelSearchPlaceholder),
			Style:       core.Style{FlexGrow: 1, MinWidth: core.Pt(160)},
		}
		filters := ui.Tabs[string]{
			Value: func() string { return state.filter.Get() },
			Options: []ui.Option[string]{
				{Value: "", LabelFunc: func() string { return i18n.T(i18n.PanelAll) }},
				{Value: "text", LabelFunc: func() string { return i18n.T(i18n.PanelTextCategory) }},
				{Value: "image", LabelFunc: func() string { return i18n.T(i18n.PanelImageCategory) }},
				{Value: "files", LabelFunc: func() string { return i18n.T(i18n.PanelFilesCategory) }},
			},
			OnChange: func(value string) {
				state.filter.Set(value)
				state.reload(cx)
			},
		}
		headerChildren := []core.Node{search, filters}
		if !model.ReadOnly {
			headerChildren = append(headerChildren, ui.Button{
				TextFunc: func() string { return i18n.T(i18n.PanelClearHistory) },
				TestID:   "history-clear",
				Disabled: func() bool { return state.total.Get() == 0 },
				OnPress:  func() { state.clearOpen.Set(true) },
			})
		}
		header := core.View{
			Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter, Padding: core.All(12), BorderWidth: 1},
			StyleFunc: func() core.Style {
				return core.Style{BorderColor: colors.Border()}
			},
			Children: headerChildren,
		}

		list := ui.List{
			Count:         func() int { return len(state.rows.Get()) },
			Key:           func(i int) any { return state.rows.Get()[i].ID },
			EstimatedSize: 64,
			Selection:     state.selected,
			OnSelectionChange: func(_ *ui.Selection) {
				if keys := state.selected.Keys(); len(keys) > 0 {
					if id, ok := keys[0].(string); ok {
						state.selectItem(cx, id)
					}
				}
			},
			OnActivate: func(i int) {
				if rows := state.rows.Get(); i >= 0 && i < len(rows) {
					state.selected.Set(rows[i].ID)
					state.selectItem(cx, rows[i].ID)
				}
			},
			RowLabel: func(i int) string { return state.rows.Get()[i].Title },
			Row: func(cx *core.Scope, row core.ListRow) core.Node {
				rows := state.rows.Get()
				index := row.Index()
				if index < 0 || index >= len(rows) {
					return core.View{}
				}
				item := rows[index]
				output := ui.ColorsOf(cx)
				title := item.Title
				if title == "" {
					title = i18n.T(i18n.PanelEmpty)
				}
				parts := []core.Node{
					ui.Text(title, 13, ui.Medium, output.Text),
				}
				detail := strings.TrimSpace(item.Preview)
				if detail == "" {
					detail = strings.TrimSpace(item.Detail)
				}
				if detail == "" {
					detail = i18n.T(i18n.ShellSelectHint)
				}
				parts = append(parts, ui.Text(detail, 12, ui.Regular, output.Muted))
				if item.Favorite || item.Pinned {
					mark := ""
					if item.Favorite {
						mark = i18n.T(i18n.PanelFavorites)
					}
					if item.Pinned {
						if mark != "" {
							mark += " · "
						}
						mark += i18n.T(i18n.PanelPinWindow)
					}
					parts = append(parts, ui.Text(mark, 11, ui.Regular, output.Accent))
				}
				return core.View{
					Style:    core.Style{FlexGrow: 1, Gap: 2, MinWidth: core.Pt(0)},
					Children: parts,
				}
			},
			Empty: ui.Textf(func() string {
				if state.loading.Get() {
					return i18n.T(i18n.PanelLoading)
				}
				if state.failure.Get() != "" {
					return state.failure.Get()
				}
				return i18n.T(i18n.PanelEmptyDetail)
			}, 13, ui.Regular, colors.Muted),
			Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(240)},
		}

		preview := core.Dynamic(func(cx *core.Scope) core.Node {
			i18n.Watch(cx)
			value := state.preview.Get()
			output := ui.ColorsOf(cx)
			var children []core.Node
			children = append(children, ui.Text(i18n.T(i18n.PanelHistoryLabel), 12, ui.Medium, output.Muted))
			if !value.Enabled {
				children = append(children, ui.Text(i18n.T(i18n.ShellSelectHint), 13, ui.Regular, output.Muted))
			} else {
				title := value.Title
				children = append(children, ui.Text(title, 14, ui.Medium, output.Text))
				if value.Meta != "" {
					children = append(children, ui.Text(value.Meta, 12, ui.Regular, output.Muted))
				}
				if !model.ReadOnly {
					copyDisabled := func() bool { return state.selectedID.Get() == "" }
					actions := []core.Node{ui.Button{
						TextFunc: func() string { return i18n.T(i18n.MenuPaste) },
						TestID:   "history-paste",
						Disabled: copyDisabled,
						OnPress:  func() { state.pasteItem() },
					}, ui.Button{
						TextFunc: func() string { return i18n.T(i18n.MenuCopy) },
						Variant:  ui.ButtonTinted,
						TestID:   "history-copy",
						Disabled: copyDisabled,
						OnPress:  func() { state.copyItem(cx, false) },
					}}
					if value.Kind == "text" {
						actions = append(actions, ui.Button{
							TextFunc: func() string { return i18n.T(i18n.MenuCopyPlain) },
							TestID:   "history-copy-plain",
							Disabled: copyDisabled,
							OnPress:  func() { state.copyItem(cx, true) },
						})
					}
					children = append(children, core.View{
						Style:    core.Style{Direction: core.Row, Gap: 8, Wrap: core.Wrap},
						Children: actions,
					})
					flagButton := func(testID string, favorite bool, onLabel, offLabel i18n.Key) core.Node {
						return ui.Button{
							TextFunc: func() string {
								item, ok := state.selectedItem()
								if ok {
									flag := item.Pinned
									if favorite {
										flag = item.Favorite
									}
									if flag {
										return i18n.T(onLabel)
									}
								}
								return i18n.T(offLabel)
							},
							TestID:   testID,
							Disabled: copyDisabled,
							OnPress:  func() { state.toggle(favorite) },
						}
					}
					children = append(children, core.View{
						Style: core.Style{Direction: core.Row, Gap: 8},
						Children: []core.Node{
							flagButton("history-favorite", true, i18n.MenuUnfavorite, i18n.MenuFavorite),
							flagButton("history-pin", false, i18n.MenuUnpin, i18n.MenuPin),
							ui.Button{
								TextFunc: func() string { return i18n.T(i18n.CommonDelete) },
								Variant:  ui.ButtonDanger,
								TestID:   "history-delete",
								Disabled: func() bool {
									item, ok := state.selectedItem()
									return state.selectedID.Get() == "" || !ok || !item.CanDelete
								},
								OnPress: func() { state.requestDelete() },
							},
						},
					})
				}
				body := value.Text
				if body == "" {
					body = value.RichText
				}
				if body == "" {
					body = value.RichFormat
				}
				children = append(children, ui.ScrollView{
					Style:    core.Style{FlexGrow: 1},
					Children: []core.Node{ui.Text(body, 13, ui.Regular, output.Text)},
				})
			}
			return core.View{
				Style: core.Style{Width: core.Pt(300), Height: core.Pct(100), Padding: core.All(12), Gap: 8, BorderWidth: 1},
				StyleFunc: func() core.Style {
					return core.Style{Background: output.Surface(), BorderColor: output.Border()}
				},
				Children: children,
			}
		})

		count := core.Dynamic(func(cx *core.Scope) core.Node {
			i18n.Watch(cx)
			output := ui.ColorsOf(cx)
			return ui.Textf(func() string {
				if state.total.Get() > 0 {
					return labelCount(state.total.Get())
				}
				return i18n.T(i18n.PanelHistoryLabel)
			}, 12, ui.Regular, output.Muted)
		})

		notice := core.Dynamic(func(cx *core.Scope) core.Node {
			i18n.Watch(cx)
			text := state.notice.Get()
			if text == "" {
				return core.View{}
			}
			return ui.Text(text, 12, ui.Regular, ui.ColorsOf(cx).Accent)
		})

		confirmClear := ui.AlertDialog{
			Open: func() bool { return state.clearOpen.Get() },
			OnOpenChange: func(open bool, _ base.Reason) {
				state.clearOpen.Set(open)
			},
			TitleFunc:       func() string { return i18n.T(i18n.ClearHistoryTitle) },
			DescriptionFunc: func() string { return i18n.T(i18n.ClearHistoryBody) },
			TestID:          "clear-confirm",
			Actions: []ui.AlertAction{
				{
					TextFunc: func() string { return i18n.T(i18n.CommonCancel) },
					Role:     core.AlertCancel,
					TestID:   "clear-cancel",
					OnPress:  func() { state.clearOpen.Set(false) },
				},
				{
					TextFunc: func() string { return i18n.T(i18n.ClearHistoryProtected) },
					TestID:   "clear-protected",
					OnPress:  func() { state.clearHistory(false) },
				},
				{
					TextFunc: func() string { return i18n.T(i18n.ClearHistoryAll) },
					Variant:  ui.ButtonDanger,
					Role:     core.AlertDestructive,
					TestID:   "clear-all",
					OnPress:  func() { state.clearHistory(true) },
				},
			},
		}

		confirmDelete := ui.AlertDialog{
			Open: func() bool { return state.deleteOpen.Get() },
			OnOpenChange: func(open bool, _ base.Reason) {
				state.deleteOpen.Set(open)
				if !open {
					state.pendingID.Set("")
				}
			},
			TitleFunc:       func() string { return i18n.T(i18n.DeleteItemTitle) },
			DescriptionFunc: func() string { return i18n.T(i18n.DeleteItemDetail) },
			TestID:          "delete-confirm",
			Actions: []ui.AlertAction{
				{
					TextFunc: func() string { return i18n.T(i18n.CommonCancel) },
					Role:     core.AlertCancel,
					TestID:   "delete-cancel",
					OnPress:  func() { state.pendingID.Set("") },
				},
				{
					TextFunc: func() string { return i18n.T(i18n.CommonDelete) },
					Variant:  ui.ButtonDanger,
					Role:     core.AlertDestructive,
					TestID:   "delete-confirm-action",
					OnPress:  func() { state.deleteSelected() },
				},
			},
		}

		return core.View{
			Style:    core.Style{FlexGrow: 1, Height: core.Pct(100), MinWidth: core.Pt(0)},
			Children: []core.Node{header, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(4, 12), Gap: 8}, Children: []core.Node{count, notice}}, core.View{Style: core.Style{FlexGrow: 1, Direction: core.Row, MinHeight: core.Pt(0)}, Children: []core.Node{list, preview}}, confirmDelete, confirmClear},
		}
	}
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
