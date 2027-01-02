//go:build darwin

package macos

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

type panelShortcutMatch struct {
	enabled bool
	keys    string
	action  shortcut.Action
}

func panelShortcutMatches(match panelShortcutMatch, event string) bool {
	if !match.enabled || event == "" {
		return false
	}
	for _, reserved := range shortcut.ReservedKeys(match.action, match.keys) {
		if shortcut.Same(reserved, event) {
			return true
		}
	}
	return false
}

// shortcutEventName renders an AppKit key press in the stored shortcut
// vocabulary, for example "Command+Alt+C" or "Backspace".
func shortcutEventName(key uint16, flags uint64) string {
	name := shortcutKeyName(key)
	if name == "" && key == keyEnter {
		name = "Enter"
	}
	if name == "" {
		return ""
	}
	modifiers := userModifiers(flags)
	parts := make([]string, 0, 5)
	if modifiers&commandModifier != 0 {
		parts = append(parts, "Command")
	}
	if modifiers&controlModifier != 0 {
		parts = append(parts, "Control")
	}
	if modifiers&alternateModifier != 0 {
		parts = append(parts, "Alt")
	}
	if modifiers&shiftModifier != 0 {
		parts = append(parts, "Shift")
	}
	parts = append(parts, name)
	return strings.Join(parts, "+")
}

// panelNavigationKeyMatches compares only the configured navigation key:
// ReservedKeys also includes Shift+ArrowUp/Down for default range selection,
// which must continue to fall through to selectionKey instead of navigation.
func panelNavigationKeyMatches(binding panelNavigationBinding, event string) bool {
	return binding.keys != "" && event != "" && shortcut.Same(binding.keys, event)
}

func panelShortcutMatchesAction(shortcuts presentation.PanelShortcuts, action shortcut.Action, key uint16, flags uint64) bool {
	event := shortcutEventName(key, flags)
	switch action {
	case shortcut.Paste:
		if panelShortcutMatches(panelShortcutMatch{shortcuts.PasteEnabled, shortcuts.Paste, action}, event) {
			return true
		}
		if !shortcuts.PasteEnabled || !shortcut.Same(shortcuts.Paste, shortcut.DefaultKeys(shortcut.Paste)) {
			return false
		}
		// The default paste binding keeps its familiar aliases: Return and
		// keypad Enter paste with their modifier flags, and Command-V still
		// pastes while Option/Shift are held (for example paste and match style).
		if key == keyReturn || key == keyEnter {
			return true
		}
		return key == keyV && flags&commandModifier != 0
	case shortcut.PasteNth:
		if !shortcuts.PasteNthEnabled {
			return false
		}
		return panelShortcutMatches(panelShortcutMatch{true, shortcut.DefaultKeys(action), action}, event)
	case shortcut.Preview:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.PreviewEnabled, shortcut.DefaultKeys(action), action}, event)
	case shortcut.Copy:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.CopyEnabled, shortcuts.Copy, action}, event)
	case shortcut.CopyPlain:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.CopyPlainEnabled, shortcuts.CopyPlain, action}, event)
	case shortcut.Edit:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.EditEnabled, shortcuts.Edit, action}, event)
	case shortcut.Open:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.OpenEnabled, shortcuts.Open, action}, event)
	case shortcut.Favorite:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.FavoriteEnabled, shortcuts.Favorite, action}, event)
	case shortcut.Pin:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.PinEnabled, shortcuts.Pin, action}, event)
	case shortcut.Note:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.NoteEnabled, shortcuts.Note, action}, event)
	case shortcut.MoveToGroup:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.MoveToGroupEnabled, shortcuts.MoveToGroup, action}, event)
	case shortcut.Delete:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.DeleteEnabled, shortcuts.Delete, action}, event)
	case shortcut.Search:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.SearchEnabled, shortcuts.Search, action}, event)
	case shortcut.PinWindow:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.PinWindowEnabled, shortcuts.PinWindow, action}, event)
	case shortcut.NewGroup:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.NewGroupEnabled, shortcuts.NewGroup, action}, event)
	case shortcut.ShortcutHelp:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.ShortcutHelpEnabled, shortcuts.ShortcutHelp, action}, event)
	case shortcut.Close:
		return panelShortcutMatches(panelShortcutMatch{shortcuts.CloseEnabled, shortcut.DefaultKeys(action), action}, event)
	}
	return false
}

