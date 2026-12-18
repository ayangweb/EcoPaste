package desktopui

import (
	"math"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	previewTitleFontSize  = 13
	previewMetaFontSize   = 11
	previewMetaHeight     = 15
	previewHeaderGap      = 3
	previewContentGap     = 10
	previewTextFontSize   = 13
	previewTextLineHeight = 19

	previewCardPadding = 14
	previewCardBorder  = 1
	previewImageRadius = 8
	// The preview floats in a popover anchored to the selected row, mirroring
	// macOS's NSPopover on the row's right edge: default text/file width and
	// height range, with a tighter cap near short screen edges.
	previewPopoverWidth  = 380
	previewPopoverMargin = 8
	// The gap clears the row's trailing inset and the panel surface edge so the
	// popover floats beside the panel as macOS's arrowed popover body does.
	previewPopoverOffset  = 14
	previewScreenMargin   = 72
	previewCardMinHeight  = 92
	previewCardMaxHeight  = 460
	previewImageMinHeight = 180
	previewImageMaxHeight = 280
	previewImageMaxWidth  = previewPopoverWidth - 2*previewCardBorder - 2*previewCardPadding
)

func panelPreviewOverlay(cx *core.Scope, state *panelState) core.Node {
	return core.Show{
		When: func() bool { return state.previewOpen.Get() && state.selectedID.Get() != "" },
		Then: func(cx *core.Scope) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node {
				i18n.Watch(cx)
				colors := ui.ColorsOf(cx)
				dark := cx.Env().Dark()
				value := state.preview.Get()
				item, hasItem := state.selectedItem()
				if !value.Enabled {
					return previewCard(cx, state,
						core.View{
							Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 10},
							Children: []core.Node{
								kubai.Icon{Symbol: kubai.Loader(), Size: 28, Color: colors.Muted()},
								ui.Text(i18n.T(i18n.PanelLoading), 13, ui.Regular, colors.Muted),
							},
						},
					)
				}
				kind := value.Kind
				subKind := item.SubKind
				if kind == "" && hasItem {
					kind = item.Kind
				}
				headerIcon := trimmedTile(kindSymbol(kind, subKind), kindTint(kind, subKind), dark, 32)
				if hasItem && item.SourceAppIcon != "" {
					headerIcon = sourceAppIconWell(item.SourceAppIcon, kubai.Icon{
						Symbol: kindSymbol(kind, subKind)(),
						Size:   18,
						Color:  kindTint(kind, subKind)(dark),
					}, 32)
				}
				header := core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, FlexShrink: core.NoShrink},
					Children: []core.Node{
						headerIcon,
						core.View{
							Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: previewHeaderGap},
							Children: []core.Node{
								core.Text{Content: value.Title, MaxLines: 1, Style: core.Style{FontSize: previewTitleFontSize, FontWeight: ui.Bold, Color: colors.Text()}},
								core.Show{When: func() bool { return value.Meta != "" }, Then: func(*core.Scope) core.Node {
									return core.Text{Content: value.Meta, MaxLines: 1, Style: core.Style{FontSize: previewMetaFontSize, LineHeight: previewMetaHeight, Color: colors.Muted()}}
								}},
							},
						},
						panelIconButton(cx, iconButtonSpec{
							icon:    iconX,
							label:   func() string { return i18n.T(i18n.PanelShortcutClose) },
							testID:  "history-preview-close",
							tint:    func() core.Color { return colors.Muted() },
							onPress: func() { state.closePreview() },
						}),
					},
				}
				children := []core.Node{header}
				if !state.model.ReadOnly && hasItem {
					children = append(children, previewActions(cx, state, item, value))
				}
				children = append(children, previewBody(cx, state, value))
				return previewCard(cx, state, children...)
			})
		},
	}
}

