package desktopui

import (
	"strconv"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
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

func panelDisplay(model Model) presentation.PanelDisplay {
	display := presentation.PanelDisplay{
		TextMaxLines:   defaultTextMaxLines,
		ImageMaxHeight: defaultImageMaxHeight,
		FileMaxCount:   defaultFileMaxCount,
		NoteDisplay:    settings.NoteDisplayHover,
	}
	if model.History == nil {
		return display
	}
	got := model.History.PanelOptions().Display
	if got.TextMaxLines > 0 {
		display.TextMaxLines = got.TextMaxLines
	}
	if got.ImageMaxHeight > 0 {
		display.ImageMaxHeight = got.ImageMaxHeight
	}
	if got.FileMaxCount > 0 {
		display.FileMaxCount = got.FileMaxCount
	}
	display.NoteDisplay = got.NoteDisplay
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
		selected := state.checked(id)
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
			mods := event.Modifiers
			if state.multi.Active() || mods.Shift || mods.Control || mods.Platform {
				if event.Clicks < 2 {
					state.selectMultiple(listRow.Index(), mods.Shift, mods.Control || mods.Platform)
				}
				return
			}
			state.clickRow(item.ID, event.Clicks)
		},
		OnAuxClick: func(event core.AuxClickEvent) {
			if event.Button != core.MouseButtonMiddle {
				return
			}
			event.StopPropagation()
			state.middleClickRow(item.ID)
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
// the row content without drawing any focus outline. Keyboard focus on an
// unchecked row reuses the neutral hover fill instead of adding a border.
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
			dark := cx.Dark()
			if state.checked(id) {
				return core.Style{Background: historyRowSelectionColor(dark), Opacity: core.Alpha(1)}
			}
			focused := state.selecting() && state.selectedID.Get() == id && state.showMultiFocus()
			if focused && state.hoveredID.Get() != id {
				return core.Style{Background: historyRowFocusLayerColor(dark), Opacity: core.Alpha(1)}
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
		OnOpenChange: state.popupKeys(cx, "", func(open bool, _ base.Reason) {
			if !open {
				return
			}
			if state.selecting() {
				if state.multi.Position(item.ID) == 0 {
					if index, ok := state.rowPosition(item.ID); ok {
						state.selectMultipleFocus(index, false, false, false)
					}
				}
				return
			}
			if state.multi.Position(item.ID) == 0 {
				state.selectRow(item.ID)
			}
		}),
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node { return core.Group(historyRowMenu(cx, state, item)) })},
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
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if !state.selecting() {
			return source
		}
		dark := cx.Dark()
		position := state.multi.Position(item.ID)
		var badge core.Node
		if position > 0 {
			fontSize := presentation.SelectionBadgeFontSize(position)
			badge = core.View{
				TestID: "history-row-badge-" + item.ID,
				Style: core.Style{
					Width: core.Pt(historyRowSelectionBadgeSize), Height: core.Pt(historyRowSelectionBadgeSize),
					CornerRadius: historyRowSelectionBadgeSize / 2,
					Background:   colors.Now().OnAccent,
					AlignItems:   core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
				},
				Children: []core.Node{core.Text{
					Content: strconv.Itoa(position), MaxLines: 1,
					Style: core.Style{
						Color: historyRowSelectionColor(dark), FontSize: core.Points(fontSize),
						FontWeight: ui.Semibold, LineHeight: core.Points(fontSize + 1),
					},
				}},
			}
		} else {
			badge = core.View{
				TestID: "history-row-badge-" + item.ID,
				Style: core.Style{
					Width: core.Pt(historyRowSelectionBadgeSize), Height: core.Pt(historyRowSelectionBadgeSize),
					CornerRadius: historyRowSelectionBadgeSize / 2,
					BorderWidth:  historyRowSelectionBadgeStroke, BorderColor: panelSecondaryInk(colors.Now(), dark),
					FlexShrink: core.NoShrink,
				},
			}
		}
		return core.View{
			Style: core.Style{
				Width: core.Pt(historyRowIconSize), Height: core.Pt(historyRowIconSize),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
			},
			Children: []core.Node{badge},
		}
	})
}

func historyRowColumn(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, dark bool) []core.Node {
	content := historyRowContentBlock(cx, state, item, display, dark)
	if display.NoteDisplay == settings.NoteDisplayBoth && strings.TrimSpace(item.Note) != "" {
		content = core.View{
			Style: core.Style{MinWidth: core.Pt(0), Gap: 4},
			Children: []core.Node{content, core.View{
				TestID: "history-row-note-" + item.ID,
				Style:  core.Style{MinWidth: core.Pt(0)},
				Children: []core.Node{highlightRowText(
					state, presentation.HistoryNotePreview(item.Note), dark, 1,
					core.Style{FontSize: 12, LineHeight: 15, WhiteSpace: core.WhiteSpaceNoWrap, TextOverflow: core.EllipsizeTail},
					historyRowInkStyle(cx, state, item.ID, historyRowInkPreview),
				)},
			}},
		}
	}
	children := []core.Node{content}
	if detail := strings.TrimSpace(item.Detail); detail != "" {
		children = append(children, highlightRowText(
			state, detail, dark, 1,
			core.Style{FontSize: 11, LineHeight: 14},
			historyRowInkStyle(cx, state, item.ID, historyRowInkDetail),
		))
	}
	return children
}

// historyRowContentBlock reveals the original content while a note row is
// hovered, mirroring the macOS hover reveal, without remounting the row card.
func historyRowContentBlock(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, dark bool) core.Node {
	if display.NoteDisplay != settings.NoteDisplayHover || strings.TrimSpace(item.Note) == "" {
		return historyRowContent(cx, state, item, display, false, dark)
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		return historyRowContent(cx, state, item, display, state.hoveredID.Get() == item.ID, dark)
	})
}

func historyRowContent(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, reveal bool, dark bool) core.Node {
	if presentation.HistoryNoteReplacesContent(item.Note, display.NoteDisplay, reveal) {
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
