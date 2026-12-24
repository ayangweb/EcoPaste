package desktopui

import (
	"maps"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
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

// panelBindingKey converts a stored in-app binding into the NSGo key string
// used for panel bindings. Control is spelled mod so the binding follows
// NSGo's primary-modifier matching and keeps firing while a popover holds
// focus.
func panelBindingKey(binding string) string {
	key := shortcut.NSGoKey(binding)
	if rest, ok := strings.CutPrefix(key, "control+"); ok {
		return "mod+" + rest
	}
	return key
}

// panelShortcuts resolves the effective in-app bindings from the model,
// falling back to the published defaults when it offers none.
func panelShortcuts(model Model) map[string]string {
	if model.PanelShortcuts != nil {
		if bindings := model.PanelShortcuts(); len(bindings) > 0 {
			return bindings
		}
	}
	return shortcut.AppBindings(nil, false)
}

// bindPanelShortcuts registers the fixed panel keys that users cannot
// reconfigure (Escape and navigation) and hands the configurable shortcuts to
// refreshShortcuts.
func bindPanelShortcuts(cx *core.Scope, state *panelState) {
	always := core.KeyOptions{When: core.KeyAlways}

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

	state.keyScope = cx
	state.refreshShortcuts()
}

// refreshShortcuts rebinds the configurable panel shortcuts whenever the
// effective bindings change. It runs on open and after settings updates, so
// changes made in the settings window reach an already-built panel.
func (s *panelState) refreshShortcuts() {
	scope := s.keyScope
	if scope == nil {
		return
	}
	next := panelShortcuts(s.model)
	if s.boundScope == scope && maps.Equal(s.keymap, next) {
		return
	}
	s.releaseShortcutBindings()
	s.boundScope = scope
	s.keymap = next
	s.bindAppShortcuts(scope, next)
	s.syncSearchDeleteShortcuts()
}

func (s *panelState) releaseShortcutBindings() {
	for _, remove := range s.keyBindings {
		remove()
	}
	s.keyBindings = nil
	for _, remove := range s.searchDelete {
		remove()
	}
	s.searchDelete = nil
}

// bindAppShortcuts registers every enabled in-app action. Actions whose
// binding is empty stay unbound, which is how the settings switch turns them
// off; pasteNth binds its whole Mod+digit family.
func (s *panelState) bindAppShortcuts(scope *core.Scope, bindings map[string]string) {
	always := core.KeyOptions{When: core.KeyAlways}
	preview := func() {
		if !s.shortcutBlocked() {
			s.togglePreview()
		}
	}
	handlers := map[string]func(){
		"shortcutHelp": s.toggleShortcutHelp,
		"search": func() {
			if s.shortcutBlocked() {
				return
			}
			s.dismissPreview()
			if s.searchRef != nil {
				s.searchRef.Focus()
			}
		},
		"pinWindow": func() {
			if s.shortcutBlocked() {
				return
			}
			s.dismissPreview()
			s.toggleWindowPinned()
		},
		"favorite": func() {
			if s.shortcutBlocked() || s.model.ReadOnly {
				return
			}
			s.dismissPreview()
			s.toggle(true)
		},
		"pin": func() {
			if s.shortcutBlocked() || s.model.ReadOnly {
				return
			}
			s.dismissPreview()
			s.toggle(false)
		},
		"note": func() {
			if s.shortcutBlocked() || s.model.ReadOnly {
				return
			}
			s.dismissPreview()
			s.openNoteEditor()
		},
		"open": func() {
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
		},
		"newGroup": func() {
			if s.shortcutBlocked() || s.model.ReadOnly || s.model.History == nil {
				return
			}
			s.dismissPreview()
			s.openCreateGroup()
		},
		"copy": func() {
			if s.shortcutBlocked() {
				return
			}
			if s.copyPreviewSelection() {
				return
			}
			s.dismissPreview()
			s.copyItem(false)
		},
		"copyPlain": func() {
			if s.shortcutBlocked() {
				return
			}
			s.dismissPreview()
			plain := false
			if row, ok := s.selectedRow(); ok && row.Kind == "text" {
				plain = true
			}
			s.copyItem(plain)
		},
		"paste": func() {
			if s.shortcutBlocked() || s.model.ReadOnly {
				return
			}
			s.dismissPreview()
			s.pasteItem()
		},
		"activate": func() {
			if s.shortcutBlocked() || s.model.ReadOnly {
				return
			}
			s.dismissPreview()
			s.pasteItem()
		},
		"preview": preview,
		"delete":  s.deleteSelectedItem,
	}
	for _, action := range shortcut.AppActions() {
		binding := bindings[action.ID]
		if binding == "" {
			continue
		}
		if action.ID == "pasteNth" {
			s.bindPasteNth(scope, binding)
			continue
		}
		handler, ok := handlers[action.ID]
		if !ok {
			continue
		}
		// Copy, paste, preview and delete yield to a focused text field so
		// the search box and note editor keep their own editing keys; the
		// remaining actions are global within the panel.
		options := core.KeyOptions{}
		switch action.ID {
		case "shortcutHelp", "search", "pinWindow", "favorite", "pin", "note", "open", "newGroup":
			options = always
		case "preview":
			s.keyBindings = append(s.keyBindings,
				scope.OnKeySequenceWith([]string{panelBindingKey(binding)}, core.KeyOptions{}, handler),
				scope.OnKeySequenceWith([]string{panelBindingKey(binding)}, core.KeyOptions{When: core.KeyAlways, FocusWithin: s.listAreaRef}, handler),
			)
			continue
		}
		s.keyBindings = append(s.keyBindings, scope.OnKeySequenceWith([]string{panelBindingKey(binding)}, options, handler))
	}
}

// bindPasteNth binds every digit of the pasteNth family (Mod+1 through
// Mod+0) to the row at that position.
func (s *panelState) bindPasteNth(scope *core.Scope, binding string) {
	if len(binding) < 2 {
		return
	}
	prefix := binding[:len(binding)-1]
	always := core.KeyOptions{When: core.KeyAlways}
	for index, digit := range "1234567890" {
		offset := index
		key := panelBindingKey(prefix + string(digit))
		s.keyBindings = append(s.keyBindings, scope.OnKeySequenceWith([]string{key}, always, func() {
			if s.shortcutBlocked() || s.model.ReadOnly {
				return
			}
			s.dismissPreview()
			s.pasteNth(offset)
		}))
	}
}

// submitSearch runs the search field's Enter handler, honoring the enabled
// state of the activate shortcut like every other way of pressing Enter.
func (s *panelState) submitSearch() {
	if s.keymap["activate"] == "" {
		return
	}
	s.activateSelection()
}

// shortcutLabel renders one effective binding for the panel's key labels; an
// empty binding reads as off.
func (s *panelState) shortcutLabel(cx *core.Scope, action string) string {
	binding := s.keymap[action]
	if binding == "" {
		return i18n.T(i18n.SettingsShortcutsDisabled)
	}
	return cx.KeyLabel(shortcut.NSGoKey(binding))
}

func (s *panelState) shortcutHelpLabel(cx *core.Scope) string {
	title := i18n.T(i18n.PanelShortcutsTitle)
	if s.keymap["shortcutHelp"] == "" {
		return title
	}
	return title + " (" + cx.KeyLabel(shortcut.NSGoKey(s.keymap["shortcutHelp"])) + ")"
}

func (s *panelState) shortcutHelpItems(cx *core.Scope) []shortcutHelpItem {
	pasteNth := i18n.T(i18n.SettingsShortcutsDisabled)
	if s.keymap["pasteNth"] != "" {
		pasteNth = numberRangeLabel(cx)
	}
	return []shortcutHelpItem{
		{i18n.T(i18n.MenuPaste), s.shortcutLabel(cx, "activate")},
		{i18n.T(i18n.PanelShortcutPasteNth), pasteNth},
		{i18n.T(i18n.PanelShortcutPreview), s.shortcutLabel(cx, "preview")},
		{i18n.T(i18n.MenuCopy), s.shortcutLabel(cx, "copy")},
		{i18n.T(i18n.PanelShortcutOpen), s.shortcutLabel(cx, "open")},
		{i18n.T(i18n.PanelShortcutFavorite), s.shortcutLabel(cx, "favorite")},
		{i18n.T(i18n.MenuPin), s.shortcutLabel(cx, "pin")},
		{i18n.T(i18n.PanelShortcutNote), s.shortcutLabel(cx, "note")},
		{i18n.T(i18n.CommonDelete), s.shortcutLabel(cx, "delete")},
		{i18n.T(i18n.PanelShortcutNavigate), cx.KeyLabel("up") + " " + cx.KeyLabel("down")},
		{i18n.T(i18n.PanelShortcutSearch), s.shortcutLabel(cx, "search")},
		{i18n.T(i18n.PanelPinWindow), s.shortcutLabel(cx, "pinWindow")},
		{i18n.T(i18n.PanelNewGroup), s.shortcutLabel(cx, "newGroup")},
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
	items := state.shortcutHelpItems(cx)
	rows := make([]core.Node, 0, len(items)+1)
	rows = append(rows, core.Text{
		ContentFunc: func() string { return i18n.T(i18n.PanelShortcutsTitle) },
		Style:       core.Style{FontSize: 13, FontWeight: ui.Semibold, Margin: core.Edges{Bottom: 4}},
		StyleFunc:   func() core.Style { return core.Style{Color: colors.Text()} },
	})
	for index := range items {
		i := index
		rows = append(rows, core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Height: core.Pt(22), Gap: 12},
			Children: []core.Node{
				core.Text{
					ContentFunc: func() string { return state.shortcutHelpItems(cx)[i].label },
					MaxLines:    1,
					Style: core.Style{
						FontSize: 12,
						FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0),
					},
					StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} },
				},
				core.Text{
					ContentFunc: func() string { return state.shortcutHelpItems(cx)[i].keys },
					MaxLines:    1,
					Style:       core.Style{FontSize: 11.5, FlexShrink: core.NoShrink},
					StyleFunc:   func() core.Style { return core.Style{Color: colors.Muted()} },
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
		LabelFunc:    func() string { return state.shortcutHelpLabel(cx) },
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
