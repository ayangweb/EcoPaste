package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type shortcutHelpItem struct {
	label string
	keys  string
}

func (s *panelState) shortcutBlocked() bool {
	return s.shortcutHelpOpen.Get() || s.filterMenuOpen.Get() || s.groupPromptOpen.Get() ||
		s.groupDeleteOpen.Get() || s.clearOpen.Get() || s.deleteOpen.Get() || s.noteOpen.Get()
}

func (s *panelState) setShortcutHelpOpen(open bool) {
	wasOpen := s.shortcutHelpOpen.Get()
	s.shortcutHelpOpen.Set(open)
	if wasOpen && !open {
		s.restoreSearchFocus()
	}
}

func (s *panelState) toggleShortcutHelp() {
	s.setShortcutHelpOpen(!s.shortcutHelpOpen.Get())
}

func (s *panelState) toggleWindowPinned() {
	if s.model.ReadOnly {
		return
	}
	s.pinned.Set(!s.pinned.Get())
}

func bindPanelShortcuts(cx *core.Scope, state *panelState) {
	always := core.KeyOptions{When: core.KeyAlways}

	cx.OnKeyWith("mod+k", always, state.toggleShortcutHelp)
	cx.OnKeyWith("escape", always, func() {
		if state.clearOpen.Get() || state.deleteOpen.Get() || state.noteOpen.Get() || state.groupDeleteOpen.Get() {
			return
		}
		switch {
		case state.filterMenuOpen.Get():
			state.setFilterMenuOpen(false)
		case state.groupPromptOpen.Get():
			state.setGroupPromptOpen(false)
		case state.groupDeleteOpen.Get():
			state.groupDeleteOpen.Set(false)
			state.groupDeleteID.Set("")
		case state.shortcutHelpOpen.Get():
			state.setShortcutHelpOpen(false)
		case state.previewOpen.Get():
			state.closePreview()
		default:
			if state.model.OnHide != nil {
				state.model.OnHide()
			}
		}
	})
	cx.OnKeyWith("mod+f", always, func() {
		if state.shortcutBlocked() {
			return
		}
		state.dismissPreview()
		if state.searchRef != nil {
			state.searchRef.Focus()
		}
	})
	cx.OnKeyWith("mod+p", always, func() {
		if state.shortcutBlocked() {
			return
		}
		state.dismissPreview()
		state.toggleWindowPinned()
	})
	cx.OnKeyWith("mod+d", always, func() {
		if state.shortcutBlocked() || state.model.ReadOnly {
			return
		}
		state.dismissPreview()
		state.toggle(true)
	})
	cx.OnKeyWith("mod+t", always, func() {
		if state.shortcutBlocked() || state.model.ReadOnly {
			return
		}
		state.dismissPreview()
		state.toggle(false)
	})
	cx.OnKeyWith("mod+m", always, func() {
		if state.shortcutBlocked() || state.model.ReadOnly {
			return
		}
		state.dismissPreview()
		state.openNoteEditor()
	})
	cx.OnKeyWith("mod+o", always, func() {
		if state.shortcutBlocked() || state.model.ReadOnly || state.model.History == nil {
			return
		}
		row, ok := state.selectedRow()
		if !ok {
			return
		}
		switch {
		case row.Kind == "files" || row.SubKind == "path":
			state.dismissPreview()
			state.revealItem(row.ID)
		case row.Kind == "text" && (row.SubKind == "url" || row.SubKind == "email"):
			state.dismissPreview()
			state.openItem(row.ID)
		}
	})
	cx.OnKeyWith("mod+n", always, func() {
		if state.shortcutBlocked() || state.model.ReadOnly || state.model.History == nil {
			return
		}
		state.dismissPreview()
		state.openCreateGroup()
	})
	cx.OnKeyWith("mod+c", core.KeyOptions{}, func() {
		if state.shortcutBlocked() {
			return
		}
		if state.copyPreviewSelection() {
			return
		}
		state.dismissPreview()
		state.copyItem(false)
	})
	cx.OnKeyWith("mod+alt+c", core.KeyOptions{}, func() {
		if state.shortcutBlocked() {
			return
		}
		state.dismissPreview()
		plain := false
		if row, ok := state.selectedRow(); ok && row.Kind == "text" {
			plain = true
		}
		state.copyItem(plain)
	})
	cx.OnKeyWith("mod+v", core.KeyOptions{}, func() {
		if state.shortcutBlocked() || state.model.ReadOnly {
			return
		}
		state.dismissPreview()
		state.pasteItem()
	})

	// While the search field owns the keyboard, Up/Down move through the
	// results the way the macOS panel's field forwards them, and Enter
	// pastes through the field's OnSubmit.
	inSearch := core.KeyOptions{
		When: core.KeyAlways, Repeat: true, FocusWithin: state.searchRef,
	}
	cx.OnKeyWith("up", inSearch, func() {
		if !state.shortcutBlocked() {
			state.moveSelection(-1)
		}
	})
	cx.OnKeyWith("down", inSearch, func() {
		if !state.shortcutBlocked() {
			state.moveSelection(1)
		}
	})
	// After a row click drops the search field's focus the panel keeps the
	// macOS table keys without needing a focused control.
	cx.OnKeyWith("up", core.KeyOptions{Repeat: true}, func() {
		if !state.shortcutBlocked() {
			state.moveSelection(-1)
		}
	})
	cx.OnKeyWith("down", core.KeyOptions{Repeat: true}, func() {
		if !state.shortcutBlocked() {
			state.moveSelection(1)
		}
	})
	navigation := core.KeyOptions{Repeat: true}
	cx.OnKeyWith("home", navigation, func() {
		if !state.shortcutBlocked() {
			state.jumpSelection(false)
		}
	})
	cx.OnKeyWith("end", navigation, func() {
		if !state.shortcutBlocked() {
			state.jumpSelection(true)
		}
	})
	cx.OnKeyWith("mod+up", navigation, func() {
		if !state.shortcutBlocked() {
			state.jumpSelection(false)
		}
	})
	cx.OnKeyWith("mod+down", navigation, func() {
		if !state.shortcutBlocked() {
			state.jumpSelection(true)
		}
	})
	cx.OnKeyWith("pageup", navigation, func() {
		if !state.shortcutBlocked() {
			state.pageSelection(-1)
		}
	})
	cx.OnKeyWith("pagedown", navigation, func() {
		if !state.shortcutBlocked() {
			state.pageSelection(1)
		}
	})

	preview := func() {
		if !state.shortcutBlocked() {
			state.togglePreview()
		}
	}
	cx.OnKey("space", preview)
	cx.OnKeyWith("space", core.KeyOptions{When: core.KeyAlways, FocusWithin: state.listAreaRef}, preview)
	cx.OnKey("enter", func() {
		if state.shortcutBlocked() || state.model.ReadOnly {
			return
		}
		state.dismissPreview()
		state.pasteItem()
	})
	cx.OnKeyWith("delete", core.KeyOptions{}, state.deleteSelectedItem)
	cx.OnKeyWith("backspace", core.KeyOptions{}, state.deleteSelectedItem)
	state.keyScope = cx
	state.syncSearchDeleteShortcuts()

	for _, digit := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "0"} {
		digit := digit
		cx.OnKeyWith("mod+"+digit, always, func() {
			if state.shortcutBlocked() || state.model.ReadOnly {
				return
			}
			index := int(digit[0] - '1')
			if digit == "0" {
				index = 9
			}
			state.dismissPreview()
			state.pasteNth(index)
		})
	}
}

