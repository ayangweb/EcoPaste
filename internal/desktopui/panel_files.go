package desktopui

import (
	"strconv"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	maxRowFiles              = 5
	rowFileIconSize          = 16
	rowFileHeight            = 20
	previewFileIconSize      = 40
	previewFileRowHeight     = 44
	previewFileRowSpacing    = 10
	previewFileIconGap       = 12
	previewFileNameDetailGap = 2
)

func fileKindSymbol(file presentation.HistoryFile) *kubai.Symbol {
	switch {
	case file.IsDir:
		return kubai.Folder()
	case file.IsImage:
		return kubai.Image()
	default:
		return kubai.File()
	}
}

func fileIconView(cx *core.Scope, file presentation.HistoryFile, size core.Points) core.Node {
	colors := ui.ColorsOf(cx)
	fallback := kubai.Icon{Symbol: fileKindSymbol(file), Size: size * 0.86, Color: colors.Muted()}
	if file.IconPath != "" {
		return ui.Image{
			Source:      core.ImageSource{URI: fileURI(file.IconPath)},
			ResizeMode:  core.Contain,
			AspectRatio: 1,
			Style:       core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.NoShrink},
			Placeholder: fallback,
		}
	}
	return core.View{
		Style: core.Style{
			Width: core.Pt(size), Height: core.Pt(size),
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
		},
		Children: []core.Node{fallback},
	}
}

func fileLabelColor(colors ui.Colors, file presentation.HistoryFile) core.Color {
	if file.Missing {
		return colors.Muted()
	}
	return colors.Text()
}

func historyFileRows(cx *core.Scope, state *panelState, itemID string, files []presentation.HistoryFile, tokens []string, dark bool) core.Node {
	count := min(len(files), maxRowFiles)
	rows := make([]core.Node, 0, count)
	for _, file := range files[:count] {
		decoration := core.TextDecorationNone
		if file.Missing {
			decoration = core.TextDecorationLineThrough
		}
		missing := file.Missing
		rows = append(rows, core.View{
			Style: core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6,
				MinHeight: core.Pt(rowFileHeight), MinWidth: core.Pt(0),
			},
			Children: []core.Node{
				fileIconView(cx, file, rowFileIconSize),
				highlightRowText(
					file.Name, tokens, dark, 1,
					core.Style{
						FontSize: 12, LineHeight: 15,
						TextDecoration: decoration, FlexShrink: core.Shrink(1),
					},
					historyRowInkStyle(cx, state, itemID, func(p historyRowPalette) core.Color {
						if missing {
							return p.missingFile
						}
						return p.file
					}),
				),
			},
		})
	}
	return core.View{Style: core.Style{Gap: 2, MinWidth: core.Pt(0)}, Children: rows}
}

func previewFileList(cx *core.Scope, list *presentation.FilePreviewList) core.Node {
	colors := ui.ColorsOf(cx)
	children := make([]core.Node, 0, len(list.Files)+1)
	for index, file := range list.Files {
		detail := strings.TrimSpace(file.Detail)
		if detail == "" && file.Missing {
			detail = i18n.T(i18n.FileMissing)
		}
		decoration := core.TextDecorationNone
		if file.Missing {
			decoration = core.TextDecorationLineThrough
		}
		texts := []core.Node{
			core.Text{
				Content:  file.Name,
				MaxLines: 1,
				Style: core.Style{
					FontSize: previewTextFontSize, Color: fileLabelColor(colors, file), TextDecoration: decoration,
				},
			},
		}
		if detail != "" {
			texts = append(texts, core.Text{
				Content:  detail,
				MaxLines: 1,
				Style:    core.Style{FontSize: previewMetaFontSize, Color: colors.Muted()},
			})
		}
		var row core.Node = core.View{
			Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: previewFileIconGap, Height: core.Pt(previewFileRowHeight)},
			TestID: "preview-file-row-" + strconv.Itoa(index),
			Children: []core.Node{
				fileIconView(cx, file, previewFileIconSize),
				core.View{
					Style:    core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: previewFileNameDetailGap},
					Children: texts,
				},
			},
		}
		if file.Path != "" {
			row = ui.Tooltip{Text: file.Path, Placement: core.PlaceBottom, Trigger: row}
		}
		children = append(children, row)
	}
	if note := strings.TrimSpace(list.Note); note != "" {
		children = append(children, core.Text{
			Content:  note,
			MaxLines: 1,
			Style:    core.Style{FontSize: previewMetaFontSize, LineHeight: previewMetaHeight, Color: colors.Muted()},
		})
	}
	return core.View{
		Style:    core.Style{Gap: previewFileRowSpacing},
		Children: children,
	}
}
