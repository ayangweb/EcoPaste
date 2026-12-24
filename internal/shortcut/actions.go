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

// SettingsPathPrefix is the settings path prefix shared by global shortcuts.
const SettingsPathPrefix = "shortcuts."

// AppActionPathPrefix is the settings path prefix for in-app shortcuts.
const AppActionPathPrefix = "shortcuts.app."

// Global action ids.
const (
	GlobalOpenClipboard  = "openClipboard"
	GlobalOpenPreference = "openPreference"
)

// Scope separates shortcuts that work anywhere from shortcuts handled only
// while an EcoPaste window is active.
type Scope string

const (
	ScopeGlobal Scope = "global"
	ScopeApp    Scope = "app"
)

// Operation identifies what a shortcut settings path edits.
type Operation uint8

const (
	OpBinding Operation = iota
	OpEnabled
	OpReset
)

// ErrActionFixed is returned when a binding is assigned to a fixed action.
var ErrActionFixed = errors.New("shortcut does not support custom bindings")

// Action describes one configurable shortcut, global or in-app. Actions with
// Customizable accept a user-recorded binding; the others keep a fixed key
// and can only be turned on or off.
type Action struct {
	ID           string
	Scope        Scope
	Label        i18n.Key
	Default      string
	Customizable bool
}

