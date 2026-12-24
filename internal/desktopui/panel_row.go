package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Row geometry follows the macOS history table: the card is inset from the
// list edge, the source icon sits in a fixed 30pt leading column, and the
// content column keeps the metadata line below the title, preview, image or
// file rows. macOS app icons carry transparent padding in their artwork
// (about 25-26pt visible in the 30pt column), while Windows extracts full-bleed
// icons, so the icon is drawn at 25pt centered in the 30pt column.
const (
	historyRowLeadingInset   = 5
	historyRowTrailingInset  = 16
	historyRowIconGap        = 11
	historyRowIconSize       = 30
	historyRowSourceIconSize = 25
	historyRowContentGap     = 6
	historyRowTextGap        = 2
	historyRowImageRadius    = 8
	historyRowMinHeight      = 48
	historyRowRadius         = 10

	defaultTextMaxLines   = 3
	defaultImageMaxHeight = 64
	defaultFileMaxCount   = 3
)

func panelCompactCategories(model Model) bool {
	return model.History != nil && model.History.PanelOptions().CompactCategories
}

// compactCollections reports whether the category capsule row is replaced by
// two icons beside the search field. Custom groups keep the capsule row since
// they need their own capsules to stay reachable.
func (s *panelState) compactCollections() bool {
	return s.compactCategories.Get() && len(s.groups.Get()) == 0
}

func panelDisplay(model Model) presentation.PanelDisplay {
	display := presentation.PanelDisplay{
		TextMaxLines:   defaultTextMaxLines,
		ImageMaxHeight: defaultImageMaxHeight,
		FileMaxCount:   defaultFileMaxCount,
		ShowOriginal:   true,
	}
	if model.History == nil {
		return display
	}
	got := model.History.PanelOptions().Display
	if got == (presentation.PanelDisplay{}) {
		return display
	}
	if got.TextMaxLines > 0 {
		display.TextMaxLines = got.TextMaxLines
	}
	if got.ImageMaxHeight > 0 {
		display.ImageMaxHeight = got.ImageMaxHeight
	}
	if got.FileMaxCount > 0 {
		display.FileMaxCount = got.FileMaxCount
	}
	display.ShowOriginal = got.ShowOriginal
	return display
}

func historyRowContentWidth() float64 {
	return panelCardWidth - 2*historyListPaddingX - historyRowLeadingInset -
		historyRowTrailingInset - historyRowIconSize - historyRowIconGap
}

// Row ink colors mirror macOS historyRowTextColors: the selected card
// switches to the alternate selection ink, with 0.9/0.82 secondary tints.
type historyRowInkKind uint8

const (
	historyRowInkTitle historyRowInkKind = iota
	historyRowInkPreview
	historyRowInkDetail
	historyRowInkFile
	historyRowInkMissingFile
)

func historyRowInkColor(p ui.Palette, dark, selected bool, kind historyRowInkKind) core.Color {
	if selected {
		base := p.OnAccent
		switch kind {
		case historyRowInkPreview:
			return ui.Alpha(base, 0.9)
		case historyRowInkDetail:
			return ui.Alpha(base, 0.82)
		default:
			return base
		}
	}
	switch kind {
	case historyRowInkPreview, historyRowInkMissingFile:
		return panelSecondaryInk(p, dark)
	case historyRowInkDetail:
		return panelTertiaryInk(p, dark)
	default:
		return panelLabelInk(p, dark)
	}
}

// historyRowInkStyle keeps a text node's ink in step with the list selection
// and appearance changes without rebuilding the row card.
func historyRowInkStyle(cx *core.Scope, state *panelState, id string, kind historyRowInkKind) func() core.Style {
	colors := ui.ColorsOf(cx)
	return func() core.Style {
		selected := state.selectedID.Get() == id
		return core.Style{Color: historyRowInkColor(colors.Now(), cx.Dark(), selected, kind)}
	}
}