func previewCard(cx *core.Scope, state *panelState, children ...core.Node) core.Node {
	anchorOff := state.previewAnchorOff.Get()
	pointerEvents := core.PointerEventsOn
	if anchorOff {
		// Keep the overlay mounted so core keeps tracking the anchor, but drop
		// its content so the invisible popup lets presses through to the panel.
		pointerEvents = core.PointerEventsNone
		children = nil
	}
	return core.Overlay{
		AnchorFunc:     func() *core.Ref { return state.rowRef(state.selectedID.Get()) },
		Placement:      core.PlaceRight,
		Align:          core.AlignCenter,
		Offset:         previewPopoverOffset,
		Margin:         previewPopoverMargin,
		HoldToRoom:     true,
		PointerEvents:  pointerEvents,
		OnPressOutside: func(core.Point) { state.closePreview() },
		OnPosition:     func(pos core.OverlayPosition) { state.reportPreviewAnchor(pos.AnchorHidden) },
		Ref:            state.previewRef,
		TestID:         "history-preview",
		Role:           core.RoleDialog,
		LabelFunc: func() string {
			if title := state.preview.Get().Title; title != "" {
				return title
			}
			return i18n.T(i18n.PanelShortcutPreview)
		},
		Focusable: func() bool { return true },
		Style: core.Style{
			Width:        core.Pt(previewPopoverWidth),
			Padding:      core.All(previewCardPadding),
			Gap:          10,
			CornerRadius: 12,
			BorderCurve:  core.BorderCurveContinuous,
			BorderWidth:  previewCardBorder,
			MinHeight:    core.Pt(previewCardMinHeight),
			MaxHeight:    core.Pt(core.Points(previewPopoverMaxHeight(cx))),
		},
		StyleFunc: func() core.Style {
			style := core.Style{
				CornerRadius: 12,
				BorderCurve:  core.BorderCurveContinuous,
				BorderWidth:  previewCardBorder,
				Color:        ui.ColorsOf(cx).Text(),
			}
			if anchorOff {
				style.Opacity = core.Alpha(0)
			}
			return ui.FinOf(cx).Menu().Over(style)
		},
		Children: children,
	}
}

// reportPreviewAnchor hides the popover while the selected row scrolls out of
// sight, keeping the preview session so it returns when the row is back in
// view, as macOS does with its preview popover.
func (s *panelState) reportPreviewAnchor(hidden bool) {
	if s.previewAnchorOff == nil || s.previewAnchorOff.Get() == hidden {
		return
	}
	if hidden {
		s.clearPreviewSelection()
	}
	s.scope.Post(func() {
		if s.previewAnchorOff.Get() != hidden {
			s.previewAnchorOff.Set(hidden)
		}
	})
}

// previewPopoverMaxHeight keeps the popover inside the display's work area
// like macOS's maxPreviewHeight, leaving room for the anchor row and taskbar.
func previewPopoverMaxHeight(cx *core.Scope) float64 {
	display := cx.Env().Display()
	return previewPopoverMaxHeightFor(float64(display.VisibleFrame.Size.Height))
}

func previewPopoverMaxHeightFor(visibleHeight float64) float64 {
	limit := float64(previewCardMaxHeight)
	if visibleHeight > 0 {
		if available := visibleHeight - previewScreenMargin; available < limit {
			limit = available
		}
	}
	return math.Min(math.Max(limit, previewImageMinHeight), previewCardMaxHeight)
}

