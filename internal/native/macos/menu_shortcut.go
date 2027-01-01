//go:build darwin

package macos

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func menuShortcut(keys string) (string, uint64) {
	parts := strings.Split(shortcut.NSGoKey(keys), "+")
	var modifiers uint64
	for _, part := range parts[:len(parts)-1] {
		switch part {
		case "command":
			modifiers |= commandModifier
		case "control":
			modifiers |= controlModifier
		case "alt":
			modifiers |= alternateModifier
		case "shift":
			modifiers |= shiftModifier
		}
	}
	key := parts[len(parts)-1]
	if utf8.RuneCountInString(key) == 1 {
		return key, modifiers
	}
	if strings.HasPrefix(key, "f") {
		if n, err := strconv.Atoi(key[1:]); err == nil && n >= 1 && n <= 24 {
			return string(rune(0xf704 + n - 1)), modifiers
		}
	}
	return map[string]string{
		"enter": "\r", "tab": "\t", "space": " ", "backspace": "\b", "escape": "\x1b",
		"up": "\uf700", "down": "\uf701", "left": "\uf702", "right": "\uf703",
		"delete": "\uf728", "home": "\uf729", "end": "\uf72b", "pageup": "\uf72c", "pagedown": "\uf72d",
	}[key], modifiers
}
