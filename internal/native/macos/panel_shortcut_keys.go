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
	case "nextRow":
		return shortcuts.MoveDownEnabled
	}
	return false
}

func historyKeyActionWith(shortcuts presentation.PanelShortcuts, key uint16, flags uint64, row presentation.HistoryRow) (string, bool) {
	if action, handled := navigationKeyAction(key, flags); handled {
		if !navigationActionEnabled(shortcuts, action) {
			return "suppress", true
		}
		return action, true
	}
	switch {
	case panelShortcutMatchesAction(shortcuts, shortcut.Paste, key, flags):
		return "activate", true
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
	case panelShortcutMatchesAction(shortcuts, shortcut.PinWindow, key, flags):
		return "toggleWindowPinned", true
	case panelShortcutMatchesAction(shortcuts, shortcut.NewGroup, key, flags):
		return "newGroup", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Search, key, flags):
		return "focusSearch", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Delete, key, flags):
		return "delete", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Preview, key, flags):
		return "preview", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Close, key, flags):
		return "hide", true
	}
	return "", false
}

func previewKeyActionWith(shortcuts presentation.PanelShortcuts, key uint16, flags uint64, row presentation.HistoryRow) (string, bool) {
	switch key {
	case keyEscape:
		return "hide", true
	case keySpace:
		if shortcuts.PreviewEnabled {
			return "hide", true
		}
		if action, handled := historyKeyActionWith(shortcuts, key, flags, row); handled {
			return action, true
		}
		return "", false
	}
	return historyKeyActionWith(shortcuts, key, flags, row)
}

// isSearchEditingKey reports keys that belong to the search field editor while
// the query is being typed. Window shortcuts bound to these keys only run from
// the list or when the search box is empty. Return is not listed: a single-line
// field does not edit text on Enter, so searchKeepsKey decides it separately.
func isSearchEditingKey(key uint16) bool {
	switch key {
	case keySpace, keyTab, keyDelete, keyForwardDelete,
		keyEscape, keyLeftArrow, keyRightArrow, keyHome, keyEnd:
		return true
	}
	return false
}

// searchKeepsKey reports whether the search field editor, rather than a window
// shortcut, receives key while the query is being typed. Modified keys are never
// kept here. Return is kept only while an input method is confirming composed
// text, so a shortcut bound to plain Return or Enter runs from the field.
func searchKeepsKey(key uint16, flags uint64, markedText bool) bool {
	if userModifiers(flags) != 0 {
		return false
	}
	switch key {
	case keyReturn, keyEnter:
		return markedText
	}
	return isSearchEditingKey(key)
}
