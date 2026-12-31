//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestSearchModeSuppressesDisabledArrowNavigation(t *testing.T) {
	shortcuts := presentation.DefaultPanelShortcuts()
	shortcuts.MoveUpEnabled = false
	shortcuts.MoveDownEnabled = false
	nav := functionModifier | numericPadModifier
	for _, key := range []uint16{keyUpArrow, keyDownArrow} {
		action, handled := searchModeKeyActionWith(shortcuts, key, nav, true)
		if action != "suppress" || !handled {
			t.Errorf("disabled arrow %d = %q, %v; want suppress, true", key, action, handled)
		}
	}
}

func TestSearchKeepsKey(t *testing.T) {
	cases := []struct {
		name       string
		key        uint16
		flags      uint64
		markedText bool
		want       bool
	}{
		{name: "return runs shortcuts without marked text", key: keyReturn, want: false},
		{name: "enter runs shortcuts without marked text", key: keyEnter, want: false},
		{name: "return confirms marked text", key: keyReturn, markedText: true, want: true},
		{name: "enter confirms marked text", key: keyEnter, markedText: true, want: true},
		{name: "space edits the query", key: keySpace, want: true},
		{name: "tab edits the query", key: keyTab, want: true},
		{name: "backspace edits the query", key: keyDelete, want: true},
		{name: "forward delete edits the query", key: keyForwardDelete, want: true},
		{name: "escape stays with the field", key: keyEscape, want: true},
		{name: "left edits the query", key: keyLeftArrow, want: true},
		{name: "right edits the query", key: keyRightArrow, want: true},
		{name: "home edits the query", key: keyHome, want: true},
		{name: "end edits the query", key: keyEnd, want: true},
		{name: "letters are not reserved", key: keyC, want: false},
		{name: "command return runs shortcuts", key: keyReturn, flags: commandModifier, want: false},
		{name: "shift return runs shortcuts", key: keyReturn, flags: shiftModifier, want: false},
		{name: "command return keeps marked text out", key: keyReturn, flags: commandModifier, markedText: true, want: false},
		{name: "command space runs shortcuts", key: keySpace, flags: commandModifier, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := searchKeepsKey(tc.key, tc.flags, tc.markedText); got != tc.want {
				t.Errorf("searchKeepsKey(%d, %#x, %v) = %v, want %v", tc.key, tc.flags, tc.markedText, got, tc.want)
			}
		})
	}
}

func TestSearchModeKeyAction(t *testing.T) {
	nav := functionModifier | numericPadModifier
	cases := []struct {
		name        string
		key         uint16
		flags       uint64
		searchEmpty bool
		action      string
		handled     bool
	}{
		{name: "plain up moves the selection", key: keyUpArrow, flags: nav, action: "previousRow", handled: true},
		{name: "plain down moves the selection", key: keyDownArrow, flags: nav, action: "nextRow", handled: true},
		{name: "shift up stays in the field", key: keyUpArrow, flags: shiftModifier | nav, handled: false},
		{name: "command up stays in the field", key: keyUpArrow, flags: commandModifier | nav, handled: false},
		{name: "left edits the query", key: keyLeftArrow, flags: nav, handled: false},
		{name: "right edits the query", key: keyRightArrow, flags: nav, handled: false},
		{name: "return activates", key: keyReturn, action: "activate", handled: true},
		{name: "enter activates", key: keyEnter, action: "activate", handled: true},
		{name: "command return falls through", key: keyReturn, flags: commandModifier, handled: false},
		{name: "backspace deletes when empty", key: keyDelete, searchEmpty: true, action: "delete", handled: true},
		{name: "forward delete deletes when empty", key: keyForwardDelete, searchEmpty: true, action: "delete", handled: true},
		{name: "backspace edits while searching", key: keyDelete, searchEmpty: false, handled: false},
		{name: "plain space is not claimed here", key: keySpace, handled: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action, handled := searchModeKeyAction(tc.key, tc.flags, tc.searchEmpty)
			if action != tc.action || handled != tc.handled {
				t.Errorf("searchModeKeyAction() = %q, %v; want %q, %v", action, handled, tc.action, tc.handled)
			}
		})
	}
}
