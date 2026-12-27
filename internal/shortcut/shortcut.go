// Package shortcut defines the platform-independent rules for stored global
// shortcuts: supported key names, standalone function keys, modifier
// normalization and the recording state machine. Platform layers provide key
// codes and visible glyphs.
package shortcut

import (
	"strings"
)

var modifiers = map[string]struct{}{
	"command": {}, "control": {}, "alt": {}, "shift": {},
}

// numpadKeys maps recorder key names to stored shortcut key names for numeric
// keypad keys. They stay distinct from the main-row digits and symbols because
// Windows registers the keypad as separate virtual keys.
var numpadKeys = map[string]string{
	"numpad0":        "Numpad0",
	"numpad1":        "Numpad1",
	"numpad2":        "Numpad2",
	"numpad3":        "Numpad3",
	"numpad4":        "Numpad4",
	"numpad5":        "Numpad5",
	"numpad6":        "Numpad6",
	"numpad7":        "Numpad7",
	"numpad8":        "Numpad8",
	"numpad9":        "Numpad9",
	"numpadadd":      "NumpadAdd",
	"numpadsubtract": "NumpadSubtract",
	"numpadmultiply": "NumpadMultiply",
	"numpaddivide":   "NumpadDivide",
	"numpaddecimal":  "NumpadDecimal",
}

// NumpadCodeKey maps a physical numpad key's KeyboardEvent.code to the
// lowercase key name recorded by the shortcut recorder.
func NumpadCodeKey(code string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(code))
	if _, ok := numpadKeys[key]; ok {
		return key, true
	}
	return "", false
}

