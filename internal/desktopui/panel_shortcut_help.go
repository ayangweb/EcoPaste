package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type shortcutHelpItem struct{ label, keys string }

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

func shortcutKeyLabel(cx *core.Scope, action shortcut.Action, keys string) string {
	if action == shortcut.PasteNth {
		return numberRangeLabel(cx)
	}
	return cx.KeyLabel(shortcut.NSGoKey(keys))
}

func shortcutHelpLabel(cx *core.Scope, shortcuts presentation.PanelShortcuts) string {
	title := i18n.T(i18n.PanelShortcutsTitle)
	if !shortcuts.ShortcutHelpEnabled || shortcuts.ShortcutHelp == "" {
		return title
	}
	return title + " (" + shortcutKeyLabel(cx, shortcut.ShortcutHelp, shortcuts.ShortcutHelp) + ")"
}

func shortcutHelpItems(cx *core.Scope, shortcuts presentation.PanelShortcuts) []shortcutHelpItem {
	items := make([]shortcutHelpItem, 0, 23)
	add := func(enabled bool, label string, action shortcut.Action, keys string) {
		if !enabled || keys == "" {
			return
		}
		items = append(items, shortcutHelpItem{label: label, keys: shortcutKeyLabel(cx, action, keys)})
	}
	addFixed := func(enabled bool, label i18n.Key, action shortcut.Action) {
		add(enabled, i18n.T(label), action, shortcut.DefaultKeys(action))
	}
	add(shortcuts.PasteEnabled, i18n.T(i18n.MenuPaste), shortcut.Paste, shortcuts.Paste)
	if shortcuts.PasteNthEnabled {
		items = append(items, shortcutHelpItem{label: i18n.T(i18n.PanelShortcutPasteNth), keys: numberRangeLabel(cx)})
	}
	if shortcuts.PreviewEnabled {
		items = append(items, shortcutHelpItem{label: i18n.T(i18n.PanelShortcutPreview), keys: cx.KeyLabel("space")})
	}
	add(shortcuts.CopyEnabled, i18n.T(i18n.MenuCopy), shortcut.Copy, shortcuts.Copy)
	add(shortcuts.CopyPlainEnabled, i18n.T(i18n.SettingsShortcutCopyPlain), shortcut.CopyPlain, shortcuts.CopyPlain)
	add(shortcuts.EditEnabled, i18n.T(i18n.PanelShortcutEdit), shortcut.Edit, shortcuts.Edit)
	add(shortcuts.OpenEnabled, i18n.T(i18n.PanelShortcutOpen), shortcut.Open, shortcuts.Open)
	add(shortcuts.FavoriteEnabled, i18n.T(i18n.PanelShortcutFavorite), shortcut.Favorite, shortcuts.Favorite)
	add(shortcuts.PinEnabled, i18n.T(i18n.MenuPin), shortcut.Pin, shortcuts.Pin)
	add(shortcuts.NoteEnabled, i18n.T(i18n.PanelShortcutNote), shortcut.Note, shortcuts.Note)
	add(shortcuts.MoveToGroupEnabled, i18n.T(i18n.SettingsShortcutMoveToGroup), shortcut.MoveToGroup, shortcuts.MoveToGroup)
	add(shortcuts.DeleteEnabled, i18n.T(i18n.CommonDelete), shortcut.Delete, shortcuts.Delete)
	add(shortcuts.MoveUpEnabled, i18n.T(i18n.SettingsShortcutMoveUp), shortcut.MoveUp, shortcuts.MoveUp)
	add(shortcuts.MoveDownEnabled, i18n.T(i18n.SettingsShortcutMoveDown), shortcut.MoveDown, shortcuts.MoveDown)
	add(shortcuts.PreviousCollectionEnabled, i18n.T(i18n.SettingsShortcutPreviousCollection), shortcut.PreviousCollection, shortcuts.PreviousCollection)
	add(shortcuts.NextCollectionEnabled, i18n.T(i18n.SettingsShortcutNextCollection), shortcut.NextCollection, shortcuts.NextCollection)
	addFixed(shortcuts.JumpFirstEnabled, i18n.SettingsShortcutJumpFirst, shortcut.JumpFirst)
	addFixed(shortcuts.JumpLastEnabled, i18n.SettingsShortcutJumpLast, shortcut.JumpLast)
	addFixed(shortcuts.PageUpEnabled, i18n.SettingsShortcutPageUp, shortcut.PageUp)
	addFixed(shortcuts.PageDownEnabled, i18n.SettingsShortcutPageDown, shortcut.PageDown)
	add(shortcuts.SearchEnabled, i18n.T(i18n.PanelShortcutSearch), shortcut.Search, shortcuts.Search)
	add(shortcuts.PinWindowEnabled, i18n.T(i18n.PanelPinWindow), shortcut.PinWindow, shortcuts.PinWindow)
	add(shortcuts.NewGroupEnabled, i18n.T(i18n.PanelNewGroup), shortcut.NewGroup, shortcuts.NewGroup)
	add(shortcuts.ShortcutHelpEnabled, i18n.T(i18n.PanelShortcutHelp), shortcut.ShortcutHelp, shortcuts.ShortcutHelp)
	if shortcuts.CloseEnabled {
		items = append(items, shortcutHelpItem{
			label: i18n.T(i18n.PanelShortcutClose),
			keys:  cx.KeyLabel(shortcut.NSGoKey(shortcut.DefaultKeys(shortcut.Close))),
		})
	}
	return items
}

func shortcutHelpRows(cx *core.Scope, shortcuts presentation.PanelShortcuts) []core.Node {
	colors := ui.ColorsOf(cx)
	items := shortcutHelpItems(cx, shortcuts)
	rows := make([]core.Node, 0, len(items)+1)
	rows = append(rows, core.Text{
		Content: func() string { return i18n.T(i18n.PanelShortcutsTitle) }(),
		Style:   core.Style{FontSize: 13, FontWeight: ui.Semibold, Margin: core.Edges{Bottom: 4}},
		StyleFunc: func() core.Style {
			return core.Style{Color: colors.Text()}
		},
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
	return rows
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
// opens, mirroring the macOS panel's shortcut popover while reflecting the
// configured and enabled window shortcuts.
func panelShortcutHelp(cx *core.Scope, state *panelState) core.Node {
	popupRef := new(core.Ref)
	trigger := panelMenuFace(cx, iconButtonSpec{
		icon:     iconKeyboard,
		selected: func() bool { return state.shortcutHelpOpen.Get() },
		testID:   "history-shortcuts-icon",
		size:     26,
	})
	return base.Popover{
		Open:         func() bool { return state.shortcutHelpOpen.Get() },
		OnOpenChange: state.popupKeys(cx, shortcut.ShortcutHelp, func(open bool, _ base.Reason) { state.setShortcutHelpOpen(open) }, state.shortcutHelpOpen.Get),
		OnOpen:       popupRef.Focus,
		OnClose:      state.restoreSearchFocus,
		Placement:    core.PlaceTop,
		Align:        core.AlignEnd,
		Offset:       8,
		Margin:       8,
		Trigger:      trigger,
		LabelFunc:    func() string { return shortcutHelpLabel(cx, state.shortcuts.Get()) },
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
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				shortcuts := state.shortcuts.Get()
				return core.View{
					Ref:       popupRef,
					Focusable: func() bool { return true },
					Style:     core.Style{Direction: core.Column},
					Children:  shortcutHelpRows(cx, shortcuts),
				}
			}),
		},
	}
}
