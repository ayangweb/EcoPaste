//go:build linux

package desktopapp

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// linuxPortalTrigger converts a stored shortcut into the trigger syntax of the
// XDG GlobalShortcuts portal. Unlike NSGo's registration, the trigger is stable
// for a stored binding so the portal can match existing grants by shortcut ID.
func linuxPortalTrigger(value string) (string, bool) {
	normalized := shortcut.NSGoKey(value)
	if normalized == "" {
		return "", false
	}
	var key string
	var modifierParts []string
	if strings.HasSuffix(normalized, "++") {
		key = "+"
		base := strings.TrimSuffix(normalized, "++")
		if base != "" {
			modifierParts = strings.Split(base, "+")
		}
	} else {
		parts := strings.Split(normalized, "+")
		key = parts[len(parts)-1]
		modifierParts = parts[:len(parts)-1]
	}
	name, ok := portalKeyName(key)
	if !ok {
		return "", false
	}
	var ctrl, alt, shift, logo bool
	for _, part := range modifierParts {
		switch part {
		case "mod", "ctrl", "control":
			ctrl = true
		case "alt", "option":
			alt = true
		case "shift":
			shift = true
		case "meta", "cmd", "command":
			logo = true
		default:
			return "", false
		}
	}
	mods := make([]string, 0, 5)
	if ctrl {
		mods = append(mods, "CTRL")
	}
	if alt {
		mods = append(mods, "ALT")
	}
	if shift {
		mods = append(mods, "SHIFT")
	}
	if logo {
		mods = append(mods, "LOGO")
	}
	return strings.Join(append(mods, name), "+"), true
}

// portalShortcutID derives the stable shortcut ID from the action and trigger.
// GNOME keeps the per-app grants keyed by shortcut ID, so unchanged bindings
// keep their ID across re-registrations and no longer prompt on every restart
// or after cancelling shortcut recording. A changed trigger gets a new ID,
// which asks the compositor to confirm the new binding.
func portalShortcutID(action, trigger string) string {
	return action + "-" + strings.ReplaceAll(trigger, "+", "-")
}

func portalKeyName(name string) (string, bool) {
	if name == "+" {
		return "plus", true
	}
	if len(name) == 1 {
		c := name[0]
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			return name, true
		}
	}
	if strings.HasPrefix(name, "f") && len(name) > 1 {
		n := 0
		for _, digit := range name[1:] {
			if digit < '0' || digit > '9' {
				return "", false
			}
			n = n*10 + int(digit-'0')
		}
		if n >= 1 && n <= 35 {
			return "F" + name[1:], true
		}
	}
	if key, ok := portalSpecialKeys[name]; ok {
		return key, true
	}
	return "", false
}

var portalSpecialKeys = map[string]string{
	"backspace": "BackSpace", "tab": "Tab", "enter": "Return", "escape": "Escape", "space": "space",
	"insert": "Insert", "delete": "Delete", "home": "Home", "end": "End", "pageup": "Page_Up", "pagedown": "Page_Down",
	"left": "Left", "up": "Up", "right": "Right", "down": "Down",
	";": "semicolon", "=": "equal", ",": "comma", "-": "minus", "minus": "minus", ".": "period", "/": "slash",
	"`": "grave", "[": "bracketleft", "\\": "backslash", "]": "bracketright", "'": "apostrophe",
	"plus": "plus",
}
