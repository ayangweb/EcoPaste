package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	historyRowNotePaddingX   = 8
	historyRowNotePaddingY   = 4
	historyRowNoteRadius     = 6
	historyRowNoteIconSize   = 13
	historyRowNoteIconGap    = 6
	historyRowNoteFontSize   = 12
	historyRowNoteLineHeight = 15
)

func historyRowNoteFill(p ui.Palette, dark, selected bool) core.Color {
	if selected {
		return ui.Alpha(p.OnAccent, 0.12)
	}
	alpha := float32(0.045)
	if dark {
		alpha = 0.08
	}
	return ui.Alpha(panelLabelInk(p, dark), alpha)
}

// Notes keep their own visual identity in every display mode. A stable inner
// width makes wrapped notes and the original content measure independently.
func historyRowNote(cx *core.Scope, state *panelState, item presentation.HistoryRow, display presentation.PanelDisplay, dark bool) core.Node {
	fullText := strings.TrimSpace(item.Note)
	text := fullText
	maxLines := max(display.TextMaxLines, 1)
	testID := "history-row-note-replacement-" + item.ID
	if display.NoteDisplay == settings.NoteDisplayBoth {
		text = presentation.HistoryNotePreview(item.Note)
		maxLines = min(maxLines, 2)
		testID = "history-row-note-" + item.ID
	}
	colors := ui.ColorsOf(cx)
	textInk := func() core.Style {
		return core.Style{Color: historyRowInkColor(colors.Now(), cx.Dark(), state.checked(item.ID), historyRowInkTitle)}
	}
	note := core.View{
		TestID: testID,
		Label:  i18n.T(i18n.NoteDetailPrefix) + fullText, Accessible: true,
		Style: core.Style{
			Width: core.Pct(100), MinWidth: core.Pt(0), FlexShrink: core.Shrink(1),
			Direction: core.Row, AlignItems: core.AlignStart, Gap: historyRowNoteIconGap,
			Padding:      core.Symmetric(historyRowNotePaddingY, historyRowNotePaddingX),
			CornerRadius: historyRowNoteRadius, BorderCurve: core.BorderCurveContinuous,
		},
		StyleFunc: func() core.Style {
			return core.Style{Background: historyRowNoteFill(colors.Now(), cx.Dark(), state.checked(item.ID))}
		},
		Children: []core.Node{
			core.Icon{
				TestID: "history-row-note-icon-" + item.ID, SVGFunc: iconNote,
				Style: core.Style{
					Width: core.Pt(historyRowNoteIconSize), Height: core.Pt(historyRowNoteIconSize),
					Margin:     core.Edges{Top: (historyRowNoteLineHeight - historyRowNoteIconSize) / 2},
					FlexShrink: core.NoShrink,
				},
				StyleFunc: func() core.Style {
					p := colors.Now()
					if state.checked(item.ID) {
						return core.Style{Color: ui.Alpha(p.OnAccent, 0.85)}
					}
					return core.Style{Color: panelSecondaryInk(p, cx.Dark())}
				},
			},
			highlightRowText(
				state, text, dark, maxLines,
				core.Style{
					FontSize: historyRowNoteFontSize, FontWeight: ui.Regular, LineHeight: historyRowNoteLineHeight,
					FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0),
					WhiteSpace: core.WhiteSpaceNormal, TextOverflow: core.EllipsizeTail,
				}, textInk,
			),
		},
	}
	if display.NoteDisplay == settings.NoteDisplayHover {
		return note
	}
	open := core.NewSignal(cx, false)
	suppressed := false
	note.OnMouseEnter = func(core.MouseEvent) {
		suppressed = false
		open.Set(false)
	}
	note.OnMouseLeave = func(core.MouseEvent) { open.Set(false) }
	// The list keeps a selected cell mounted offscreen. Dismiss its tooltip
	// on scroll and ignore a pending hover timer until the pointer enters again.
	cx.WatchScroll(func() *core.Ref { return state.listRef }, func(core.ScrollEvent) {
		suppressed = true
		open.Set(false)
	})
	return ui.Tooltip{
		Text: note.Label, Placement: core.PlaceBottom, Trigger: note,
		Open: func() bool { return open.Get() && state.hoveredID.Get() == item.ID },
		OnOpenChange: func(show bool, _ base.Reason) {
			if !show || !suppressed {
				open.Set(show)
			}
		},
		Style: core.Style{Width: core.Pct(100), MinWidth: core.Pt(0)},
	}
}
