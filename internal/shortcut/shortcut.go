// Package shortcut defines the platform-independent rules for stored global
// shortcuts: supported key names, standalone function keys, modifier
// normalization and the recording state machine. Platform layers provide key
// codes and visible glyphs.
package shortcut

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

var modifiers = map[string]struct{}{
	"command": {}, "control": {}, "alt": {}, "shift": {},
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

// Same reports whether two stored shortcut strings are equal apart from case
// and surrounding whitespace.
func Same(left, right string) bool {
	return strings.EqualFold(strings.TrimSpace(left), strings.TrimSpace(right))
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

// Complete turns the held keys into a stored shortcut. Incomplete or
// disallowed combinations return an empty value and leave the capture running.
func (r *Recording) Complete() string {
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
	if !hasPrimary && !IsStandaloneKey(r.key) {
		return ""
	}
	parts := make([]string, 0, len(r.modifiers)+1)
	for _, name := range r.modifiers {
		parts = append(parts, strings.ToUpper(name[:1])+name[1:])
	}
	parts = append(parts, storageKey(r.key))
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
	switch strings.ToLower(name) {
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
	case "esc":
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

// NormalizeBinding validates one shortcut and returns its stored form. An
// empty value disables the binding. Shared by global and in-app shortcuts.
func NormalizeBinding(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", nil
	}
	parts := strings.Split(trimmed, "+")
	key := parts[len(parts)-1]
	if key == "" {
		return "", errors.New(i18n.T(i18n.ShortcutMissingKey))
	}
	primary := strings.ToLower(key)
	if len(parts) == 1 {
		if IsSupportedKey(primary) && IsStandaloneKey(primary) {
			return trimmed, nil
		}
		return "", errors.New(i18n.T(i18n.ShortcutMissingModifier))
	}
	if !IsSupportedKey(primary) {
		return "", fmt.Errorf(i18n.T(i18n.ShortcutUnsupportedKey), key)
	}
	hasPrimaryModifier := false
	for _, modifier := range parts[:len(parts)-1] {
		name := strings.ToLower(strings.TrimSpace(modifier))
		if !IsModifier(name) {
			return "", fmt.Errorf(i18n.T(i18n.ShortcutUnsupportedMod), modifier)
		}
		if name != "shift" {
			hasPrimaryModifier = true
		}
	}
	if !hasPrimaryModifier && !IsStandaloneKey(primary) {
		return "", errors.New(i18n.T(i18n.ShortcutNeedsPrimaryMod))
	}
	return trimmed, nil
}

// Canonical returns a comparison form of a shortcut: modifier aliases are
// unified (cmd/meta to command, ctrl to control, option to alt), modifiers
// follow the stored order and key names use the stored vocabulary. It lets
// settings values and platform key presses compare regardless of spelling.
func Canonical(value string) string {
	parts := strings.Split(strings.TrimSpace(value), "+")
	held := map[string]bool{}
	key := ""
	for index, part := range parts {
		part = strings.ToLower(strings.TrimSpace(part))
		if part == "" {
			continue
		}
		if index == len(parts)-1 && !IsModifier(part) {
			key = canonicalKey(part)
			continue
		}
		held[canonicalModifier(part)] = true
	}
	ordered := make([]string, 0, len(held)+1)
	for _, modifier := range []string{"command", "control", "alt", "shift"} {
		if held[modifier] {
			ordered = append(ordered, modifier)
		}
	}
	if key != "" {
		ordered = append(ordered, key)
	}
	return strings.Join(ordered, "+")
}

func canonicalModifier(name string) string {
	switch name {
	case "cmd", "meta", "super":
		return "command"
	case "ctrl":
		return "control"
	case "option":
		return "alt"
	}
	return name
}

func canonicalKey(key string) string {
	switch key {
	case "return":
		return "enter"
	case "escape":
		return "esc"
	case "up":
		return "arrowup"
	case "down":
		return "arrowdown"
	case "left":
		return "arrowleft"
	case "right":
		return "arrowright"
	case "del":
		return "delete"
	}
	return key
}

// Equal reports whether two shortcut strings describe the same key press
// regardless of modifier order, aliases or letter case.
func Equal(left, right string) bool {
	return Canonical(left) == Canonical(right)
}
