package desktopui

import (
	"slices"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// historyListPaddingX and historyListGap mirror the macOS history table:
// cards sit 10pt in from the list edge, and the 6pt intercell spacing plus the
// card's 2pt vertical inset on each side leaves a 10pt gap between cards.
const (
	historyListPaddingX = 10
	historyListGap      = 10

	// historyRowVerticalPadding is the visible card's vertical padding: macOS
	// pads each cell by 8pt and draws the card 2pt inset on both sides, leaving
	// 6pt around the content inside the visible card. Reveal measurements add it
	// around the row content.
	historyRowVerticalPadding = 6

	// historyRowSelectionBadgeSize is the circular order marker shown at the
	// leading edge of every row while selection mode is active.
	historyRowSelectionBadgeSize   = 18
	historyRowSelectionBadgeStroke = 1.5

	// historyRowSelectionLightHex and historyRowSelectionDarkHex are the
	// default sRGB values of macOS NSColor.selectedContentBackgroundColor.
	historyRowSelectionLightHex = 0x0064E1
	historyRowSelectionDarkHex  = 0x0059D1
)

func panelListArea(cx *core.Scope, state *panelState) core.Node {
	return core.View{
		Ref:   state.listAreaRef,
		Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Position: core.Relative},
		Children: []core.Node{
			core.View{
				Ref:      state.listCommandsRef,
				Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
				Children: []core.Node{panelList(cx, state)},
			},
			panelEmptyOverlay(cx, state),
			panelPreviewOverlay(cx, state),
		},
	}
}

// panelEmptyOverlay fills the list area with the empty state so it centers on
// both axes. ui.List measures its Empty node at natural height at the top of
// the scrolling content, which pins the placeholder just below the header.
func panelEmptyOverlay(cx *core.Scope, state *panelState) core.Node {
	return core.Show{
		When: func() bool { return len(state.rows.Get()) == 0 },
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				TestID: "panel-empty-overlay",
				Style: core.Style{
					Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{panelEmptyState(cx, state)},
			}
		},
	}
}

// historyRowStyle mirrors macOS drawHistoryRowCard: every row sits on a
// translucent white card fill (24% light / 6% dark) that lifts on hover
// (44% / 12%), and the selected row takes the emphasized selection fill with
// the alternate selection ink.
func historyRowStyle(p ui.Palette, dark bool) core.Style {
	white := core.RGB(0xFFFFFF)
	idle := ui.Alpha(white, 0.24)
	hover := ui.Alpha(white, 0.44)
	if dark {
		idle = ui.Alpha(white, 0.06)
		hover = ui.Alpha(white, 0.12)
	}
	return core.Style{
		MinHeight: core.Pt(historyRowMinHeight),
		Padding: core.Edges{
			Left: historyRowLeadingInset, Right: historyRowTrailingInset, Top: historyRowVerticalPadding, Bottom: historyRowVerticalPadding,
		},
		CornerRadius: historyRowRadius,
		BorderCurve:  core.BorderCurveContinuous,
		Background:   idle,
		Hover:        &core.Style{Background: hover},
		Selected:     &core.Style{Background: historyRowSelectionColor(dark), Color: p.OnAccent},
	}
}

func historyRowSelectionColor(dark bool) core.Color {
	if dark {
		return core.RGB(historyRowSelectionDarkHex)
	}
	return core.RGB(historyRowSelectionLightHex)
}

// historyRowFocusLayerColor lifts an idle card to the hover fill when keyboard
// focus is shown without a pointer over the row. Composited over the idle
// alpha it lands on the same 44% / 12% hover tone as historyRowStyle.
func historyRowFocusLayerColor(dark bool) core.Color {
	white := core.RGB(0xFFFFFF)
	if dark {
		return ui.Alpha(white, 0.064)
	}
	return ui.Alpha(white, 0.263)
}

// historyRowCell is the row data bound to one list cell. The row's index is
// read live from core.ListRow instead of being stored here so that inserting
// rows above the viewport does not invalidate cells whose content is unchanged.
type historyRowCell struct {
	valid bool
	row   presentation.HistoryRow
}

// historyRowCellEqual keeps a cell's built content across index moves, page
// appends and reloads that leave the row's own fields unchanged.
func historyRowCellEqual(a, b historyRowCell) bool {
	if a.valid != b.valid {
		return false
	}
	return !a.valid || historyRowsEqual(a.row, b.row)
}

