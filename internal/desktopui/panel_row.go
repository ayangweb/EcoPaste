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
// list edge, the 30pt source icon sits in a fixed leading column, and the
// content column keeps the metadata line below the title, preview, image or
// file rows.
const (
	historyRowLeadingInset  = 5
	historyRowTrailingInset = 16
	historyRowIconGap       = 11
	historyRowIconSize      = 30
	historyRowContentGap    = 6
	historyRowTextGap       = 2
	historyRowImageRadius   = 8
	historyRowMinHeight     = 52
	historyRowRadius        = 10

	defaultTextMaxLines   = 3
	defaultImageMaxHeight = 64
	defaultFileMaxCount   = 3
)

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

// historyRowPalette mirrors macOS historyRowTextColors: the selected card
// switches to the alternate selection ink, with 0.9/0.82 secondary tints.
type historyRowPalette struct {
	title, preview, detail, file, missingFile core.Color
}

func historyRowPaletteFor(colors ui.Colors, selected bool) historyRowPalette {
	if selected {
		base := colors.OnAccent()
		return historyRowPalette{
			title: base, preview: ui.Alpha(base, 0.9), detail: ui.Alpha(base, 0.82),
			file: base, missingFile: base,
		}
	}
	return historyRowPalette{
		title: colors.Text(), preview: colors.Muted(), detail: colors.Faint(),
		file: colors.Text(), missingFile: colors.Muted(),
	}
}

// historyRowInkStyle keeps a text node's ink in step with the list selection
// without rebuilding the row card.
func historyRowInkStyle(cx *core.Scope, state *panelState, id string, pick func(historyRowPalette) core.Color) func() core.Style {
	colors := ui.ColorsOf(cx)
	return func() core.Style {
		selected := state.selectedID.Get() == id
		return core.Style{Color: pick(historyRowPaletteFor(colors, selected))}
	}
}

// historyRowPressable owns left clicks and hover tracking so single and double
// click actions can follow the configured behavior without the list also
// opening the preview.
func historyRowPressable(cx *core.Scope, state *panelState, item presentation.HistoryRow, index int) core.Node {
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
			historyRowNode(cx, state, item, index),
		},
	}
}

// historyRowSelectionLayer repaints the selected fill above the list cell's
// hover fill: NSGo resolves Hover after Selected, so without this layer moving
// the mouse over the selected row would replace its selection color. The layer
// is inset by the cell's padding so it covers exactly the card, and lies under
// the row content while the cell keeps its focus outline.
func historyRowSelectionLayer(cx *core.Scope, state *panelState, id string) core.Node {
	dark := cx.Dark()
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
				return core.Style{Background: historyRowSelectionColor(dark), Opacity: core.Alpha(1)}
			}
			return core.Style{Opacity: core.Alpha(0)}
		},
	}
}

func historyRowNode(cx *core.Scope, state *panelState, item presentation.HistoryRow, index int) core.Node {
	row := historyRow(cx, state, item, index)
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

func historyRow(cx *core.Scope, state *panelState, item presentation.HistoryRow, index int) core.Node {
	display := state.display.Get()
	tokens := highlightTokens(state.query.Get())
	dark := cx.Dark()
	children := []core.Node{
		historyRowLeading(cx, state, item, index),
		core.View{
			TestID: "history-row-content-" + item.ID,
			Style: core.Style{
				FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0),
				Gap: historyRowContentGap,
			},
			Children: historyRowColumn(cx, state, item, display, tokens, dark),
		},
	}
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Width: core.Pct(100), MinWidth: core.Pt(0),
			Gap: historyRowIconGap,
		},
		Children: children,
	}
}

