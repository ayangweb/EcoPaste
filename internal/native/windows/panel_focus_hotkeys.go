//go:build windows

package windows

import (
	"strconv"
	"strings"
)

// PanelHotKey identifies one global shortcut combination by the same modifier
// mask used by the panel focus hook and its Windows virtual-key code.
type PanelHotKey struct {
	Modifiers  uint32
	VirtualKey uint32
}

// ParsePanelHotKey converts a shortcut in NSGo's normalized key form into the
// combination RegisterHotKey expects. It mirrors NSGo's Windows globalHotKey
// mapping and also covers the numeric keypad keys EcoPaste can record.
func ParsePanelHotKey(key string) (PanelHotKey, bool) {
	key = strings.TrimSpace(strings.ToLower(key))
	if key == "" {
		return PanelHotKey{}, false
	}
	var modifiers []string
	name := key
	switch {
	case key == "+":
		name = "+"
	case strings.HasSuffix(key, "++"):
		modifiers = strings.Split(strings.TrimSuffix(key, "++"), "+")
		name = "+"
	default:
		if index := strings.LastIndexByte(key, '+'); index >= 0 {
			modifiers = strings.Split(key[:index], "+")
			name = key[index+1:]
		}
	}
	if name == "" {
		return PanelHotKey{}, false
	}
	var mods uint32
	for _, modifier := range modifiers {
		switch modifier {
		case "mod", "ctrl", "control":
			mods |= panelModCtrl
		case "alt":
			mods |= panelModAlt
		case "shift":
			mods |= panelModShift
		case "meta", "command", "cmd":
			mods |= panelModWin
		default:
			return PanelHotKey{}, false
		}
	}
	vk, ok := panelVirtualKey(name)
	if !ok {
		return PanelHotKey{}, false
	}
	return PanelHotKey{Modifiers: mods, VirtualKey: vk}, true
}

func panelVirtualKey(name string) (uint32, bool) {
	if len(name) == 1 {
		c := name[0]
		switch {
		case c >= 'a' && c <= 'z':
			return uint32(c - 'a' + 'A'), true
		case c >= '0' && c <= '9':
			return uint32(c), true
		}
	}
	if strings.HasPrefix(name, "f") {
		if number, err := strconv.Atoi(name[1:]); err == nil && number >= 1 && number <= 24 {
			return uint32(0x6f + number), true
		}
	}
	if vk, ok := panelSpecialKeys[name]; ok {
		return vk, true
	}
	return 0, false
}

var panelSpecialKeys = map[string]uint32{
	"backspace": 0x08, "tab": 0x09, "enter": 0x0D, "return": 0x0D,
	"escape": 0x1B, "esc": 0x1B, "space": 0x20,
	"pageup": 0x21, "pagedown": 0x22, "end": 0x23, "home": 0x24,
	"left": 0x25, "up": 0x26, "right": 0x27, "down": 0x28,
	"arrowleft": 0x25, "arrowup": 0x26, "arrowright": 0x27, "arrowdown": 0x28,
	"delete":         0x2E,
	";":              0xBA,
	"=":              0xBB,
	",":              0xBC,
	"-":              0xBD,
	".":              0xBE,
	"/":              0xBF,
	"`":              0xC0,
	"[":              0xDB,
	"\\":             0xDC,
	"]":              0xDD,
	"'":              0xDE,
	"+":              0x6B,
	"plus":           0xBB,
	"minus":          0xBD,
	"numpad0":        0x60,
	"numpad1":        0x61,
	"numpad2":        0x62,
	"numpad3":        0x63,
	"numpad4":        0x64,
	"numpad5":        0x65,
	"numpad6":        0x66,
	"numpad7":        0x67,
	"numpad8":        0x68,
	"numpad9":        0x69,
	"numpadmultiply": 0x6A,
	"numpadadd":      0x6B,
	"numpadsubtract": 0x6D,
	"numpaddecimal":  0x6E,
	"numpaddivide":   0x6F,
}