func previewActions(cx *core.Scope, state *panelState, item presentation.HistoryItem, value presentation.HistoryPreview) core.Node {
	disabled := func() bool { return state.selectedID.Get() == "" }
	var actions []core.Node
	actions = append(actions,
		pillButton(cx, pillButtonSpec{
			icon:     functionalPillIcon(iconClipboard),
			text:     func() string { return i18n.T(i18n.MenuPaste) },
			testID:   "history-paste",
			variant:  pillAccent,
			disabled: disabled,
			onPress:  state.pasteItem,
		}),
		pillButton(cx, pillButtonSpec{
			icon:     functionalPillIcon(iconCopy),
			text:     func() string { return i18n.T(i18n.MenuCopy) },
			testID:   "history-copy",
			variant:  pillBordered,
			disabled: disabled,
			onPress:  func() { state.copyItem(false) },
		}),
	)
	if value.Kind == "text" {
		actions = append(actions, pillButton(cx, pillButtonSpec{
			icon:     functionalPillIcon(iconFileText),
			text:     func() string { return i18n.T(i18n.MenuCopyPlain) },
			testID:   "history-copy-plain",
			variant:  pillGhost,
			disabled: disabled,
			onPress:  func() { state.copyItem(true) },
		}))
	}
	noteAction := func() string {
		if strings.TrimSpace(item.Note) != "" {
			return i18n.T(i18n.MenuEditNote)
		}
		return i18n.T(i18n.MenuAddNote)
	}
	actions = append(actions, pillButton(cx, pillButtonSpec{
		icon:     functionalPillIcon(iconNote),
		text:     noteAction,
		testID:   "history-note",
		variant:  pillGhost,
		disabled: disabled,
		onPress:  state.openNoteEditor,
	}))
	favText := func() string {
		if item.Favorite {
			return i18n.T(i18n.MenuUnfavorite)
		}
		return i18n.T(i18n.MenuFavorite)
	}
	pinText := func() string {
		if item.Pinned {
			return i18n.T(i18n.MenuUnpin)
		}
		return i18n.T(i18n.MenuPin)
	}
	favoriteIcon := iconStar
	if item.Favorite {
		favoriteIcon = iconStarFilled
	}
	pinIcon := iconPin
	if item.Pinned {
		pinIcon = iconPinFilled
	}
	actions = append(actions,
		pillButton(cx, pillButtonSpec{
			icon:     functionalPillIcon(favoriteIcon),
			text:     favText,
			testID:   "history-favorite",
			variant:  pillGhost,
			selected: func() bool { return item.Favorite },
			disabled: disabled,
			onPress:  func() { state.toggle(true) },
		}),
		pillButton(cx, pillButtonSpec{
			icon:     functionalPillIcon(pinIcon),
			text:     pinText,
			testID:   "history-pin",
			variant:  pillGhost,
			selected: func() bool { return item.Pinned },
			disabled: disabled,
			onPress:  func() { state.toggle(false) },
		}),
		pillButton(cx, pillButtonSpec{
			icon:     functionalPillIcon(iconTrash),
			text:     func() string { return i18n.T(i18n.CommonDelete) },
			testID:   "history-delete",
			variant:  pillDanger,
			disabled: func() bool { return !item.CanDelete },
			onPress:  state.requestDelete,
		}),
	)
	return core.View{
		Style:    core.Style{Direction: core.Row, Gap: 6, Wrap: core.Wrap, FlexShrink: core.NoShrink},
		Children: actions,
	}
}

type previewImageDimensions struct {
	Path   string
	Width  int
	Height int
}

// previewImageDisplaySize fits an image inside the preview body the way the
// macOS popover does: downscale to the available box, never upscale, and keep
// the natural pixel aspect ratio.
func previewImageDisplaySize(width, height, maxWidth, maxHeight float64) (float64, float64) {
	if width <= 0 || height <= 0 {
		return 0, 0
	}
	scale := math.Min(1, math.Min(maxWidth/width, maxHeight/height))
	return width * scale, height * scale
}

func previewBody(cx *core.Scope, state *panelState, value presentation.HistoryPreview) core.Node {
	if value.ImagePath != "" {
		return previewImage(cx, state, value.ImagePath)
	}
	colors := ui.ColorsOf(cx)
	var children []core.Node
	if value.Kind == "files" && value.FileList != nil && len(value.FileList.Files) > 0 {
		children = append(children, previewFileList(cx, value.FileList))
	} else if node, ok := previewRichText(value, cx.Env().Dark(), colors); ok {
		node.TestID = "history-preview-text"
		children = append(children, previewSelectableText(state, node))
	} else {
		body := value.Text
		if body == "" {
			body = value.RichText
		}
		if body == "" {
			body = value.RichFormat
		}
		if body != "" {
			children = append(children, previewSelectableText(state, core.Text{
				Content:    body,
				Selectable: core.SelectableOn,
				TestID:     "history-preview-text",
				Style:      core.Style{FontSize: previewTextFontSize, LineHeight: previewTextLineHeight, Color: colors.Text()},
			}))
		}
	}
	return ui.ScrollView{
		Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
		Children: []core.Node{core.View{Style: core.Style{Gap: previewContentGap}, Children: children}},
	}
}

// previewRichText renders clipboard HTML or RTF with spans, mirroring the
// macOS attributed preview. It reports false when the markup has no visible
// text so the caller keeps the plain preview text fallback.
func previewRichText(value presentation.HistoryPreview, dark bool, colors ui.Colors) (core.Text, bool) {
	if value.RichText == "" {
		return core.Text{}, false
	}
	format := strings.ToLower(strings.TrimSpace(value.RichFormat))
	if format != "html" && format != "rtf" {
		return core.Text{}, false
	}
	spans := richPreviewSpans(format, value.RichText, dark, colors.Text(), colors.Accent())
	if len(spans) == 0 {
		return core.Text{}, false
	}
	var body strings.Builder
	for _, span := range spans {
		body.WriteString(span.Content)
	}
	return core.Text{
		Content:    body.String(),
		Spans:      spans,
		Selectable: core.SelectableOn,
		Style: core.Style{
			FontSize:           previewTextFontSize,
			LineHeightMultiple: previewRichLineHeight,
			Color:              colors.Text(),
		},
	}, true
}

