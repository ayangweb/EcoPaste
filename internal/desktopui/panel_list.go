package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func panelListArea(cx *core.Scope, state *panelState) core.Node {
	return core.View{
		Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Position: core.Relative},
		Children: []core.Node{
			panelList(cx, state),
			panelPreviewOverlay(cx, state),
		},
	}
}

func panelList(cx *core.Scope, state *panelState) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		rows := state.rows.Get()
		colors := ui.ColorsOf(cx)
		_list := ui.List{
			Count:         func() int { return len(rows) },
			Key:           func(i int) any { return rows[i].ID },
			EstimatedSize: 62,
			Gap:           2,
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
			OnActivate: func(i int) {
				if i < 0 || i >= len(rows) || state.model.ReadOnly {
					return
				}
				state.selectRow(rows[i].ID)
				state.pasteItem()
			},
			RowLabel: func(i int) string { return rows[i].Title },
			Row: func(cx *core.Scope, row core.ListRow) core.Node {
				index := row.Index()
				if index < 0 || index >= len(rows) {
					return core.View{}
				}
				return historyRowPressable(cx, state, rows[index])
			},
			Empty: panelEmptyState(cx, state),
			Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0)},
			ListStyle: core.Style{
				Padding: core.Edges{Left: 10, Right: 10, Top: 4, Bottom: 8},
			},
			RowStyleFunc: func() core.Style {
				c := ui.ColorsOf(cx).Now()
				return core.Style{
					MinHeight:    core.Pt(60),
					Padding:      core.Symmetric(8, 10),
					Gap:          11,
					CornerRadius: 10,
					BorderCurve:  core.BorderCurveContinuous,
					Hover:        &core.Style{Background: ui.Alpha(c.Text, 0.045)},
					Selected:     &core.Style{Background: ui.Alpha(c.Accent, 0.14)},
					Focus:        &core.Style{OutlineWidth: 2, OutlineColor: c.Accent, OutlineOffset: -2},
				}
			},
			RowStyle: core.Style{Hover: &core.Style{Background: ui.Alpha(colors.Text(), 0.045)}},
		}
		return core.View{
			Ref:      state.listAreaRef,
			Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
			Children: []core.Node{_list},
		}
	})
}

