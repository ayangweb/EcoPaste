//go:build darwin

package macos

import "github.com/ayangweb/EcoPaste/internal/presentation"

// historyKeyAction maps a key press to a panel action using the default
// bindings.
func historyKeyAction(key uint16, flags uint64, row presentation.HistoryRow) (string, bool) {
	return historyKeyActionWith(defaultPanelKeymap(), key, flags, row)
}

// historyKeyActionWith maps a key press to a panel action using the panel's
// effective bindings. Customizable actions are matched by their recorded
// combination first; Enter, Space and delete keep fixed keys and honor their
// enable switches; Escape and navigation stay fixed.
func historyKeyActionWith(km panelKeymap, key uint16, flags uint64, row presentation.HistoryRow) (string, bool) {
	if action, handled := km.customAction(keyCombo(key, flags), row); handled {
		return action, true
	}
	if action, handled := activationKeyAction(km, key); handled {
		return action, true
	}
	if action, handled := editKeyAction(km, key, flags); handled {
		return action, true
	}
	if action, handled := navigationKeyAction(key, flags); handled {
		return action, true
	}
	return "", false
}

func activationKeyAction(km panelKeymap, key uint16) (string, bool) {
	if key != keyReturn && key != keyEnter {
		return "", false
	}
	if !km.enabled("activate") {
		return "", false
	}
	return "activate", true
}

func editKeyAction(km panelKeymap, key uint16, flags uint64) (string, bool) {
	unmodified := userModifiers(flags) == 0
	switch {
	case key == keySpace && unmodified:
		if km.enabled("preview") {
			return "preview", true
		}
	case key == keyEscape:
		return "hide", true
	case key == keyDelete || key == keyForwardDelete:
		if km.enabled("delete") {
			return "delete", true
		}
	}
	return "", false
}

// navigationKeyAction maps the navigation keys while ignoring the Function
// and NumericPad flags AppKit attaches to every arrow and navigation key.
// Treating those synthetic flags as real modifiers made plain Up/Down look
// like page keys and plain Left/Right jump to the ends of the list.
func navigationKeyAction(key uint16, flags uint64) (string, bool) {
	commandOnly := commandShortcut(flags)
	unmodified := userModifiers(flags) == 0
	switch {
	case key == keyHome && unmodified ||
		key == keyUpArrow && commandOnly:
		return "firstRow", true
	case key == keyEnd && unmodified ||
		key == keyDownArrow && commandOnly:
		return "lastRow", true
	case key == keyPageUp && unmodified:
		return "pageUp", true
	case key == keyPageDown && unmodified:
		return "pageDown", true
	case key == keyUpArrow && unmodified:
		return "previousRow", true
	case key == keyDownArrow && unmodified:
		return "nextRow", true
	}
	return "", false
}

// commandDigitIndex maps Command-1 through Command-0 to an offset from the
// first visible row.
func commandDigitIndex(key uint16) (int, bool) {
	switch key {
	case key1:
		return 0, true
	case key2:
		return 1, true
	case key3:
		return 2, true
	case key4:
		return 3, true
	case key5:
		return 4, true
	case key6:
		return 5, true
	case key7:
		return 6, true
	case key8:
		return 7, true
	case key9:
		return 8, true
	case key0:
		return 9, true
	}
	return 0, false
}

// visibleDigitIndex resolves a Command-digit to an absolute row relative to the
// first visible row, so quick paste follows the scroll position: whichever row
// is at the top of the viewport becomes Command-1.
func visibleDigitIndex(key uint16, firstVisible, rowCount int) (int, bool) {
	offset, ok := commandDigitIndex(key)
	if !ok || firstVisible < 0 {
		return 0, false
	}
	index := firstVisible + offset
	if index >= rowCount {
		return 0, false
	}
	return index, true
}

// userModifiers returns the modifiers a person is actually holding. AppKit
// reports the Function and NumericPad bits for arrow and navigation keys,
// so they must be masked out before a key is matched against a shortcut.
func userModifiers(flags uint64) uint64 {
	return flags & (shiftModifier | controlModifier | alternateModifier | commandModifier)
}

// commandShortcut reports whether Command is the only modifier pressed.
func commandShortcut(flags uint64) bool {
	return userModifiers(flags) == commandModifier
}

// rowOpenable reports whether the open action has a target: URLs, email
// addresses, local paths, and file lists.
func rowOpenable(row presentation.HistoryRow) bool {
	switch row.Kind {
	case "files":
		return true
	case "text":
		return row.SubKind == "url" || row.SubKind == "email" || row.SubKind == "path"
	}
	return false
}
