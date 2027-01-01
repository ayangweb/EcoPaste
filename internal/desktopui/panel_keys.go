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
		s.groupDeleteOpen.Get() || s.clearOpen.Get() || s.deleteOpen.Get() ||
		s.noteOpen.Get() || s.editOpen.Get()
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

	escape := func() {
		if state.clearOpen.Get() || state.deleteOpen.Get() || state.noteOpen.Get() ||
			state.editOpen.Get() || state.groupDeleteOpen.Get() {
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
		case state.multi.Active():
			state.endSelection()
		default:
			if !state.shortcuts.Get().CloseEnabled {
				return
			}
			if state.model.OnHide != nil {
				state.model.OnHide()
			}
		}
	}
	cx.OnKeyWith("escape", always, escape)
	// A focused view with a tooltip binds Escape itself to hide the tooltip
	// (core.mountTooltip); like the macOS key monitor the panel handles Escape
	// first, so it hides the preview or panel instead of only the tooltip.
	cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways, FocusWithin: state.rootRef}, escape)

	// While the search field owns the keyboard, Up/Down move through the
	// results the way the macOS panel's field forwards them, and Enter
	// pastes through the field's OnSubmit.
	inSearch := core.KeyOptions{
		When: core.KeyAlways, Repeat: true, FocusWithin: state.searchRef,
	}
	navigate := func(enabled func(presentation.PanelShortcuts) bool, run func()) func() {
		return func() {
			if !enabled(state.shortcuts.Get()) || state.shortcutBlocked() {
				return
			}
			run()
		}
	}
	moveUp := navigate(func(s presentation.PanelShortcuts) bool { return s.MoveUpEnabled }, func() {
		state.moveSelection(-1)
	})
	moveDown := navigate(func(s presentation.PanelShortcuts) bool { return s.MoveDownEnabled }, func() {
		state.moveSelection(1)
	})
	jumpFirst := navigate(func(s presentation.PanelShortcuts) bool { return s.JumpFirstEnabled }, func() {
		state.jumpSelection(false)
	})
	jumpLast := navigate(func(s presentation.PanelShortcuts) bool { return s.JumpLastEnabled }, func() {
		state.jumpSelection(true)
	})
	pageUp := navigate(func(s presentation.PanelShortcuts) bool { return s.PageUpEnabled }, func() {
		state.pageSelection(-1)
	})
	pageDown := navigate(func(s presentation.PanelShortcuts) bool { return s.PageDownEnabled }, func() {
		state.pageSelection(1)
	})
	cx.OnKeyWith("up", inSearch, moveUp)
	cx.OnKeyWith("down", inSearch, moveDown)
	// The macOS panel's key monitor claims panel keys before any focused
	// control sees them, whether the search field, a list row or a toolbar
	// button has focus. KeyNotEditing takes the keys from any focused control
	// except a text field, so a button that gained focus with Tab cannot turn
	// Enter or Space into its own press; a focused text field still keeps the
	// Home/End keys that macOS leaves to its field editor.
	notEditing := core.KeyOptions{When: core.KeyNotEditing, Repeat: true}
	cx.OnKeyWith("mod+a", core.KeyOptions{When: core.KeyNotEditing}, state.selectResults)
	cx.OnKeyWith("shift+up", notEditing, navigate(func(s presentation.PanelShortcuts) bool { return s.MoveUpEnabled }, func() { state.extendSelection(-1) }))
	cx.OnKeyWith("shift+down", notEditing, navigate(func(s presentation.PanelShortcuts) bool { return s.MoveDownEnabled }, func() { state.extendSelection(1) }))
	cx.OnKeyWith("up", notEditing, moveUp)
	cx.OnKeyWith("down", notEditing, moveDown)
	cx.OnKeyWith("home", notEditing, jumpFirst)
	cx.OnKeyWith("end", notEditing, jumpLast)
	// macOS keeps Page Up/Down and Command-Up/Down navigating the list while
	// the query is being typed, so these stay active over the search field.
	alwaysRepeat := core.KeyOptions{When: core.KeyAlways, Repeat: true}
	cx.OnKeyWith("mod+up", alwaysRepeat, jumpFirst)
	cx.OnKeyWith("mod+down", alwaysRepeat, jumpLast)
	cx.OnKeyWith("pageup", alwaysRepeat, pageUp)
	cx.OnKeyWith("pagedown", alwaysRepeat, pageDown)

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
	notEditing := core.KeyOptions{When: core.KeyNotEditing}
	inSearch := core.KeyOptions{When: core.KeyAlways, FocusWithin: s.searchRef}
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
	// windowAction mirrors the macOS panel's key monitor for shortcuts that
	// run over the list and toolbar: the action takes its key from any focused
	// control that is not editing text, so a focused toolbar button cannot
	// keep Enter, Space or an arrow for itself, and while the search field is
	// editing only keys the field editor does not own still reach the action.
	windowAction := func(action shortcut.Action, enabled bool, value string, fn func()) {
		if !enabled {
			return
		}
		for _, key := range reservedShortcutKeys(cx, action, value) {
			bind(key, notEditing, fn)
			if !searchEditingKey(key) {
				bind(key, inSearch, fn)
			}
		}
	}

	// The macOS monitor handles these before it checks whether the search
	// field is editing, so they stay active while a query is typed.
	bindAction(shortcut.ShortcutHelp, shortcuts.ShortcutHelpEnabled, shortcuts.ShortcutHelp, always, func() {
		s.toggleShortcutHelp()
	})
	windowAction(shortcut.Search, shortcuts.SearchEnabled, shortcuts.Search, func() {
		if s.shortcutBlocked() {
			return
		}
		s.dismissPreview()
		if s.searchRef != nil {
			s.searchRef.Focus()
		}
	})
	windowAction(shortcut.PinWindow, shortcuts.PinWindowEnabled, shortcuts.PinWindow, func() {
		if s.shortcutBlocked() {
			return
		}
		s.dismissPreview()
		s.toggleWindowPinned()
	})
	windowAction(shortcut.Favorite, shortcuts.FavoriteEnabled, shortcuts.Favorite, func() {
		if s.shortcutBlocked() || s.model.ReadOnly {
			return
		}
		s.dismissPreview()
		s.toggle(true)
	})
	windowAction(shortcut.Pin, shortcuts.PinEnabled, shortcuts.Pin, func() {
		if s.shortcutBlocked() || s.model.ReadOnly {
			return
		}
		s.dismissPreview()
		s.toggle(false)
	})
	windowAction(shortcut.Note, shortcuts.NoteEnabled, shortcuts.Note, func() {
		if s.shortcutBlocked() || s.model.ReadOnly {
			return
		}
		s.dismissPreview()
		s.openNoteEditor()
	})
	windowAction(shortcut.Edit, shortcuts.EditEnabled, shortcuts.Edit, func() {
		if s.shortcutBlocked() || s.model.ReadOnly || s.model.History == nil {
			return
		}
		if s.multi.Active() {
			return
		}
		row, ok := s.selectedRow()
		if !ok || row.Kind != "text" {
			return
		}
		s.dismissPreview()
		s.openEditEditor()
	})
	windowAction(shortcut.Open, shortcuts.OpenEnabled, shortcuts.Open, func() {
		if s.shortcutBlocked() || s.model.ReadOnly || s.model.History == nil {
			return
		}
		if s.multi.Active() {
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
	windowAction(shortcut.NewGroup, shortcuts.NewGroupEnabled, shortcuts.NewGroup, func() {
		if s.shortcutBlocked() || s.model.ReadOnly || s.model.History == nil {
			return
		}
		s.dismissPreview()
		s.openCreateGroup()
	})

	windowAction(shortcut.Copy, shortcuts.CopyEnabled, shortcuts.Copy, func() {
		if s.shortcutBlocked() {
			return
		}
		if s.copyPreviewSelection() {
			return
		}
		s.dismissPreview()
		s.copyItem(false)
	})
	windowAction(shortcut.CopyPlain, shortcuts.CopyPlainEnabled, shortcuts.CopyPlain, func() {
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

	paste := func() {
		if s.shortcutBlocked() || s.model.ReadOnly {
			return
		}
		s.dismissPreview()
		s.pasteItem()
	}
	if shortcuts.PasteEnabled {
		defaultPaste := shortcut.Same(shortcuts.Paste, shortcut.DefaultKeys(shortcut.Paste))
		for _, key := range reservedShortcutKeys(cx, shortcut.Paste, shortcuts.Paste) {
			bind(key, notEditing, paste)
			if !defaultPaste {
				// The macOS search-mode handler activates on a customized paste
				// key while the query is being edited; only the default binding
				// leaves Control+V and modified Return to the field.
				bind(key, inSearch, paste)
			}
		}
	}
	bindAction(shortcut.Delete, shortcuts.DeleteEnabled, shortcuts.Delete, notEditing, s.deleteSelectedItem)

	preview := func() {
		if !s.shortcutBlocked() {
			s.togglePreview()
		}
	}
	if shortcuts.PreviewEnabled {
		// Space arrives as typed text while the search field edits an empty
		// query and toggles the preview through searchChange; everywhere else
		// the panel claims it before any focused control can press itself.
		bind("space", notEditing, preview)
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
	add(shortcuts.DeleteEnabled, i18n.T(i18n.CommonDelete), shortcut.Delete, shortcuts.Delete)
	addFixed(shortcuts.MoveUpEnabled, i18n.SettingsShortcutMoveUp, shortcut.MoveUp)
	addFixed(shortcuts.MoveDownEnabled, i18n.SettingsShortcutMoveDown, shortcut.MoveDown)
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
