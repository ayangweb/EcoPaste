//go:build darwin

package macos

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// panelKeymap maps each in-app action to its effective binding. An empty
// value disables the action; a nil map means the panel received no settings
// and uses the published defaults.
type panelKeymap map[string]string

// defaultPanelKeymap returns the bindings used when no settings were passed.
func defaultPanelKeymap() panelKeymap {
	return panelKeymap(shortcut.AppBindings(nil, true))
}

// newPanelKeymap builds a complete keymap from the resolved settings bindings.
func newPanelKeymap(bindings map[string]string) panelKeymap {
	if len(bindings) == 0 {
		return defaultPanelKeymap()
	}
	km := make(panelKeymap, len(shortcut.AppActions()))
	for _, action := range shortcut.AppActions() {
		km[action.ID] = bindings[action.ID]
	}
	return km
}

func (k panelKeymap) binding(action string) string {
	if k == nil {
		return defaultPanelKeymap()[action]
	}
	return k[action]
}

// enabled reports whether a fixed action's key is switched on.
func (k panelKeymap) enabled(action string) bool {
	return k.binding(action) != ""
}

// pasteNthDigit reports whether a key press selects a row by its visible
// position, following the configured Mod+digit family.
func (k panelKeymap) pasteNthDigit(key uint16, flags uint64) bool {
	binding := k.binding("pasteNth")
	if binding == "" {
		return false
	}
	if _, ok := commandDigitIndex(key); !ok {
		return false
	}
	return shortcut.ActionMatches("pasteNth", binding, keyCombo(key, flags))
}

// appActionEvents translates registry action IDs to the action names the
// panel emits and handles. Paste shares the activate event because both paste
// the selected row the same way.
var appActionEvents = map[string]string{
	"paste":        "activate",
	"copy":         "copy",
	"copyPlain":    "copyPlain",
	"open":         "open",
	"favorite":     "toggleFavorite",
	"pin":          "togglePinned",
	"note":         "editNote",
	"search":       "focusSearch",
	"pinWindow":    "toggleWindowPinned",
	"newGroup":     "newGroup",
	"shortcutHelp": "shortcutHelp",
}

// customAction resolves a key press against the customizable action bindings.
// Toggle actions (Enter, Space, delete, digit family) are matched by their
// key handlers instead.
func (k panelKeymap) customAction(combo string, row presentation.HistoryRow) (string, bool) {
	if combo == "" {
		return "", false
	}
	canonical := shortcut.Canonical(combo)
	for _, action := range shortcut.AppActions() {
		if !action.Customizable {
			continue
		}
		binding := k.binding(action.ID)
		if binding == "" {
			continue
		}
		if shortcut.Canonical(binding) != canonical {
			// Option-Command-V keeps pasting with the original formatting
			// while the paste binding still has its default.
			if action.ID == "paste" && canonical == "command+alt+v" &&
				shortcut.Equal(binding, shortcut.DefaultBinding(action, true)) {
				return "activate", true
			}
			continue
		}
		switch action.ID {
		case "copyPlain":
			if row.Kind != "text" {
				return "copy", true
			}
			return "copyPlain", true
		case "open":
			if !rowOpenable(row) {
				return "", false
			}
			if row.Kind == "files" || row.SubKind == "path" {
				return "reveal", true
			}
			return "open", true
		default:
			return appActionEvents[action.ID], true
		}
	}
	return "", false
}

// keyCombo renders a key press in the stored shortcut vocabulary, or "" when
// the key has no stored name.
func keyCombo(key uint16, flags uint64) string {
	name := shortcutKeyName(key)
	if name == "" && key == keyEnter {
		name = "Enter"
	}
	if name == "" {
		return ""
	}
	modifiers := make([]string, 0, 5)
	if userModifiers(flags)&commandModifier != 0 {
		modifiers = append(modifiers, "Command")
	}
	if userModifiers(flags)&controlModifier != 0 {
		modifiers = append(modifiers, "Control")
	}
	if userModifiers(flags)&alternateModifier != 0 {
		modifiers = append(modifiers, "Alt")
	}
	if userModifiers(flags)&shiftModifier != 0 {
		modifiers = append(modifiers, "Shift")
	}
	modifiers = append(modifiers, name)
	return strings.Join(modifiers, "+")
}

// appShortcutGlyphs is the keyboard cheat-sheet label for an effective
// binding; an empty binding reads as off.
func appShortcutGlyphs(binding string) string {
	if strings.TrimSpace(binding) == "" {
		return i18n.T(i18n.SettingsShortcutsDisabled)
	}
	return formatShortcutGlyphs(binding)
}

// pasteNthGlyphs renders the Mod+1–0 family label from the pasteNth binding.
func pasteNthGlyphs(binding string) string {
	if strings.TrimSpace(binding) == "" {
		return i18n.T(i18n.SettingsShortcutsDisabled)
	}
	prefix := binding[:len(binding)-1]
	glyphs := strings.ReplaceAll(formatShortcutGlyphs(prefix), " ", "")
	return glyphs + "1–0"
}