// dismissPreview mirrors the macOS preview key contract: item actions close
// the preview before running, while navigation and preview toggling keep it.
// It leaves focus restoration to the action that owns the next surface.
func (s *panelState) dismissPreview() {
	if s.previewOpen.Get() {
		s.clearPreviewSelection()
		s.previewAnchorOff.Set(false)
		s.previewOpen.Set(false)
	}
}

const historyPageRowHeight = 64.0

func (s *panelState) pageSelection(direction int) {
	if len(s.rows.Get()) == 0 {
		return
	}
	page := 1
	if s.listAreaRef != nil {
		if bounds, ok := s.listAreaRef.Bounds(); ok && bounds.Size.Height > 0 {
			page = max(int(float64(bounds.Size.Height)/historyPageRowHeight), 1)
		}
	}
	s.moveSelection(direction * page)
}

func shortcutHelpLabel(cx *core.Scope) string {
	return i18n.T(i18n.PanelShortcutsTitle) + " (" + cx.KeyLabel("mod+k") + ")"
}

func shortcutHelpItems(cx *core.Scope) []shortcutHelpItem {
	return []shortcutHelpItem{
		{i18n.T(i18n.MenuPaste), cx.KeyLabel("enter")},
		{i18n.T(i18n.PanelShortcutPasteNth), numberRangeLabel(cx)},
		{i18n.T(i18n.PanelShortcutPreview), cx.KeyLabel("space")},
		{i18n.T(i18n.MenuCopy), cx.KeyLabel("mod+c")},
		{i18n.T(i18n.PanelShortcutOpen), cx.KeyLabel("mod+o")},
		{i18n.T(i18n.PanelShortcutFavorite), cx.KeyLabel("mod+d")},
		{i18n.T(i18n.MenuPin), cx.KeyLabel("mod+t")},
		{i18n.T(i18n.PanelShortcutNote), cx.KeyLabel("mod+m")},
		{i18n.T(i18n.CommonDelete), cx.KeyLabel("delete")},
		{i18n.T(i18n.PanelShortcutNavigate), cx.KeyLabel("up") + " " + cx.KeyLabel("down")},
		{i18n.T(i18n.PanelShortcutSearch), cx.KeyLabel("mod+f")},
		{i18n.T(i18n.PanelPinWindow), cx.KeyLabel("mod+p")},
		{i18n.T(i18n.PanelNewGroup), cx.KeyLabel("mod+n")},
		{i18n.T(i18n.PanelShortcutClose), cx.KeyLabel("escape")},
	}
}