func previewImage(cx *core.Scope, state *panelState, path string) core.Node {
	maxWidth, maxHeight := float64(previewImageMaxWidth), float64(previewImageMaxHeight)
	if viewport := state.previewViewport.Get(); viewport.Width > 0 && viewport.Height > 0 {
		maxWidth = math.Min(maxWidth, float64(viewport.Width))
		maxHeight = float64(viewport.Height)
	}
	width, height := previewImageDisplaySize(maxWidth, maxWidth/1.5, maxWidth, maxHeight)
	loaded := state.previewImage.Get()
	if loaded.Path == path && loaded.Width > 0 && loaded.Height > 0 {
		width, height = previewImageDisplaySize(
			float64(loaded.Width), float64(loaded.Height), maxWidth, maxHeight,
		)
	}
	return core.View{
		TestID: "history-preview-image-viewport",
		Style: core.Style{
			FlexGrow:       1,
			Width:          core.Pct(100),
			MinHeight:      core.Pt(0),
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		},
		OnLayout: func(bounds core.Bounds) { state.reportPreviewViewport(bounds.Size) },
		Children: []core.Node{core.View{
			TestID: "history-preview-image-box",
			Style: core.Style{
				Width:      core.Pt(core.Points(width)),
				Height:     core.Pt(core.Points(height)),
				FlexShrink: core.NoShrink,
			},
			Children: []core.Node{ui.Image{
				Source:      core.ImageSource{URI: fileURI(path)},
				ResizeMode:  core.Contain,
				AspectRatio: float32(width / height),
				TestID:      "history-preview-image",
				OnLoad: func(pixels core.Size) {
					if pixels.Width <= 0 || pixels.Height <= 0 {
						return
					}
					dimensions := previewImageDimensions{
						Path:   path,
						Width:  int(math.Round(float64(pixels.Width))),
						Height: int(math.Round(float64(pixels.Height))),
					}
					if state.previewImage.Get() != dimensions {
						state.previewImage.Set(dimensions)
					}
				},
				Style: core.Style{
					Width:        core.Pct(100),
					Height:       core.Pct(100),
					CornerRadius: previewImageRadius,
					BorderCurve:  core.BorderCurveContinuous,
				},
				Placeholder: trimmedTile(kubai.Image, orangeTint, cx.Env().Dark(), 44),
			}},
		}},
	}
}

// reportPreviewViewport lets an image preview scale to the current body area
// like the macOS popover, so wrapped actions or a notice never clip it.
func (s *panelState) reportPreviewViewport(size core.Size) {
	width := core.Points(math.Round(float64(size.Width)))
	height := core.Points(math.Round(float64(size.Height)))
	if width <= 0 || height <= 0 {
		return
	}
	next := core.Size{Width: width, Height: height}
	if next == s.previewReported {
		return
	}
	s.previewReported = next
	s.scope.Post(func() {
		if s.previewViewport.Get() != next {
			s.previewViewport.Set(next)
		}
	})
}

func panelFooter(cx *core.Scope, state *panelState) core.Node {
	count := core.Dynamic(func(cx *core.Scope) core.Node {
		i18n.Watch(cx)
		c := ui.ColorsOf(cx)
		return core.Text{
			ContentFunc: func() string {
				if state.loading.Get() {
					return i18n.T(i18n.PanelLoading)
				}
				return labelCount(state.total.Get())
			},
			MaxLines: 1,
			Style:    core.Style{FontSize: 11},
			StyleFunc: func() core.Style {
				if state.loading.Get() {
					return core.Style{Color: c.Faint()}
				}
				return core.Style{Color: c.Muted()}
			},
		}
	})
	right := core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyEnd,
			FlexGrow: 1, MinWidth: core.Pt(0), Gap: 8,
		},
		Children: []core.Node{panelShortcutHelp(cx, state)},
	}
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter,
			Height: core.Pt(30), Padding: core.Symmetric(0, 14), Gap: 8,
			FlexShrink: core.NoShrink,
		},
		TestID:   "history-footer",
		Children: []core.Node{count, right},
	}
}