// historyRowPressable owns left clicks and hover tracking so single and double
// click actions can follow the configured behavior without the list also
// opening the preview.
func historyRowPressable(cx *core.Scope, state *panelState, item presentation.HistoryRow, listRow core.ListRow) core.Node {
	return core.View{
		Ref:   state.rowRef(item.ID),
		Style: core.Style{Width: core.Pct(100), Position: core.Relative},
		OnPress: func(event core.PressEvent) {
			state.clickRow(item.ID, event.Clicks)
		},
		OnMouseEnter: func(core.MouseEvent) {
			state.setHoveredRow(item.ID)
		},
		OnMouseLeave: func(core.MouseEvent) {
			state.clearHoveredRow(item.ID)
		},
		Desktop: core.DesktopViewProps{
			DragFiles: func() []string {
				return state.dragFiles(item)
			},
			OnDragFilesEnd: state.finishRowDrag,
		},
		Children: []core.Node{
			historyRowSelectionLayer(cx, state, item.ID),
			historyRowNode(cx, state, item, listRow),
		},
	}
}

// historyRowSelectionLayer repaints the selected fill above the list cell's
// hover fill: NSGo resolves Hover after Selected, so without this layer moving
// the mouse over the selected row would replace its selection color. The layer
// is inset by the cell's padding so it covers exactly the card, and lies under
// the row content while the cell keeps its focus outline.
func historyRowSelectionLayer(cx *core.Scope, state *panelState, id string) core.Node {
	hiddenStyle := core.Style{Opacity: core.Alpha(0)}
	return core.View{
		TestID: "history-row-selection-" + id,
		Style: core.Style{
			Position:      core.Absolute,
			Left:          core.Pt(-historyRowLeadingInset),
			Right:         core.Pt(-historyRowTrailingInset),
			Top:           core.Pt(-historyRowVerticalPadding),
			Bottom:        core.Pt(-historyRowVerticalPadding),
			CornerRadius:  historyRowRadius,
			BorderCurve:   core.BorderCurveContinuous,
			PointerEvents: core.PointerEventsNone,
		},
		StyleFunc: func() core.Style {
			if state.selectedID.Get() == id {
				return core.Style{Background: historyRowSelectionColor(cx.Dark()), Opacity: core.Alpha(1)}
			}
			return hiddenStyle
		},
	}
}

func historyRowNode(cx *core.Scope, state *panelState, item presentation.HistoryRow, listRow core.ListRow) core.Node {
	row := historyRow(cx, state, item, listRow)
	if state.model.History == nil || state.model.ReadOnly {
		return row
	}
	return ui.ContextMenu{
		Trigger: row,
		TestID:  "history-row-" + item.ID,
		Style:   core.Style{Width: core.Pct(100)},
		OnOpenChange: func(open bool, _ base.Reason) {
			if open {
				state.selectRow(item.ID)
			}
		},
		Children: historyRowMenu(cx, state, item),
	}
}

func historyRow(cx *core.Scope, state *panelState, item presentation.HistoryRow, listRow core.ListRow) core.Node {
	dark := cx.Dark()
	children := []core.Node{
		historyRowLeading(cx, state, item, listRow),
		core.Dynamic(func(cx *core.Scope) core.Node {
			display := state.display.Get()
			return core.View{
				TestID: "history-row-content-" + item.ID,
				Style: core.Style{
					FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0),
					Gap: historyRowContentGap,
				},
				Children: historyRowColumn(cx, state, item, display, dark),
			}
		}),
	}
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Width: core.Pct(100), MinWidth: core.Pt(0),
			Gap: historyRowIconGap,
		},
		Children: children,
	}
}