func historyRow(cx *core.Scope, item presentation.HistoryRow) core.Node {
	colors := ui.ColorsOf(cx)
	dark := cx.Env().Dark()
	title := strings.TrimSpace(item.Title)
	if title == "" {
		title = i18n.T(i18n.PanelEmpty)
	}
	note := strings.TrimSpace(item.Note)
	if note != "" {
		title = i18n.T(i18n.NoteDetailPrefix) + note
	}
	var leading core.Node
	showImage := note == "" && item.ImagePath != "" && (item.Kind == "image" || (item.Kind == "files" && len(item.Files) == 1))
	if showImage {
		placeholderSymbol := kindSymbol(item.Kind, item.SubKind)
		placeholderTint := kindTint(item.Kind, item.SubKind)
		if item.Kind == "files" && len(item.Files) == 1 {
			placeholderSymbol = func() *kubai.Symbol { return fileKindSymbol(item.Files[0]) }
			placeholderTint = func(bool) core.Color { return colors.Muted() }
		}
		leading = ui.Image{
			Source:      core.ImageSource{URI: fileURI(item.ImagePath)},
			AspectRatio: 1,
			Style:       core.Style{Width: core.Pt(36), Height: core.Pt(36), CornerRadius: 8, BorderCurve: core.BorderCurveContinuous, FlexShrink: core.NoShrink},
			Placeholder: trimmedTile(placeholderSymbol, placeholderTint, dark, 32),
		}
	} else if item.SourceIconPath != "" {
		leading = sourceAppIconWell(item.SourceIconPath, kubai.Icon{
			Symbol: kindSymbol(item.Kind, item.SubKind)(),
			Size:   19,
			Color:  kindTint(item.Kind, item.SubKind)(dark),
		}, 34)
	} else {
		leading = trimmedTile(kindSymbol(item.Kind, item.SubKind), kindTint(item.Kind, item.SubKind), dark, 34)
	}

	var texts []core.Node
	showFileRows := note == "" && item.Kind == "files" && len(item.Files) > 0 && !showImage
	if note != "" {
		texts = append(texts, core.Text{
			Content:  title,
			MaxLines: 3,
			Style:    core.Style{FontSize: 13, FontWeight: ui.Medium, Color: colors.Text()},
		})
	} else if showFileRows {
		texts = append(texts, historyFileRows(cx, item.Files))
	} else {
		texts = append(texts, core.Text{
			Content:  title,
			MaxLines: 1,
			Style:    core.Style{FontSize: 13, FontWeight: ui.Medium, Color: colors.Text()},
		})
		preview := strings.TrimSpace(item.Preview)
		if preview == "" {
			preview = strings.TrimSpace(item.Note)
		}
		if preview != "" && preview != title {
			texts = append(texts, core.Text{
				Content:  preview,
				MaxLines: 2,
				Style:    core.Style{FontSize: 12, LineHeight: 16, Color: colors.Muted()},
			})
		}
	}
	if detail := strings.TrimSpace(item.Detail); detail != "" {
		texts = append(texts, core.Text{
			Content:  detail,
			MaxLines: 1,
			Style:    core.Style{FontSize: 11, Color: colors.Faint()},
		})
	}

	var marks []core.Node
	if item.Favorite {
		marks = append(marks, ui.Icon(iconStarFilled, 15, func() core.Color { return starTint(dark) }))
	}
	if item.Pinned {
		marks = append(marks, ui.Icon(iconPinFilled, 15, colors.Accent))
	}
	children := []core.Node{
		leading,
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 1}, Children: texts},
	}
	if len(marks) > 0 {
		children = append(children, core.View{
			Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, FlexShrink: core.NoShrink},
			Children: marks,
		})
	}
	return core.View{
		Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Width: core.Pct(100), MinWidth: core.Pt(0)},
		Children: children,
	}
}

// sourceAppIconWell shows the source application's icon in a rounded well,
// keeping the kind icon as its loading and failure fallback.
func sourceAppIconWell(path string, fallback core.Node, size core.Points) core.Node {
	return ui.Image{
		Source:      core.ImageSource{URI: fileURI(path)},
		ResizeMode:  core.Contain,
		AspectRatio: 1,
		Style:       core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: 8, BorderCurve: core.BorderCurveContinuous, FlexShrink: core.NoShrink},
		Placeholder: fallback,
	}
}

func panelEmptyState(cx *core.Scope, state *panelState) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		i18n.Watch(cx)
		colors := ui.ColorsOf(cx)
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
			icon = kubai.Folders
			title = i18n.Tf(i18n.PanelEmptyGroupFilter, filterTypeName(state.filter.Get()))
			detail = i18n.T(i18n.PanelEmptyGroupFilterDetail)
		case state.groupID.Get() != "":
			icon = kubai.Folders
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
			trimmedTile(icon, neutralTint, cx.Env().Dark(), 52),
			core.Text{Content: title, Style: core.Style{FontSize: 14, FontWeight: ui.Medium, Color: colors.Text(), TextAlign: core.TextAlignCenter}, MaxLines: 2},
		}
		if detail != "" {
			children = append(children, core.Text{
				Content:  detail,
				MaxLines: 3,
				Style:    core.Style{FontSize: 12, LineHeight: 17, Color: colors.Muted(), TextAlign: core.TextAlignCenter},
			})
		}
		return core.View{
			Style: core.Style{
				FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Padding: core.Symmetric(24, 32), Gap: 10, MinHeight: core.Pt(220),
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
		return kubai.Folders, i18n.T(i18n.PanelEmptyFiles), i18n.T(i18n.PanelEmptyFilesDetail)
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