// panelAlertCancel keeps Cancel out of the primary accent fill so the dialog
// keeps a single emphasized action, as macOS alerts do.
func panelAlertCancel(testID string, onPress func()) ui.AlertAction {
	return ui.AlertAction{
		TextFunc: func() string { return i18n.T(i18n.CommonCancel) },
		Variant:  ui.ButtonSecondary,
		Role:     core.AlertCancel,
		TestID:   testID,
		OnPress:  onPress,
	}
}

func panelDialogs(cx *core.Scope, state *panelState) core.Node {
	confirmClear := ui.AlertDialog{
		Open: func() bool { return state.clearOpen.Get() },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				state.closeClearConfirm()
				return
			}
			state.clearOpen.Set(true)
		},
		OnClose:         state.restoreSearchFocus,
		TitleFunc:       func() string { return i18n.T(i18n.ClearHistoryTitle) },
		DescriptionFunc: func() string { return i18n.T(i18n.ClearHistoryBody) },
		TestID:          "clear-confirm",
		Actions: []ui.AlertAction{
			panelAlertCancel("clear-cancel", state.closeClearConfirm),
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
			if !open {
				state.closeDeleteConfirm()
				return
			}
			state.deleteOpen.Set(true)
		},
		OnClose:         state.restoreSearchFocus,
		TitleFunc:       func() string { return i18n.T(i18n.DeleteItemTitle) },
		DescriptionFunc: func() string { return i18n.T(i18n.DeleteItemDetail) },
		TestID:          "delete-confirm",
		Actions: []ui.AlertAction{
			panelAlertCancel("delete-cancel", state.closeDeleteConfirm),
			{
				TextFunc: func() string { return i18n.T(i18n.CommonDelete) },
				Variant:  ui.ButtonDanger,
				Role:     core.AlertDestructive,
				TestID:   "delete-confirm-action",
				OnPress:  func() { state.deleteSelected() },
			},
		},
	}
	confirmDeleteGroup := ui.AlertDialog{
		Open: func() bool { return state.groupDeleteOpen.Get() },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				state.closeGroupDeleteConfirm()
				return
			}
			state.groupDeleteOpen.Set(true)
		},
		OnClose: state.restoreSearchFocus,
		TitleFunc: func() string {
			return i18n.Tf(i18n.GroupDeleteTitle, state.groupName(state.groupDeleteID.Get()))
		},
		DescriptionFunc: func() string { return i18n.T(i18n.GroupDeleteBody) },
		TestID:          "group-delete-confirm",
		Actions: []ui.AlertAction{
			panelAlertCancel("group-delete-cancel", state.closeGroupDeleteConfirm),
			{
				TextFunc: func() string { return i18n.T(i18n.CommonDelete) },
				Variant:  ui.ButtonDanger,
				Role:     core.AlertDestructive,
				TestID:   "group-delete-confirm-action",
				OnPress:  func() { state.deleteGroup() },
			},
		},
	}
	noteEditor := ui.Dialog{
		Open: func() bool { return state.noteOpen.Get() },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				state.closeNoteEditor()
			}
		},
		OnClose:         state.restoreSearchFocus,
		TitleFunc:       func() string { return i18n.T(i18n.NoteEditTitle) },
		DescriptionFunc: func() string { return i18n.T(i18n.NoteEditBody) },
		TestID:          "note-editor",
		Children: []core.Node{
			ui.Input{
				Value:     func() string { return state.noteText.Get() },
				OnChange:  func(value string) { state.noteText.Set(value) },
				Multiline: true,
				AutoFocus: true,
				TestID:    "note-editor-input",
				Style:     core.Style{Height: core.Pt(132), MinHeight: core.Pt(132)},
			},
		},
		Footer: []core.Node{
			pillButton(cx, pillButtonSpec{
				text:    func() string { return i18n.T(i18n.CommonCancel) },
				testID:  "note-cancel",
				variant: pillBordered,
				onPress: state.closeNoteEditor,
			}),
			pillButton(cx, pillButtonSpec{
				text:    func() string { return i18n.T(i18n.CommonSave) },
				testID:  "note-save",
				variant: pillAccent,
				onPress: state.saveNote,
			}),
		},
	}
	return core.View{
		Style:    core.Style{Position: core.Absolute, Width: core.Pt(0), Height: core.Pt(0)},
		Children: []core.Node{confirmClear, confirmDelete, confirmDeleteGroup, noteEditor},
	}
}