func historyRowLeading(cx *core.Scope, state *panelState, item presentation.HistoryRow, listRow core.ListRow) core.Node {
	colors := ui.ColorsOf(cx)
	var source core.Node
	fallback := core.View{
		Style: core.Style{
			Width: core.Pt(historyRowIconSize), Height: core.Pt(historyRowIconSize),
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
		},
		Children: []core.Node{kubai.Icon{
			Symbol: kindSymbol(item.Kind, item.SubKind)(),
			Size:   18,
			Color:  panelSecondaryInk(colors.Now(), cx.Dark()),
		}},
	}
	if item.SourceIconPath == "" {
		source = fallback
	} else {
		icon := bareImage(cx, core.ImageSource{URI: fileURI(item.SourceIconPath)}, historyRowSourceIconSize, fallback, "history-source-icon-"+item.ID)
		source = core.View{
			Style: core.Style{
				Width: core.Pt(historyRowIconSize), Height: core.Pt(historyRowIconSize),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
			},
			Children: []core.Node{icon},
		}
	}
	badgeTestID := "history-key-hint-" + item.ID
	return core.Show{
		When: func() bool {
			return state.keyHintHeld.Get() && keyHintDigitForRow(listRow.Index()-state.keyHintFirst.Get()) != ""
		},
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				Style: core.Style{
					Width: core.Pt(historyRowIconSize), Height: core.Pt(historyRowIconSize),
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
				},
				Children: []core.Node{keyHintBadge(cx, rowKeyHint, func() string {
					return keyHintDigitForRow(listRow.Index() - state.keyHintFirst.Get())
				}, badgeTestID)},
			}
		},
		Else: func(*core.Scope) core.Node { return source },
	}
}

func historyRowColumn(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, dark bool) []core.Node {
	children := []core.Node{historyRowContentBlock(cx, state, item, display, dark)}
	if detail := strings.TrimSpace(item.Detail); detail != "" {
		children = append(children, historyRowDetailLine(cx, state, item, detail, dark))
	}
	return children
}

// historyRowBadgeSize is the inline favorite and pinned indicator size on the
// metadata line, centered in its 14pt line height.
const historyRowBadgeSize core.Points = 12

// historyRowDetailLine lays out the metadata line with the favorite and pinned
// indicators trailing at the end, so marked items stay recognizable in the
// full list instead of only inside their own collections.
func historyRowDetailLine(cx *core.Scope, state *panelState, item presentation.HistoryRow, detail string, dark bool) core.Node {
	colors := ui.ColorsOf(cx)
	ink := func() core.Color {
		return historyRowInkColor(colors.Now(), cx.Dark(), state.selectedID.Get() == item.ID, historyRowInkDetail)
	}
	children := []core.Node{core.View{
		Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
		Children: []core.Node{highlightRowText(
			state, detail, dark, 1,
			core.Style{FontSize: 11, LineHeight: 14},
			historyRowInkStyle(cx, state, item.ID, historyRowInkDetail),
		)},
	}}
	if item.Favorite {
		favorite := ui.Icon(iconStarFilled, historyRowBadgeSize, ink).(core.Icon)
		favorite.TestID = "history-row-favorite-" + item.ID
		children = append(children, favorite)
	}
	if item.Pinned {
		pinned := ui.Icon(iconPinFilled, historyRowBadgeSize, ink).(core.Icon)
		pinned.TestID = "history-row-pinned-" + item.ID
		children = append(children, pinned)
	}
	return core.View{
		Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, MinWidth: core.Pt(0)},
		Children: children,
	}
}

// historyRowContentBlock reveals the original content while a note row is
// hovered, mirroring the macOS hover reveal, without remounting the row card.
func historyRowContentBlock(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, dark bool) core.Node {
	if strings.TrimSpace(item.Note) == "" || !display.ShowOriginal {
		return historyRowContent(cx, state, item, display, false, dark)
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		return historyRowContent(cx, state, item, display, state.hoveredID.Get() == item.ID, dark)
	})
}

func historyRowContent(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, reveal bool, dark bool) core.Node {
	note := strings.TrimSpace(item.Note)
	noteMode := note != "" && display.ShowOriginal && !reveal
	if noteMode {
		return historyRowNote(cx, state, item, display, dark)
	}
	if item.ImagePath != "" && (item.Kind == "image" || item.Kind == "files") {
		return historyRowImage(cx, item, display)
	}
	if item.Kind == "files" && len(item.Files) > 0 {
		limit := maxRowFiles
		if display.FileMaxCount > 0 && display.FileMaxCount < limit {
			limit = display.FileMaxCount
		}
		files := item.Files
		if len(files) > limit {
			files = files[:limit]
		}
		return historyFileRows(cx, state, item.ID, files, dark)
	}
	if note != "" && !(display.ShowOriginal && reveal) {
		return historyRowNote(cx, state, item, display, dark)
	}
	return historyRowText(cx, state, item, display, dark)
}