func historyRowsEqual(a, b presentation.HistoryRow) bool {
	return a.ID == b.ID &&
		a.GroupID == b.GroupID &&
		a.Kind == b.Kind &&
		a.SubKind == b.SubKind &&
		a.Title == b.Title &&
		a.Preview == b.Preview &&
		a.Detail == b.Detail &&
		a.SourceIconPath == b.SourceIconPath &&
		a.ImagePath == b.ImagePath &&
		a.ImageWidth == b.ImageWidth &&
		a.ImageHeight == b.ImageHeight &&
		slices.Equal(a.Files, b.Files) &&
		a.Note == b.Note &&
		a.Favorite == b.Favorite &&
		a.Pinned == b.Pinned &&
		a.CanDelete == b.CanDelete &&
		a.DeleteConfirm == b.DeleteConfirm
}

func panelList(cx *core.Scope, state *panelState) core.Node {
	rowStyle := ui.Themed(cx, func() core.Style {
		return historyRowStyle(ui.ColorsOf(cx).Now(), cx.Dark())
	})
	_list := ui.List{
		Count: func() int { return len(state.rows.Get()) },
		Key: func(i int) any {
			rows := state.rows.Get()
			if i < 0 || i >= len(rows) {
				return i
			}
			return rows[i].ID
		},
		EstimatedSize: 58,
		Gap:           historyListGap,
		Selection:     state.selected,
		Ref:           state.listRef,
		TestID:        "history-list",
		OnSelectionChange: func(_ *ui.Selection) {
			keys := state.selected.Keys()
			if len(keys) == 0 {
				return
			}
			id, ok := keys[0].(string)
			if !ok || id == state.selectedID.Get() {
				return
			}
			state.selectRow(id)
		},
		OnLoadMore: state.loadMore,
		OnActivate: func(i int) {
			rows := state.rows.Get()
			keys := state.shortcuts.Get()
			if !state.panelKeysActive() || i < 0 || i >= len(rows) || state.model.ReadOnly || !keys.PasteEnabled || !shortcut.Same(keys.Paste, shortcut.DefaultKeys(shortcut.Paste)) {
				return
			}
			state.selectRow(rows[i].ID)
			state.pasteItem()
		},
		RowLabel: func(i int) string {
			rows := state.rows.Get()
			if i < 0 || i >= len(rows) {
				return ""
			}
			return rows[i].Title
		},
		Row: func(cx *core.Scope, row core.ListRow) core.Node {
			current := core.NewMemoFunc(cx, func() historyRowCell {
				index := row.Index()
				rows := state.rows.Get()
				if index < 0 || index >= len(rows) {
					return historyRowCell{}
				}
				return historyRowCell{valid: true, row: rows[index]}
			}, historyRowCellEqual)
			return core.Dynamic(func(cx *core.Scope) core.Node {
				cell := current.Get()
				if !cell.valid {
					return core.View{}
				}
				return historyRowPressable(cx, state, cell.row, row)
			})
		},
		Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0)},
		ListStyle: core.Style{
			Padding: core.Edges{Left: historyListPaddingX, Right: historyListPaddingX, Top: 5, Bottom: 8},
		},
		RowStyleFunc: rowStyle,
	}
	return core.View{
		Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
		Children: []core.Node{_list},
	}
}

// panelEmptyIconSize is the decorative Kubai illustration above the empty
// title, matching macOS emptyKubaiIconSize.
const panelEmptyIconSize = 44

