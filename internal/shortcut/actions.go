package shortcut

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

// ModToken marks the platform's primary modifier inside default bindings:
// Command on macOS and Control elsewhere. Stored settings never keep it.
const ModToken = "Mod"

// AppActionPathPrefix is the settings path prefix for in-app shortcuts.
const AppActionPathPrefix = "shortcuts.app."

// ErrAppActionFixed is returned when a binding is assigned to a fixed action.
var ErrAppActionFixed = errors.New("app shortcut does not support custom bindings")

// AppAction describes one in-app panel shortcut. Actions with Customizable
// accept any valid shortcut recorded by the user; the others keep a fixed key
// and can only be turned on or off.
type AppAction struct {
	ID           string
	Label        i18n.Key
	Default      string
	Customizable bool
}

// AppOverride is the stored adjustment for one in-app action. An empty
// Binding keeps the default; Disabled turns the action off.
type AppOverride struct {
	Binding  string `json:"binding,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

// appActions lists the in-app shortcuts in display order. Mod stands for the
// platform primary modifier and is resolved by AppBindings; the delete key
// follows each platform's editing convention.
var appActions = []AppAction{
	{ID: "activate", Label: i18n.SettingsShortcutActivate, Default: "Enter"},
	{ID: "preview", Label: i18n.SettingsShortcutPreview, Default: "Space"},
	{ID: "delete", Label: i18n.SettingsShortcutDelete, Default: "Delete"},
	{ID: "pasteNth", Label: i18n.PanelShortcutPasteNth, Default: "Mod+1"},
	{ID: "paste", Label: i18n.SettingsShortcutPaste, Default: "Mod+V", Customizable: true},
	{ID: "copy", Label: i18n.MenuCopy, Default: "Mod+C", Customizable: true},
	{ID: "copyPlain", Label: i18n.MenuCopyPlain, Default: "Mod+Alt+C", Customizable: true},
	{ID: "open", Label: i18n.PanelShortcutOpen, Default: "Mod+O", Customizable: true},
	{ID: "favorite", Label: i18n.PanelShortcutFavorite, Default: "Mod+D", Customizable: true},
	{ID: "pin", Label: i18n.MenuPin, Default: "Mod+T", Customizable: true},
	{ID: "note", Label: i18n.PanelShortcutNote, Default: "Mod+M", Customizable: true},
	{ID: "search", Label: i18n.PanelShortcutSearch, Default: "Mod+F", Customizable: true},
	{ID: "pinWindow", Label: i18n.PanelPinWindow, Default: "Mod+P", Customizable: true},
	{ID: "newGroup", Label: i18n.PanelNewGroup, Default: "Mod+N", Customizable: true},
	{ID: "shortcutHelp", Label: i18n.SettingsShortcutActionHelp, Default: "Mod+K", Customizable: true},
}

// AppActions returns the in-app shortcut registry in display order.
func AppActions() []AppAction {
	return append([]AppAction(nil), appActions...)
}

// AppActionByID returns the registered action for id.
func AppActionByID(id string) (AppAction, bool) {
	for _, action := range appActions {
		if action.ID == id {
			return action, true
		}
	}
	return AppAction{}, false
}

// AppActionPath returns the settings path that edits action id.
func AppActionPath(id string) string {
	return AppActionPathPrefix + id
}

// AppActionIDFromPath reports whether path edits an in-app action and returns
// the action id.
func AppActionIDFromPath(path string) (string, bool) {
	id, ok := strings.CutPrefix(path, AppActionPathPrefix)
	if !ok {
		return "", false
	}
	if _, ok := AppActionByID(id); !ok {
		return "", false
	}
	return id, true
}

// ResolveModifiers turns a default or recorded binding into its stored form.
// Mod is replaced by Command on macOS and Control elsewhere; other modifiers
// keep their stored names.
func ResolveModifiers(value string, mac bool) string {
	primary := "Control"
	if mac {
		primary = "Command"
	}
	parts := strings.Split(strings.TrimSpace(value), "+")
	modifiers := make([]string, 0, len(parts))
	key := ""
	for index, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if index == len(parts)-1 && !IsModifier(part) {
			key = part
			continue
		}
		if strings.EqualFold(part, ModToken) {
			part = primary
		}
		modifiers = append(modifiers, part)
	}
	if key == "" {
		return strings.Join(modifiers, "+")
	}
	modifiers = append(modifiers, key)
	return strings.Join(modifiers, "+")
}

// DefaultBinding returns the resolved default binding for one action.
func DefaultBinding(action AppAction, mac bool) string {
	if action.ID == "delete" {
		if mac {
			return "Backspace"
		}
		return "Delete"
	}
	return ResolveModifiers(action.Default, mac)
}

// AppBindings resolves the effective binding for every in-app action. An
// empty value means the action has no shortcut: it is disabled, or for
// pasteNth its digit family is off. pasteNth resolves to "Mod+1" when on.
func AppBindings(overrides map[string]AppOverride, mac bool) map[string]string {
	resolved := make(map[string]string, len(appActions))
	for _, action := range appActions {
		override := overrides[action.ID]
		if override.Disabled {
			resolved[action.ID] = ""
			continue
		}
		if action.Customizable && strings.TrimSpace(override.Binding) != "" {
			resolved[action.ID] = ResolveModifiers(override.Binding, mac)
			continue
		}
		resolved[action.ID] = DefaultBinding(action, mac)
	}
	return resolved
}

// ValidateAppOverride checks one action override: custom bindings must pass
// the recording rules, and fixed actions cannot carry a binding.
func ValidateAppOverride(action AppAction, override AppOverride) error {
	if !action.Customizable {
		if strings.TrimSpace(override.Binding) != "" {
			return ErrAppActionFixed
		}
		return nil
	}
	if strings.TrimSpace(override.Binding) == "" {
		return nil
	}
	_, err := NormalizeBinding(override.Binding)
	return err
}

// NextAppOverride validates a change to action id and returns the override to
// store. keep is false when the action resets to its default and the stored
// entry should be removed. globals lists enabled global shortcuts, which an
// in-app binding must not shadow. A value colliding with another shortcut
// fails with the localized in-use error.
func NextAppOverride(current map[string]AppOverride, globals []string, id string, value any, mac bool) (override AppOverride, keep bool, err error) {
	action, ok := AppActionByID(id)
	if !ok {
		return AppOverride{}, false, fmt.Errorf("unknown app shortcut %q", id)
	}
	next := make(map[string]AppOverride, len(current)+1)
	for key, item := range current {
		next[key] = item
	}
	keep = true
	if action.Customizable {
		text, _ := value.(string)
		combo, err := NormalizeBinding(text)
		if err != nil {
			return AppOverride{}, false, err
		}
		switch {
		case combo == "":
			override = AppOverride{Disabled: true}
		case Equal(combo, DefaultBinding(action, mac)):
			keep = false
		default:
			override = AppOverride{Binding: combo}
		}
	} else {
		enabled, ok := value.(bool)
		if !ok {
			return AppOverride{}, false, fmt.Errorf("app shortcut %q expects an enabled flag", id)
		}
		if enabled {
			keep = false
		} else {
			override = AppOverride{Disabled: true}
		}
	}
	if keep {
		next[id] = override
	} else {
		delete(next, id)
	}
	if _, conflict := AppBindingConflict(next, mac); conflict {
		return AppOverride{}, false, errors.New(i18n.T(i18n.ShortcutInUse))
	}
	if resolved := AppBindings(next, mac)[id]; resolved != "" {
		for _, global := range globals {
			if global != "" && ActionMatches(id, resolved, global) {
				return AppOverride{}, false, errors.New(i18n.T(i18n.ShortcutInUse))
			}
		}
	}
	if !keep {
		return AppOverride{}, false, nil
	}
	return override, true, nil
}

// ActionMatches reports whether combo presses the key bound to actionID.
// pasteNth owns its whole Mod+digit family, so any digit of it matches.
func ActionMatches(actionID, binding, combo string) bool {
	if binding == "" {
		return false
	}
	if actionID == "pasteNth" {
		return digitMember(binding, combo)
	}
	return Equal(binding, combo)
}

// digitMember reports whether combo is one of pasteNth's Mod+digit keys.
func digitMember(pasteNth, combo string) bool {
	full := Canonical(pasteNth)
	if len(full) < 2 || !strings.Contains("0123456789", full[len(full)-1:]) {
		return false
	}
	rest, ok := strings.CutPrefix(Canonical(combo), full[:len(full)-1])
	return ok && len(rest) == 1 && strings.Contains("0123456789", rest)
}

// AppBindingConflict reports the action whose effective binding collides with
// another enabled action. pasteNth occupies Mod+1 through Mod+0, so its
// prefix is expanded into its ten digit bindings first.
func AppBindingConflict(overrides map[string]AppOverride, mac bool) (string, bool) {
	resolved := AppBindings(overrides, mac)
	owner := make(map[string]string, len(resolved)+9)
	for _, action := range appActions {
		binding := resolved[action.ID]
		if binding == "" {
			continue
		}
		if action.ID == "pasteNth" {
			prefix := binding[:len(binding)-1]
			for _, digit := range "1234567890" {
				key := Canonical(prefix + string(digit))
				if first, ok := owner[key]; ok {
					return first, true
				}
				owner[key] = action.ID
			}
			continue
		}
		key := Canonical(binding)
		if first, ok := owner[key]; ok {
			if first == "pasteNth" {
				return action.ID, true
			}
			return first, true
		}
		owner[key] = action.ID
	}
	return "", false
}