func historyRowTitleStyle(kind string) core.Style {
	weight := ui.Medium
	if kind == "text" {
		weight = ui.Regular
	}
	return core.Style{FontSize: 13, LineHeight: 16, FontWeight: weight}
}

func historyRowNote(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, dark bool) core.Node {
	title := i18n.T(i18n.NoteDetailPrefix) + strings.TrimSpace(item.Note)
	return core.View{
		Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
		Children: []core.Node{highlightRowText(
			state, title, dark, max(display.TextMaxLines, 1),
			historyRowTitleStyle(item.Kind),
			historyRowInkStyle(cx, state, item.ID, historyRowInkTitle),
		)},
	}
}

func historyRowText(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, dark bool) core.Node {
	title := strings.TrimSpace(item.Title)
	if title == "" {
		title = i18n.T(i18n.PanelEmpty)
	}
	preview := strings.TrimSpace(item.Preview)
	titleMax := max(display.TextMaxLines, 1)
	if preview != "" && display.TextMaxLines > 1 {
		titleMax = 1
	} else {
		preview = ""
	}
	titleStyle := historyRowTitleStyle(item.Kind)
	titleInk := historyRowInkStyle(cx, state, item.ID, historyRowInkTitle)
	var titleNode core.Node
	if swatch, ok := historyRowSwatchFor(item); ok {
		titleStyle.FlexGrow = 1
		titleStyle.FlexShrink = core.Shrink(1)
		titleStyle.MinWidth = core.Pt(0)
		titleNode = core.View{
			Style: core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, MinWidth: core.Pt(0),
				Gap: historyRowColorSwatchGap,
			},
			Children: []core.Node{
				historyRowColorSwatch(cx, item.ID, swatch),
				highlightRowText(state, title, dark, titleMax, titleStyle, titleInk),
			},
		}
	} else {
		titleNode = highlightRowText(state, title, dark, titleMax, titleStyle, titleInk)
	}
	texts := []core.Node{titleNode}
	if preview != "" {
		texts = append(texts, highlightRowText(
			state, preview, dark, min(display.TextMaxLines-1, 4),
			core.Style{FontSize: 12, LineHeight: 15},
			historyRowInkStyle(cx, state, item.ID, historyRowInkPreview),
		))
	}
	return core.View{
		Style:    core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: historyRowTextGap},
		Children: texts,
	}
}

func historyRowImage(cx *core.Scope, item presentation.HistoryRow, display presentation.PanelDisplay) core.Node {
	colors := ui.ColorsOf(cx)
	maxHeight := display.ImageMaxHeight
	if maxHeight < 20 {
		maxHeight = defaultImageMaxHeight
	}
	size := presentation.FitSize(
		presentation.Size{Width: float64(item.ImageWidth), Height: float64(item.ImageHeight)},
		historyRowContentWidth(),
		float64(maxHeight),
	)
	ratio := float32(size.Width / size.Height)
	placeholder := core.View{
		Style: core.Style{
			Width: core.Pct(100), Height: core.Pct(100),
			Background: colors.Inset(), CornerRadius: historyRowImageRadius,
		},
	}
	return ui.Image{
		Source:      core.ImageSource{URI: fileURI(item.ImagePath)},
		ResizeMode:  core.Contain,
		AspectRatio: ratio,
		TestID:      "history-row-image-" + item.ID,
		Placeholder: placeholder,
		Style: core.Style{
			Width: core.Pt(core.Points(size.Width)), Height: core.Pt(core.Points(size.Height)),
			CornerRadius: historyRowImageRadius, BorderCurve: core.BorderCurveContinuous,
			FlexShrink: core.NoShrink,
		},
	}
}