// IsNumpadKey reports whether name is a numeric keypad key name.
func IsNumpadKey(name string) bool {
	_, ok := numpadKeys[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

// UsesNumpadKey reports whether value's non-modifier key is a keypad key.
func UsesNumpadKey(value string) bool {
	normalized := NSGoKey(value)
	if normalized == "" {
		return false
	}
	parts := strings.Split(normalized, "+")
	return IsNumpadKey(parts[len(parts)-1])
}

// IsModifier reports whether name is a supported modifier, case-insensitively.
func IsModifier(name string) bool {
	_, ok := modifiers[strings.ToLower(name)]
	return ok
}

// IsSupportedKey reports whether key can be part of a stored shortcut. key is
// expected in lower case, matching the recorder's names.
func IsSupportedKey(key string) bool {
	if len(key) == 1 && strings.Contains("abcdefghijklmnopqrstuvwxyz0123456789-=[]\\;',./`", key) {
		return true
	}
	switch key {
	case "space", "tab", "enter", "backspace", "delete", "esc", "escape",
		"home", "end", "pageup", "pagedown", "arrowup", "arrowdown", "arrowleft", "arrowright":
		return true
	}
	if IsNumpadKey(key) {
		return true
	}
	return functionKey(key)
}

// IsStandaloneKey reports whether key can be used without a primary modifier.
func IsStandaloneKey(key string) bool {
	switch strings.ToLower(key) {
	case "f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12":
		return true
	}
	return false
}

func functionKey(key string) bool {
	switch key {
	case "f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10",
		"f11", "f12", "f13", "f14", "f15", "f16", "f17", "f18", "f19", "f20":
		return true
	default:
		return false
	}
}

// Same reports whether two stored shortcut strings are equal apart from case,
// surrounding whitespace and equivalent key aliases such as Esc and Escape.
func Same(left, right string) bool {
	return NSGoKey(left) == NSGoKey(right)
}

// NSGoKey formats a stored shortcut for NSGo's RegisterHotKey and OnKey. NSGo
// already normalizes modifiers; its key vocabulary uses direction names while
// the settings contract uses Arrow names, and Escape instead of Esc.
func NSGoKey(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	parts := strings.Split(strings.ToLower(strings.ReplaceAll(value, " ", "")), "+")
	last := len(parts) - 1
	switch parts[last] {
	case "arrowup":
		parts[last] = "up"
	case "arrowdown":
		parts[last] = "down"
	case "arrowleft":
		parts[last] = "left"
	case "arrowright":
		parts[last] = "right"
	case "esc":
		parts[last] = "escape"
	}
	return strings.Join(parts, "+")
}

// Recording is one shortcut capture in progress. It is independent of any
// platform event model so the key sequence and its stored form can be tested
// with plain values.
type Recording struct {
	modifiers []string
	key       string
}

// Modifiers returns the currently held modifiers in canonical order.
func (r *Recording) Modifiers() []string {
	return r.modifiers
}

// UpdateModifiers replaces the held modifier set. The non-modifier key is kept,
// so modifiers can be pressed after the key and still form the same
// combination.
func (r *Recording) UpdateModifiers(held []string) {
	var command, control, alt, shift bool
	for _, name := range held {
		switch strings.ToLower(name) {
		case "command":
			command = true
		case "control":
			control = true
		case "alt":
			alt = true
		case "shift":
			shift = true
		}
	}
	next := make([]string, 0, 4)
	if command {
		next = append(next, "command")
	}
	if control {
		next = append(next, "control")
	}
	if alt {
		next = append(next, "alt")
	}
	if shift {
		next = append(next, "shift")
	}
	r.modifiers = next
}

// Press records a key that was pressed down. Key repeat does not toggle the
// key off; release removes it.
func (r *Recording) Press(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	if strings.EqualFold(r.key, name) {
		return
	}
	r.key = name
}

// Key returns the non-modifier key currently down.
func (r *Recording) Key() string {
	return r.key
}

// HoldsKey reports whether name is the non-modifier key currently down.
func (r *Recording) HoldsKey(name string) bool {
	return name != "" && strings.EqualFold(r.key, strings.TrimSpace(name))
}

// Release removes the non-modifier key when it is the one being held.
func (r *Recording) Release(name string) {
	if r.HoldsKey(name) {
		r.key = ""
	}
}

// Complete turns the held keys into a stored global shortcut. Incomplete or
// disallowed combinations return an empty value and leave the capture running.
func (r *Recording) Complete() string {
	return r.CompleteFor(ScopeGlobal)
}

// CompleteFor turns the held keys into a stored shortcut for scope. Window
// shortcuts also accept standalone functional keys such as Enter, Space, Delete
// and the arrow keys.
func (r *Recording) CompleteFor(scope Scope) string {
	if r.key == "" {
		return ""
	}
	hasPrimary := false
	for _, name := range r.modifiers {
		if name != "shift" {
			hasPrimary = true
			break
		}
	}
	key := strings.ToLower(strings.TrimSpace(r.key))
	standalone := len(r.modifiers) == 0 && (IsStandaloneKey(key) || (scope == ScopeWindow && IsWindowStandaloneKey(key)))
	if standalone {
		// A single function or functional key keeps its own name without a modifier.
	} else if len(r.modifiers) > 0 {
		if !hasPrimary && !IsStandaloneKey(key) {
			return ""
		}
	} else {
		return ""
	}
	parts := make([]string, 0, len(r.modifiers)+1)
	for _, name := range r.modifiers {
		parts = append(parts, strings.ToUpper(name[:1])+name[1:])
	}
	parts = append(parts, storageKey(key))
	return strings.Join(parts, "+")
}

// ModifiersReduced reports whether before contained modifiers that are no
// longer down in after. Releasing a modifier finalizes the currently held
// combination instead of dropping the non-modifier key.
func ModifiersReduced(before, after []string) bool {
	if len(after) >= len(before) {
		return false
	}
	for _, name := range before {
		if !containsName(after, name) {
			return true
		}
	}
	return false
}

func containsName(names []string, target string) bool {
	for _, name := range names {
		if name == target {
			return true
		}
	}
	return false
}

// storageKey maps recorder names to the key names used by stored shortcuts.
func storageKey(name string) string {
	lower := strings.ToLower(name)
	if stored, ok := numpadKeys[lower]; ok {
		return stored
	}
	switch lower {
	case "enter":
		return "Enter"
	case "tab":
		return "Tab"
	case "space":
		return "Space"
	case "backspace":
		return "Backspace"
	case "delete":
		return "Delete"
	case "esc", "escape":
		return "Esc"
	case "arrowup":
		return "ArrowUp"
	case "arrowdown":
		return "ArrowDown"
	case "arrowleft":
		return "ArrowLeft"
	case "arrowright":
		return "ArrowRight"
	case "home":
		return "Home"
	case "end":
		return "End"
	case "pageup":
		return "PageUp"
	case "pagedown":
		return "PageDown"
	}
	return strings.ToUpper(name)
}