// navigationActionEnabled maps a navigation key action to its independent
// window shortcut switch.
func navigationActionEnabled(shortcuts presentation.PanelShortcuts, action string) bool {
	switch action {
	case "firstRow":
		return shortcuts.JumpFirstEnabled
	case "lastRow":
		return shortcuts.JumpLastEnabled
	case "pageUp":
		return shortcuts.PageUpEnabled
	case "pageDown":
		return shortcuts.PageDownEnabled
	case "previousRow":
		return shortcuts.MoveUpEnabled
	case "previousCollection":
		return shortcuts.PreviousCollectionEnabled
	case "nextCollection":
		return shortcuts.NextCollectionEnabled
	case "nextRow":
		return shortcuts.MoveDownEnabled
	}
	return false
}

type panelNavigationBinding struct {
	action  shortcut.Action
	result  string
	enabled bool
	keys    string
}

func panelNavigationBindings(shortcuts presentation.PanelShortcuts) []panelNavigationBinding {
	keys := func(action shortcut.Action, value string) string {
		if value == "" {
			return shortcut.DefaultKeys(action)
		}
		return value
	}
	return []panelNavigationBinding{
		{shortcut.MoveUp, "previousRow", shortcuts.MoveUpEnabled, keys(shortcut.MoveUp, shortcuts.MoveUp)},
		{shortcut.MoveDown, "nextRow", shortcuts.MoveDownEnabled, keys(shortcut.MoveDown, shortcuts.MoveDown)},
		{shortcut.PreviousCollection, "previousCollection", shortcuts.PreviousCollectionEnabled, keys(shortcut.PreviousCollection, shortcuts.PreviousCollection)},
		{shortcut.NextCollection, "nextCollection", shortcuts.NextCollectionEnabled, keys(shortcut.NextCollection, shortcuts.NextCollection)},
	}
}

func historyKeyActionWith(shortcuts presentation.PanelShortcuts, key uint16, flags uint64, row presentation.HistoryRow) (string, bool) {
	event := shortcutEventName(key, flags)
	for _, binding := range panelNavigationBindings(shortcuts) {
		if !panelNavigationKeyMatches(binding, event) {
			continue
		}
		if !binding.enabled {
			return "suppress", true
		}
		return binding.result, true
	}
	if action, handled := navigationKeyAction(key, flags); handled {
		if !navigationActionEnabled(shortcuts, action) {
			return "suppress", true
		}
		return action, true
	}
	switch {
	case panelShortcutMatchesAction(shortcuts, shortcut.CopyPlain, key, flags):
		if row.Kind == "text" {
			return "copyPlain", true
		}
		return "copy", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Copy, key, flags):
		return "copy", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Edit, key, flags):
		if row.Kind == "text" {
			return "editText", true
		}
		return "", false
	case panelShortcutMatchesAction(shortcuts, shortcut.Open, key, flags):
		if !rowOpenable(row) {
			return "", false
		}
		if row.Kind == "files" || row.SubKind == "path" {
			return "reveal", true
		}
		return "open", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Favorite, key, flags):
		return "toggleFavorite", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Pin, key, flags):
		return "togglePinned", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Note, key, flags):
		return "editNote", true
	case panelShortcutMatchesAction(shortcuts, shortcut.MoveToGroup, key, flags):
		return "moveToGroup", true
	case panelShortcutMatchesAction(shortcuts, shortcut.PinWindow, key, flags):
		return "toggleWindowPinned", true
	case panelShortcutMatchesAction(shortcuts, shortcut.NewGroup, key, flags):
		return "newGroup", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Search, key, flags):
		return "focusSearch", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Delete, key, flags):
		return "delete", true
	// Explicit bindings win over the default paste action's modified-Enter
	// aliases, including a custom Shift+Enter action.
	case panelShortcutMatchesAction(shortcuts, shortcut.Paste, key, flags):
		return "activate", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Preview, key, flags):
		return "preview", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Close, key, flags):
		return "hide", true
	}
	return "", false
}

func previewKeyActionWith(shortcuts presentation.PanelShortcuts, key uint16, flags uint64, row presentation.HistoryRow) (string, bool) {
	if userModifiers(flags) == 0 && (key == keyEscape || (key == keySpace && shortcuts.PreviewEnabled)) {
		return "hide", true
	}
	action, handled := historyKeyActionWith(shortcuts, key, flags, row)
	if (action == "previousCollection" || action == "nextCollection") &&
		(key == keyLeftArrow || key == keyRightArrow) {
		return "", false
	}
	return action, handled
}