// Override is the stored adjustment for one in-app action. An empty Binding
// keeps the default; Disabled turns the action off while keeping its binding.
type Override struct {
	Binding  string `json:"binding,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

// Value is the presentation state of one shortcut for settings screens.
// Binding is the configured binding even while the shortcut is disabled, so
// turning it back on restores the user's choice without retyping.
type Value struct {
	Binding string
	Default string
	Enabled bool
	Custom  bool
}

// globalActions lists the system-wide shortcuts in display order.
var globalActions = []Action{
	{ID: GlobalOpenClipboard, Scope: ScopeGlobal, Label: i18n.SettingsOpenClipboard, Default: "Alt+C", Customizable: true},
	{ID: GlobalOpenPreference, Scope: ScopeGlobal, Label: i18n.SettingsOpenPreference, Default: "Alt+X", Customizable: true},
}

// appActions lists the in-app shortcuts in display order. Mod stands for the
// platform primary modifier and is resolved by AppBindings; the delete key
// follows each platform's editing convention.
var appActions = []Action{
	{ID: "activate", Scope: ScopeApp, Label: i18n.SettingsShortcutActivate, Default: "Enter"},
	{ID: "preview", Scope: ScopeApp, Label: i18n.SettingsShortcutPreview, Default: "Space"},
	{ID: "delete", Scope: ScopeApp, Label: i18n.SettingsShortcutDelete, Default: "Delete"},
	{ID: "pasteNth", Scope: ScopeApp, Label: i18n.PanelShortcutPasteNth, Default: "Mod+1"},
	{ID: "paste", Scope: ScopeApp, Label: i18n.SettingsShortcutPaste, Default: "Mod+V", Customizable: true},
	{ID: "copy", Scope: ScopeApp, Label: i18n.MenuCopy, Default: "Mod+C", Customizable: true},
	{ID: "copyPlain", Scope: ScopeApp, Label: i18n.MenuCopyPlain, Default: "Mod+Alt+C", Customizable: true},
	{ID: "open", Scope: ScopeApp, Label: i18n.PanelShortcutOpen, Default: "Mod+O", Customizable: true},
	{ID: "favorite", Scope: ScopeApp, Label: i18n.PanelShortcutFavorite, Default: "Mod+D", Customizable: true},
	{ID: "pin", Scope: ScopeApp, Label: i18n.MenuPin, Default: "Mod+T", Customizable: true},
	{ID: "note", Scope: ScopeApp, Label: i18n.PanelShortcutNote, Default: "Mod+M", Customizable: true},
	{ID: "search", Scope: ScopeApp, Label: i18n.PanelShortcutSearch, Default: "Mod+F", Customizable: true},
	{ID: "pinWindow", Scope: ScopeApp, Label: i18n.PanelPinWindow, Default: "Mod+P", Customizable: true},
	{ID: "newGroup", Scope: ScopeApp, Label: i18n.PanelNewGroup, Default: "Mod+N", Customizable: true},
	{ID: "shortcutHelp", Scope: ScopeApp, Label: i18n.SettingsShortcutActionHelp, Default: "Mod+K", Customizable: true},
}

// Actions returns every registered shortcut in display order: global actions
// first, then in-app actions.
func Actions() []Action {
	all := make([]Action, 0, len(globalActions)+len(appActions))
	all = append(all, globalActions...)
	all = append(all, appActions...)
	return all
}

// GlobalActions returns the system-wide shortcut registry in display order.
func GlobalActions() []Action {
	return append([]Action(nil), globalActions...)
}

// AppActions returns the in-app shortcut registry in display order.
func AppActions() []Action {
	return append([]Action(nil), appActions...)
}

func actionByID(actions []Action, id string) (Action, bool) {
	for _, action := range actions {
		if action.ID == id {
			return action, true
		}
	}
	return Action{}, false
}

// ActionByID returns the registered action for id across both scopes.
func ActionByID(id string) (Action, bool) {
	if action, ok := actionByID(globalActions, id); ok {
		return action, true
	}
	return actionByID(appActions, id)
}

// GlobalActionByID returns the registered global action for id.
func GlobalActionByID(id string) (Action, bool) {
	return actionByID(globalActions, id)
}

// ActionPath returns the base settings path for action id.
func ActionPath(id string) string {
	action, ok := ActionByID(id)
	if !ok {
		return ""
	}
	if action.Scope == ScopeGlobal {
		return SettingsPathPrefix + id
	}
	return AppActionPathPrefix + id
}

// ActionEnabledPath returns the settings path that turns action id on or off.
func ActionEnabledPath(id string) string {
	return ActionPath(id) + ".enabled"
}

// ActionResetPath returns the settings path that restores action id to its
// default binding and enables it.
func ActionResetPath(id string) string {
	return ActionPath(id) + ".reset"
}

// ParsePath reports whether path edits a registered shortcut and which
// operation it performs. Base paths edit the binding; ".enabled" and ".reset"
// suffixes toggle and reset it.
func ParsePath(path string) (Action, Operation, bool) {
	base := path
	op := OpBinding
	switch {
	case strings.HasSuffix(base, ".enabled"):
		op = OpEnabled
		base = strings.TrimSuffix(base, ".enabled")
	case strings.HasSuffix(base, ".reset"):
		op = OpReset
		base = strings.TrimSuffix(base, ".reset")
	}
	if id, ok := strings.CutPrefix(base, AppActionPathPrefix); ok {
		action, found := actionByID(appActions, id)
		return action, op, found
	}
	if id, ok := strings.CutPrefix(base, SettingsPathPrefix); ok {
		action, found := actionByID(globalActions, id)
		return action, op, found
	}
	return Action{}, OpBinding, false
}

// GlobalDefault returns the raw stored default for a global shortcut.
func GlobalDefault(id string) string {
	action, ok := GlobalActionByID(id)
	if !ok {
		return ""
	}
	return action.Default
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
func DefaultBinding(action Action, mac bool) string {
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
func AppBindings(overrides map[string]Override, mac bool) map[string]string {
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

// AppValues returns the configured, default, enabled and custom state for
// every in-app action. A disabled action keeps its configured binding.
func AppValues(overrides map[string]Override, mac bool) map[string]Value {
	resolved := AppBindings(overrides, mac)
	values := make(map[string]Value, len(appActions))
	for _, action := range appActions {
		def := DefaultBinding(action, mac)
		override := overrides[action.ID]
		binding := resolved[action.ID]
		if binding == "" {
			if action.Customizable && strings.TrimSpace(override.Binding) != "" {
				binding = ResolveModifiers(override.Binding, mac)
			} else {
				binding = def
			}
		}
		values[action.ID] = Value{
			Binding: binding,
			Default: def,
			Enabled: resolved[action.ID] != "",
			Custom:  !Equal(binding, def),
		}
	}
	return values
}

// ValidateOverride checks one action override: custom bindings must pass the
// recording rules, and fixed actions cannot carry a binding.
func ValidateOverride(action Action, override Override) error {
	if !action.Customizable {
		if strings.TrimSpace(override.Binding) != "" {
			return ErrActionFixed
		}
		return nil
	}
	if strings.TrimSpace(override.Binding) == "" {
		return nil
	}
	_, err := NormalizeBinding(override.Binding)
	return err
}

// NextOverride validates a change to in-app action id and returns the
// override to store. keep is false when the stored entry should be removed.
// globals lists enabled global shortcuts, which an in-app binding must not
// shadow. A value colliding with another shortcut fails with the localized
// in-use error.
func NextOverride(current map[string]Override, globals []string, id string, op Operation, value any, mac bool) (override Override, keep bool, err error) {
	action, ok := ActionByID(id)
	if !ok || action.Scope != ScopeApp {
		return Override{}, false, fmt.Errorf("unknown app shortcut %q", id)
	}
	prev := current[id]
	switch op {
	case OpBinding:
		if !action.Customizable {
			return Override{}, false, ErrActionFixed
		}
		text, ok := value.(string)
		if !ok {
			return Override{}, false, fmt.Errorf("app shortcut %q expects a string binding", id)
		}
		if strings.TrimSpace(text) == "" {
			return NextOverride(current, globals, id, OpReset, true, mac)
		}
		combo, err := NormalizeBinding(text)
		if err != nil {
			return Override{}, false, err
		}
		if Equal(combo, DefaultBinding(action, mac)) {
			if prev.Disabled {
				override = Override{Disabled: true}
				keep = true
			} else {
				keep = false
			}
		} else {
			override = Override{Binding: combo, Disabled: prev.Disabled}
			keep = true
		}
	case OpEnabled:
		enabled, ok := value.(bool)
		if !ok {
			return Override{}, false, fmt.Errorf("app shortcut %q expects an enabled flag", id)
		}
		if enabled {
			if prev.Binding != "" {
				override = Override{Binding: prev.Binding}
				keep = true
			} else {
				keep = false
			}
		} else {
			override = Override{Binding: prev.Binding, Disabled: true}
			keep = true
		}
	case OpReset:
		keep = false
	default:
		return Override{}, false, fmt.Errorf("unknown shortcut operation %d", op)
	}

	next := make(map[string]Override, len(current)+1)
	for key, item := range current {
		next[key] = item
	}
	if keep {
		next[id] = override
	} else {
		delete(next, id)
	}
	if _, conflict := AppBindingConflict(next, mac); conflict {
		return Override{}, false, errors.New(i18n.T(i18n.ShortcutInUse))
	}
	if resolved := AppBindings(next, mac)[id]; resolved != "" {
		for _, global := range globals {
			if global != "" && ActionMatches(id, resolved, global) {
				return Override{}, false, errors.New(i18n.T(i18n.ShortcutInUse))
			}
		}
	}
	if !keep {
		return Override{}, false, nil
	}
	return override, true, nil
}

// NextGlobal validates a change to a global action and returns the raw stored
// binding plus its disabled flag. stored is the raw setting value; an empty
// value is the legacy disabled form. otherGlobals lists the other enabled
// global bindings, and apps supplies in-app overrides that must not be
// shadowed. A collision fails with the localized in-use error.
func NextGlobal(action Action, stored string, disabled bool, op Operation, value any, otherGlobals []string, apps map[string]Override, mac bool) (binding string, off bool, err error) {
	if action.Scope != ScopeGlobal {
		return "", false, fmt.Errorf("not a global shortcut %q", action.ID)
	}
	stored = strings.TrimSpace(stored)
	def := DefaultBinding(action, mac)
	currentlyOff := disabled || stored == ""
	switch op {
	case OpBinding:
		if !action.Customizable {
			return "", false, ErrActionFixed
		}
		text, ok := value.(string)
		if !ok {
			return "", false, fmt.Errorf("global shortcut %q expects a string binding", action.ID)
		}
		if strings.TrimSpace(text) == "" {
			return NextGlobal(action, stored, disabled, OpReset, true, otherGlobals, apps, mac)
		}
		combo, err := NormalizeBinding(text)
		if err != nil {
			return "", false, err
		}
		binding, off = combo, currentlyOff
	case OpEnabled:
		enabled, ok := value.(bool)
		if !ok {
			return "", false, fmt.Errorf("global shortcut %q expects an enabled flag", action.ID)
		}
		if stored == "" {
			stored = def
		}
		binding, off = stored, !enabled
	case OpReset:
		binding, off = def, false
	default:
		return "", false, fmt.Errorf("unknown shortcut operation %d", op)
	}
	if !off && globalConflict(binding, otherGlobals, apps, mac) {
		return "", false, errors.New(i18n.T(i18n.ShortcutInUse))
	}
	return binding, off, nil
}

func globalConflict(combo string, otherGlobals []string, apps map[string]Override, mac bool) bool {
	for _, other := range otherGlobals {
		if other != "" && Equal(combo, other) {
			return true
		}
	}
	for id, binding := range AppBindings(apps, mac) {
		if ActionMatches(id, binding, combo) {
			return true
		}
	}
	return false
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
func AppBindingConflict(overrides map[string]Override, mac bool) (string, bool) {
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
			return first, true
		}
		owner[key] = action.ID
	}
	return "", false
}