func numberRangeLabel(cx *core.Scope) string {
	first := cx.KeyLabel("mod+1")
	prefix := strings.TrimSuffix(first, "1")
	if prefix == first {
		return first + "–" + cx.KeyLabel("mod+0")
	}
	return prefix + "1–0"
}

// panelShortcutHelp is the footer keyboard button and the cheat sheet it
// opens, mirroring the macOS panel's shortcut popover.
func panelShortcutHelp(cx *core.Scope, state *panelState) core.Node {
	colors := ui.ColorsOf(cx)
	items := shortcutHelpItems(cx)
	rows := make([]core.Node, 0, len(items)+1)
	rows = append(rows, core.Text{
		ContentFunc: func() string { return i18n.T(i18n.PanelShortcutsTitle) },
		Style:       core.Style{FontSize: 13, FontWeight: ui.Semibold, Margin: core.Edges{Bottom: 4}},
		StyleFunc:   func() core.Style { return core.Style{Color: colors.Text()} },
	})
	for _, item := range items {
		item := item
		rows = append(rows, core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Height: core.Pt(22), Gap: 12},
			Children: []core.Node{
				core.Text{
					Content:  item.label,
					MaxLines: 1,
					Style: core.Style{
						FontSize: 12,
						FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0),
					},
					StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} },
				},
				core.Text{
					Content:   item.keys,
					MaxLines:  1,
					Style:     core.Style{FontSize: 11.5, FlexShrink: core.NoShrink},
					StyleFunc: func() core.Style { return core.Style{Color: colors.Muted()} },
				},
			},
		})
	}
	trigger := panelMenuFace(cx, iconButtonSpec{
		icon:     iconKeyboard,
		selected: func() bool { return state.shortcutHelpOpen.Get() },
		testID:   "history-shortcuts-icon",
		keyHint:  keyHintShortcuts,
		hintHeld: state.keyHintHeld,
		size:     26,
	})
	return base.Popover{
		Open:         func() bool { return state.shortcutHelpOpen.Get() },
		OnOpenChange: func(open bool, _ base.Reason) { state.setShortcutHelpOpen(open) },
		Placement:    core.PlaceTop,
		Align:        core.AlignEnd,
		Offset:       8,
		Margin:       8,
		Trigger:      trigger,
		LabelFunc:    func() string { return shortcutHelpLabel(cx) },
		TestID:       "history-shortcuts",
		PopupStyleFunc: func() core.Style {
			return ui.FinOf(cx).Menu().Over(core.Style{
				Padding:      core.All(12),
				MinWidth:     core.Pt(288),
				MaxWidth:     core.Pt(300),
				CornerRadius: 12,
				BorderWidth:  1,
				Color:        ui.ColorsOf(cx).Text(),
			})
		},
		Children: rows,
	}
}
