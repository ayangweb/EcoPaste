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

// shortcutPrimaryModifier returns the primary shortcut modifier for the
// scope's keyboard platform, which shared tests may simulate as Windows on a
// non-Windows host.
func shortcutPrimaryModifier(cx *core.Scope) string {
	if cx != nil && cx.Env().AppleKeys() {
		return "Command"
	}
	return "Control"
}

// reservedShortcutKeys expands a stored shortcut value into every NSGo key
// reserved by that action, including the built-in default aliases.
func reservedShortcutKeys(cx *core.Scope, action shortcut.Action, values ...string) []string {
	value := ""
	if len(values) > 0 {
		value = values[0]
	}
	if value == "" {
		value = shortcut.DefaultKeys(action)
	}
	reserved := shortcut.ReservedKeysFor(action, value, shortcutPrimaryModifier(cx))
	keys := make([]string, 0, len(reserved))
	for _, key := range reserved {
		if normalized := shortcut.NSGoKey(key); normalized != "" {
			keys = append(keys, normalized)
		}
	}
	return keys
}

// bindPanelShortcuts installs the fixed panel navigation keys, the Escape
// overlay handling, and the configurable window shortcut set.
func bindPanelShortcuts(cx *core.Scope, state *panelState) {
	always := core.KeyOptions{When: core.KeyAlways}
	state.keyScope = cx

	cx.OnKeyWith("escape", always, func() {
		if state.clearOpen.Get() || state.deleteOpen.Get() || state.noteOpen.Get() || state.groupDeleteOpen.Get() {
			return
		}
		switch {
		case state.filterMenuOpen.Get():
			state.setFilterMenuOpen(false)
		case state.groupPromptOpen.Get():
			state.setGroupPromptOpen(false)
		case state.shortcutHelpOpen.Get():
			state.setShortcutHelpOpen(false)
		case state.previewOpen.Get():
			state.closePreview()
		default:
			if !state.shortcuts.Get().CloseEnabled {
				return
			}
			if state.model.OnHide != nil {
				state.model.OnHide()
			}
		}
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

	state.rebindShortcuts()
}

// rebindShortcuts removes the previous window action bindings and installs
// them for the current shortcut configuration.
func (s *panelState) rebindShortcuts() {
	if s.keyScope == nil {
		return
	}
	for _, remove := range s.shortcutRemovers {
		remove()
	}
	s.shortcutRemovers = nil
	s.bindWindowShortcuts(s.keyScope)
	s.syncSearchDeleteShortcuts()
}

func (s *panelState) bindWindowShortcuts(cx *core.Scope) {
	shortcuts := s.shortcuts.Get()
	always := core.KeyOptions{When: core.KeyAlways}
	bind := func(key string, options core.KeyOptions, fn func()) {
		if key == "" {
			return
		}
		s.shortcutRemovers = append(s.shortcutRemovers, cx.OnKeySequenceWith([]string{key}, options, fn))
	}
	bindAction := func(action shortcut.Action, enabled bool, value string, options core.KeyOptions, fn func()) {
		if !enabled {
			return
		}
		for _, key := range reservedShortcutKeys(cx, action, value) {
			bind(key, options, fn)
		}
	}

	bindAction(shortcut.ShortcutHelp, shortcuts.ShortcutHelpEnabled, shortcuts.ShortcutHelp, always, func() {
		s.toggleShortcutHelp()
	})
	bindAction(shortcut.Search, shortcuts.SearchEnabled, shortcuts.Search, always, func() {
		if s.shortcutBlocked() {
			return
		}
		s.dismissPreview()
		if s.searchRef != nil {
			s.searchRef.Focus()
		}
	})
	bindAction(shortcut.PinWindow, shortcuts.PinWindowEnabled, shortcuts.PinWindow, always, func() {
		if s.shortcutBlocked() {
			return
		}
		s.dismissPreview()
		s.toggleWindowPinned()
	})
	bindAction(shortcut.Favorite, shortcuts.FavoriteEnabled, shortcuts.Favorite, always, func() {
		if s.shortcutBlocked() || s.model.ReadOnly {
			return
		}
		s.dismissPreview()
		s.toggle(true)
	})
	bindAction(shortcut.Pin, shortcuts.PinEnabled, shortcuts.Pin, always, func() {
		if s.shortcutBlocked() || s.model.ReadOnly {
			return
		}
		s.dismissPreview()
		s.toggle(false)
	})
	bindAction(shortcut.Note, shortcuts.NoteEnabled, shortcuts.Note, always, func() {
		if s.shortcutBlocked() || s.model.ReadOnly {
			return
		}
		s.dismissPreview()
		s.openNoteEditor()
	})
	bindAction(shortcut.Open, shortcuts.OpenEnabled, shortcuts.Open, always, func() {
		if s.shortcutBlocked() || s.model.ReadOnly || s.model.History == nil {
			return
		}
		row, ok := s.selectedRow()
		if !ok {
			return
		}
		switch {
		case row.Kind == "files" || row.SubKind == "path":
			s.dismissPreview()
			s.revealItem(row.ID)
		case row.Kind == "text" && (row.SubKind == "url" || row.SubKind == "email"):
			s.dismissPreview()
			s.openItem(row.ID)
		}
	})
	bindAction(shortcut.NewGroup, shortcuts.NewGroupEnabled, shortcuts.NewGroup, always, func() {
		if s.shortcutBlocked() || s.model.ReadOnly || s.model.History == nil {
			return
		}
		s.dismissPreview()
		s.openCreateGroup()
	})

	bindAction(shortcut.Copy, shortcuts.CopyEnabled, shortcuts.Copy, core.KeyOptions{}, func() {
		if s.shortcutBlocked() {
			return
		}
		if s.copyPreviewSelection() {
			return
		}
		s.dismissPreview()
		s.copyItem(false)
	})
	bindAction(shortcut.CopyPlain, shortcuts.CopyPlainEnabled, shortcuts.CopyPlain, core.KeyOptions{}, func() {
		if s.shortcutBlocked() {
			return
		}
		s.dismissPreview()
		plain := false
		if row, ok := s.selectedRow(); ok && row.Kind == "text" {
			plain = true
		}
		s.copyItem(plain)
	})
	bindAction(shortcut.Paste, shortcuts.PasteEnabled, shortcuts.Paste, core.KeyOptions{}, func() {
		if s.shortcutBlocked() || s.model.ReadOnly {
			return
		}
		s.dismissPreview()
		s.pasteItem()
	})
	bindAction(shortcut.Delete, shortcuts.DeleteEnabled, shortcuts.Delete, core.KeyOptions{}, s.deleteSelectedItem)

	preview := func() {
		if !s.shortcutBlocked() {
			s.togglePreview()
		}
	}
	if shortcuts.PreviewEnabled {
		bind("space", core.KeyOptions{}, preview)
		bind("space", core.KeyOptions{When: core.KeyAlways, FocusWithin: s.listAreaRef}, preview)
	}

	if shortcuts.PasteNthEnabled {
		keys := reservedShortcutKeys(cx, shortcut.PasteNth)
		for index := range keys {
			index := index
			bind(keys[index], always, func() {
				if s.shortcutBlocked() || s.model.ReadOnly {
					return
				}
				s.dismissPreview()
				s.pasteNth(index)
			})
		}
	}
}

// submitSearch runs when the search field receives Enter. Plain Enter only
// pastes while the Paste shortcut is enabled with its default Enter key.
func submitSearch(state *panelState) func(string) {
	return func(string) {
		shortcuts := state.shortcuts.Get()
		if !shortcuts.PasteEnabled || !shortcut.Same(shortcuts.Paste, shortcut.DefaultKeys(shortcut.Paste)) {
			return
		}
		state.activateSelection()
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
	items := make([]shortcutHelpItem, 0, 16)
	add := func(enabled bool, label string, action shortcut.Action, keys string) {
		if !enabled || keys == "" {
			return
		}
		items = append(items, shortcutHelpItem{label: label, keys: shortcutKeyLabel(cx, action, keys)})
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
	add(shortcuts.OpenEnabled, i18n.T(i18n.PanelShortcutOpen), shortcut.Open, shortcuts.Open)
	add(shortcuts.FavoriteEnabled, i18n.T(i18n.PanelShortcutFavorite), shortcut.Favorite, shortcuts.Favorite)
	add(shortcuts.PinEnabled, i18n.T(i18n.MenuPin), shortcut.Pin, shortcuts.Pin)
	add(shortcuts.NoteEnabled, i18n.T(i18n.PanelShortcutNote), shortcut.Note, shortcuts.Note)
	add(shortcuts.DeleteEnabled, i18n.T(i18n.CommonDelete), shortcut.Delete, shortcuts.Delete)
	items = append(items, shortcutHelpItem{
		label: i18n.T(i18n.PanelShortcutNavigate),
		keys:  cx.KeyLabel("up") + " " + cx.KeyLabel("down"),
	})
	add(shortcuts.SearchEnabled, i18n.T(i18n.PanelShortcutSearch), shortcut.Search, shortcuts.Search)
	add(shortcuts.PinWindowEnabled, i18n.T(i18n.PanelPinWindow), shortcut.PinWindow, shortcuts.PinWindow)
	add(shortcuts.NewGroupEnabled, i18n.T(i18n.PanelNewGroup), shortcut.NewGroup, shortcuts.NewGroup)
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
	trigger := panelMenuFace(cx, iconButtonSpec{
		icon:     iconKeyboard,
		selected: func() bool { return state.shortcutHelpOpen.Get() },
		testID:   "history-shortcuts-icon",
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
					Style:    core.Style{Direction: core.Column},
					Children: shortcutHelpRows(cx, shortcuts),
				}
			}),
		},
	}
}