func historyRowLeading(cx *core.Scope, state *panelState, item presentation.HistoryRow, index int) core.Node {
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
			Color:  colors.Muted(),
		}},
	}
	if item.SourceIconPath == "" {
		source = fallback
	} else {
		source = ui.Image{
			Source:      core.ImageSource{URI: fileURI(item.SourceIconPath)},
			ResizeMode:  core.Contain,
			AspectRatio: 1,
			Style: core.Style{
				Width: core.Pt(historyRowIconSize), Height: core.Pt(historyRowIconSize),
				CornerRadius: 6, BorderCurve: core.BorderCurveContinuous, FlexShrink: core.NoShrink,
			},
			Placeholder: fallback,
		}
	}
	badgeTestID := "history-key-hint-" + item.ID
	return core.Show{
		When: func() bool {
			return state.keyHintHeld.Get() && keyHintDigitForRow(index-state.keyHintFirst.Get()) != ""
		},
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				Style: core.Style{
					Width: core.Pt(historyRowIconSize), Height: core.Pt(historyRowIconSize),
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
				},
				Children: []core.Node{keyHintBadge(cx, rowKeyHint, func() string {
					return keyHintDigitForRow(index - state.keyHintFirst.Get())
				}, badgeTestID)},
			}
		},
		Else: func(*core.Scope) core.Node { return source },
	}
}

func historyRowColumn(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, tokens []string, dark bool) []core.Node {
	children := []core.Node{historyRowContentBlock(cx, state, item, display, tokens, dark)}
	if detail := strings.TrimSpace(item.Detail); detail != "" {
		children = append(children, highlightRowText(
			detail, tokens, dark, 1,
			core.Style{FontSize: 11, LineHeight: 14},
			historyRowInkStyle(cx, state, item.ID, func(p historyRowPalette) core.Color { return p.detail }),
		))
	}
	return children
}

// historyRowContentBlock reveals the original content while a note row is
// hovered, mirroring the macOS hover reveal, without remounting the row card.
func historyRowContentBlock(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, tokens []string, dark bool) core.Node {
	if strings.TrimSpace(item.Note) == "" || !display.ShowOriginal {
		return historyRowContent(cx, state, item, display, false, tokens, dark)
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		return historyRowContent(cx, state, item, display, state.hoveredID.Get() == item.ID, tokens, dark)
	})
}

func historyRowContent(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, reveal bool, tokens []string, dark bool) core.Node {
	note := strings.TrimSpace(item.Note)
	noteMode := note != "" && display.ShowOriginal && !reveal
	if noteMode {
		return historyRowNote(cx, state, item, display, tokens, dark)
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
		return historyFileRows(cx, state, item.ID, files, tokens, dark)
	}
	if note != "" && !(display.ShowOriginal && reveal) {
		return historyRowNote(cx, state, item, display, tokens, dark)
	}
	return historyRowText(cx, state, item, display, tokens, dark)
}

func historyRowTitleStyle(kind string) core.Style {
	weight := ui.Semibold
	if kind == "text" {
		weight = ui.Regular
	}
	return core.Style{FontSize: 13, LineHeight: 16, FontWeight: weight}
}

func historyRowNote(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, tokens []string, dark bool) core.Node {
	title := i18n.T(i18n.NoteDetailPrefix) + strings.TrimSpace(item.Note)
	return core.View{
		Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
		Children: []core.Node{highlightRowText(
			title, tokens, dark, max(display.TextMaxLines, 1),
			historyRowTitleStyle(item.Kind),
			historyRowInkStyle(cx, state, item.ID, func(p historyRowPalette) core.Color { return p.title }),
		)},
	}
}

func historyRowText(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, tokens []string, dark bool) core.Node {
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
	titleInk := historyRowInkStyle(cx, state, item.ID, func(p historyRowPalette) core.Color { return p.title })
	var titleNode core.Node = highlightRowText(title, tokens, dark, titleMax, titleStyle, titleInk)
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
				highlightRowText(title, tokens, dark, titleMax, titleStyle, titleInk),
			},
		}
	}
	texts := []core.Node{titleNode}
	if preview != "" {
		texts = append(texts, highlightRowText(
			preview, tokens, dark, min(display.TextMaxLines-1, 4),
			core.Style{FontSize: 12, LineHeight: 15},
			historyRowInkStyle(cx, state, item.ID, func(p historyRowPalette) core.Color { return p.preview }),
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