func panelEmptyState(cx *core.Scope, state *panelState) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		i18n.Watch(cx)
		colors := ui.ColorsOf(cx)
		dark := cx.Dark()
		titleInk := panelSecondaryInk(colors.Now(), dark)
		detailInk := panelTertiaryInk(colors.Now(), dark)
		icon := kubai.Clipboard
		title := i18n.T(i18n.PanelEmpty)
		detail := i18n.T(i18n.PanelEmptyDetail)
		switch {
		case state.loading.Get() && len(state.rows.Get()) == 0:
			icon = kubai.Loader
			title = i18n.T(i18n.PanelLoading)
			detail = ""
		case state.failure.Get() != "":
			icon = kubai.CircleAlert
			title = state.failure.Get()
			detail = ""
		case strings.TrimSpace(state.query.Get()) != "":
			icon = kubai.Search
			title = i18n.T(i18n.PanelNoMatches)
			detail = i18n.T(i18n.PanelNoMatchesDetail)
		case state.groupID.Get() != "" && state.filter.Get() != "":
			icon = kubai.Clipboard
			title = i18n.Tf(i18n.PanelEmptyGroupFilter, filterTypeName(state.filter.Get()))
			detail = i18n.T(i18n.PanelEmptyGroupFilterDetail)
		case state.groupID.Get() != "":
			icon = kubai.Clipboard
			title = i18n.T(i18n.PanelEmptyGroup)
			detail = i18n.T(i18n.PanelEmptyGroupDetail)
		case state.favoriteOnly.Get() && state.filter.Get() != "":
			icon = kubai.Star
			title = i18n.Tf(i18n.PanelEmptyFavoriteFilter, filterTypeName(state.filter.Get()))
			detail = i18n.T(i18n.PanelEmptyFavoriteFilterDetail)
		case state.favoriteOnly.Get():
			icon = kubai.Star
			title = i18n.T(i18n.PanelEmptyFavorites)
			detail = i18n.T(i18n.PanelEmptyFavoritesDetail)
		case state.filter.Get() != "":
			icon, title, detail = filterEmptyCopy(state.filter.Get())
		}
		children := []core.Node{
			core.View{
				TestID: "panel-empty-icon",
				Style: core.Style{
					Width: core.Pt(panelEmptyIconSize), Height: core.Pt(panelEmptyIconSize),
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				},
				Children: []core.Node{kubai.Icon{Symbol: icon(), Size: panelEmptyIconSize}},
			},
			core.Text{
				Content: title,
				Style: core.Style{
					FontSize: 13, LineHeight: 17, Color: titleInk, TextAlign: core.TextAlignCenter,
					Margin: core.Edges{Top: 4},
				},
				MaxLines: 2,
			},
		}
		if detail != "" {
			children = append(children, core.Text{
				Content:  detail,
				MaxLines: 3,
				Style:    core.Style{FontSize: 11, LineHeight: 15, Color: detailInk, TextAlign: core.TextAlignCenter},
			})
		}
		return core.View{
			Style: core.Style{
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Padding: core.Symmetric(24, 32), Gap: 4,
			},
			Children: children,
		}
	})
}

func filterEmptyCopy(filter string) (func() *kubai.Symbol, string, string) {
	switch filter {
	case "text":
		return kubai.FileText, i18n.T(i18n.PanelEmptyText), i18n.T(i18n.PanelEmptyTextDetail)
	case "image":
		return kubai.Image, i18n.T(i18n.PanelEmptyImage), i18n.T(i18n.PanelEmptyImageDetail)
	case "files":
		return kubai.Folder, i18n.T(i18n.PanelEmptyFiles), i18n.T(i18n.PanelEmptyFilesDetail)
	case "url":
		return kubai.Link, i18n.T(i18n.PanelEmptyLink), i18n.T(i18n.PanelEmptyLinkDetail)
	case "email":
		return kubai.Mail, i18n.T(i18n.PanelEmptyEmail), i18n.T(i18n.PanelEmptyEmailDetail)
	case "color":
		return kubai.Palette, i18n.T(i18n.PanelEmptyColor), i18n.T(i18n.PanelEmptyColorDetail)
	case "path":
		return kubai.FolderOpen, i18n.T(i18n.PanelEmptyPath), i18n.T(i18n.PanelEmptyPathDetail)
	default:
		return kubai.Clipboard, i18n.T(i18n.PanelEmpty), i18n.T(i18n.PanelEmptyDetail)
	}
}

func filterTypeName(filter string) string {
	switch filter {
	case "text":
		return i18n.T(i18n.PanelEmptyTypeText)
	case "image":
		return i18n.T(i18n.PanelEmptyTypeImage)
	case "files":
		return i18n.T(i18n.PanelEmptyTypeFiles)
	case "url":
		return i18n.T(i18n.PanelEmptyTypeLink)
	case "email":
		return i18n.T(i18n.PanelEmptyTypeEmail)
	case "color":
		return i18n.T(i18n.PanelEmptyTypeColor)
	case "path":
		return i18n.T(i18n.PanelEmptyTypePath)
	default:
		return ""
	}
}
