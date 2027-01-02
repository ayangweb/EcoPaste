//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestHistoryKeyAction(t *testing.T) {
	text := presentation.HistoryRow{Kind: "text"}
	files := presentation.HistoryRow{Kind: "files"}
	image := presentation.HistoryRow{Kind: "image"}
	cases := []struct {
		name    string
		key     uint16
		flags   uint64
		row     presentation.HistoryRow
		action  string
		handled bool
	}{
		{name: "return activates", key: keyReturn, row: text, action: "activate", handled: true},
		{name: "enter activates", key: keyEnter, row: files, action: "activate", handled: true},
		{name: "command P pins window", key: keyP, flags: commandModifier, row: text, action: "toggleWindowPinned", handled: true},
		{name: "command T pins item", key: keyT, flags: commandModifier, row: text, action: "togglePinned", handled: true},
		{name: "command D favorites item", key: keyD, flags: commandModifier, row: text, action: "toggleFavorite", handled: true},
		{name: "command M edits note", key: keyM, flags: commandModifier, row: text, action: "editNote", handled: true},
		{name: "command N creates group", key: keyN, flags: commandModifier, row: presentation.HistoryRow{}, action: "newGroup", handled: true},
		{name: "command O opens link", key: keyO, flags: commandModifier, row: presentation.HistoryRow{Kind: "text", SubKind: "url"}, action: "open", handled: true},
		{name: "command O opens email", key: keyO, flags: commandModifier, row: presentation.HistoryRow{Kind: "text", SubKind: "email"}, action: "open", handled: true},
		{name: "command O reveals path", key: keyO, flags: commandModifier, row: presentation.HistoryRow{Kind: "text", SubKind: "path"}, action: "reveal", handled: true},
		{name: "command O reveals files", key: keyO, flags: commandModifier, row: files, action: "reveal", handled: true},
		{name: "command O ignores plain text", key: keyO, flags: commandModifier, row: text, handled: false},
		{name: "command O ignores images", key: keyO, flags: commandModifier, row: image, handled: false},
		{name: "plain O falls through", key: keyO, row: presentation.HistoryRow{Kind: "text", SubKind: "url"}, handled: false},
		{name: "plain P falls through", key: keyP, row: text, handled: false},
		{name: "plain T falls through", key: keyT, row: text, handled: false},
		{name: "plain space previews", key: keySpace, row: image, action: "preview", handled: true},
		{name: "option space falls through", key: keySpace, flags: alternateModifier, row: image, handled: false},
		{name: "escape hides", key: keyEscape, row: text, action: "hide", handled: true},
		{name: "delete removes", key: keyDelete, row: text, action: "delete", handled: true},
		{name: "forward delete removes", key: keyForwardDelete, flags: functionModifier | numericPadModifier, row: text, action: "delete", handled: true},
		{name: "home selects first", key: keyHome, row: text, action: "firstRow", handled: true},
		{name: "end selects last", key: keyEnd, row: text, action: "lastRow", handled: true},
		{name: "page up moves up", key: keyPageUp, row: text, action: "pageUp", handled: true},
		{name: "page down moves down", key: keyPageDown, row: text, action: "pageDown", handled: true},
		// AppKit reports Function|NumericPad for every arrow/navigation key,
		// so these cases use the real modifier flags a keyDown carries.
		{name: "plain up moves one row", key: keyUpArrow, flags: functionModifier | numericPadModifier, row: text, action: "previousRow", handled: true},
		{name: "plain down moves one row", key: keyDownArrow, flags: functionModifier | numericPadModifier, row: text, action: "nextRow", handled: true},
		{name: "plain left selects previous collection", key: keyLeftArrow, flags: functionModifier | numericPadModifier, row: text, action: "previousCollection", handled: true},
		{name: "plain right selects next collection", key: keyRightArrow, flags: functionModifier | numericPadModifier, row: text, action: "nextCollection", handled: true},
		{name: "plain up without nav flags moves one row", key: keyUpArrow, row: text, action: "previousRow", handled: true},
		{name: "shift up falls through", key: keyUpArrow, flags: shiftModifier | functionModifier | numericPadModifier, row: text, handled: false},
		{name: "command up selects first", key: keyUpArrow, flags: commandModifier | functionModifier | numericPadModifier, row: text, action: "firstRow", handled: true},
		{name: "command down selects last", key: keyDownArrow, flags: commandModifier | functionModifier | numericPadModifier, row: text, action: "lastRow", handled: true},
		{name: "command home falls through", key: keyHome, flags: commandModifier | functionModifier | numericPadModifier, row: text, handled: false},
		{name: "command C copies", key: keyC, flags: commandModifier, row: text, action: "copy", handled: true},
		{name: "option command C copies plain text", key: keyC, flags: commandModifier | alternateModifier, row: text, action: "copyPlain", handled: true},
		{name: "option command C falls back for images", key: keyC, flags: commandModifier | alternateModifier, row: image, action: "copy", handled: true},
		{name: "command V activates", key: keyV, flags: commandModifier, row: files, action: "activate", handled: true},
		{name: "option command V preserves text formatting", key: keyV, flags: commandModifier | alternateModifier, row: text, action: "activate", handled: true},
		{name: "option command V preserves files", key: keyV, flags: commandModifier | alternateModifier, row: files, action: "activate", handled: true},
		{name: "option command V activates images", key: keyV, flags: commandModifier | alternateModifier, row: image, action: "activate", handled: true},
		{name: "command F focuses search", key: keyF, flags: commandModifier, row: text, action: "focusSearch", handled: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action, handled := historyKeyAction(tc.key, tc.flags, tc.row)
			if action != tc.action || handled != tc.handled {
				t.Errorf("historyKeyAction() = %q, %v; want %q, %v", action, handled, tc.action, tc.handled)
			}
		})
	}
}

// TestNavigationIgnoresSyntheticFlags locks in the fix for arrow navigation:
// AppKit reports Function and NumericPad for arrow/navigation keys, and the
// panel must not read those bits as user-held modifiers.
func TestNavigationIgnoresSyntheticFlags(t *testing.T) {
	nav := functionModifier | numericPadModifier
	cases := []struct {
		name   string
		key    uint16
		flags  uint64
		action string
	}{
		{"plain up steps back one row", keyUpArrow, nav, "previousRow"},
		{"plain down steps forward one row", keyDownArrow, nav, "nextRow"},
		{"plain left selects previous collection", keyLeftArrow, nav, "previousCollection"},
		{"plain right selects next collection", keyRightArrow, nav, "nextCollection"},
		{"command up selects first row", keyUpArrow, commandModifier | nav, "firstRow"},
		{"command down selects last row", keyDownArrow, commandModifier | nav, "lastRow"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action, handled := historyKeyAction(tc.key, tc.flags, presentation.HistoryRow{Kind: "text"})
			wantHandled := tc.action != ""
			if action != tc.action || handled != wantHandled {
				t.Errorf("historyKeyAction(%d, %#x) = %q, %v; want %q, %v",
					tc.key, tc.flags, action, handled, tc.action, wantHandled)
			}
		})
	}
}

func TestSpacePreviewHonorsSetting(t *testing.T) {
	if action, handled := historyKeyAction(keySpace, 0, presentation.HistoryRow{Kind: "text"}); action != "preview" || !handled {
		t.Errorf("space = %q, %v", action, handled)
	}
}

func TestNeedsMoreRowsNearEnd(t *testing.T) {
	cases := []struct {
		row, count int
		want       bool
	}{
		{70, 80, false},
		{72, 80, true},
		{79, 80, true},
		{-1, 80, false},
		{0, 0, false},
	}
	for _, tc := range cases {
		if got := needsMoreRows(tc.row, tc.count); got != tc.want {
			t.Errorf("needsMoreRows(%d, %d) = %v, want %v", tc.row, tc.count, got, tc.want)
		}
	}
}

func TestCommandDigitIndex(t *testing.T) {
	cases := []struct {
		key  uint16
		want int
	}{
		{key1, 0}, {key2, 1}, {key3, 2}, {key4, 3}, {key5, 4},
		{key6, 5}, {key7, 6}, {key8, 7}, {key9, 8}, {key0, 9},
	}
	for _, tc := range cases {
		got, ok := commandDigitIndex(tc.key)
		if !ok || got != tc.want {
			t.Errorf("commandDigitIndex(%d) = %d, %v; want %d, true", tc.key, got, ok, tc.want)
		}
	}
	if _, ok := commandDigitIndex(keyF); ok {
		t.Error("commandDigitIndex(F) should not match")
	}
}

func TestNavigationKeyActionsHonorSwitches(t *testing.T) {
	shortcuts := presentation.DefaultPanelShortcuts()
	shortcuts.MoveUpEnabled = false
	shortcuts.MoveDownEnabled = false
	shortcuts.JumpFirstEnabled = false
	shortcuts.JumpLastEnabled = false
	shortcuts.PageUpEnabled = false
	shortcuts.PageDownEnabled = false
	shortcuts.PreviousCollectionEnabled = false
	shortcuts.NextCollectionEnabled = false
	nav := functionModifier | numericPadModifier
	cases := []struct {
		name  string
		key   uint16
		flags uint64
	}{
		{name: "up", key: keyUpArrow, flags: nav},
		{name: "down", key: keyDownArrow, flags: nav},
		{name: "left", key: keyLeftArrow, flags: nav},
		{name: "right", key: keyRightArrow, flags: nav},
		{name: "home", key: keyHome, flags: nav},
		{name: "end", key: keyEnd, flags: nav},
		{name: "page up", key: keyPageUp, flags: nav},
		{name: "page down", key: keyPageDown, flags: nav},
		{name: "command up", key: keyUpArrow, flags: commandModifier | nav},
		{name: "command down", key: keyDownArrow, flags: commandModifier | nav},
	}
	row := presentation.HistoryRow{Kind: "text"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action, handled := historyKeyActionWith(shortcuts, tc.key, tc.flags, row)
			if action != "suppress" || !handled {
				t.Errorf("historyKeyActionWith() = %q, %v; want suppress, true", action, handled)
			}
		})
	}
}

func TestHistoryKeyActionCustomizesNavigationBindings(t *testing.T) {
	shortcuts := presentation.DefaultPanelShortcuts()
	shortcuts.MoveUp = "J"
	shortcuts.MoveDown = "K"
	shortcuts.PreviousCollection = "Control+PageUp"
	shortcuts.NextCollection = "Control+PageDown"
	nav := functionModifier | numericPadModifier
	row := presentation.HistoryRow{Kind: "text"}
	cases := []struct {
		name   string
		key    uint16
		flags  uint64
		action string
	}{
		{"J steps back one row", keyJ, 0, "previousRow"},
		{"K steps forward one row", keyK, 0, "nextRow"},
		{"control page up selects previous collection", keyPageUp, controlModifier | nav, "previousCollection"},
		{"control page down selects next collection", keyPageDown, controlModifier | nav, "nextCollection"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action, handled := historyKeyActionWith(shortcuts, tc.key, tc.flags, row)
			if action != tc.action || !handled {
				t.Errorf("historyKeyActionWith() = %q, %v; want %q, true", action, handled, tc.action)
			}
		})
	}
	for _, tc := range []struct {
		name  string
		key   uint16
		flags uint64
	}{
		{"plain up is unbound", keyUpArrow, nav},
		{"plain down is unbound", keyDownArrow, nav},
		{"plain left is unbound", keyLeftArrow, nav},
		{"plain right is unbound", keyRightArrow, nav},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if action, handled := historyKeyActionWith(shortcuts, tc.key, tc.flags, row); action != "" || handled {
				t.Errorf("replaced default %s still mapped to %q, %v", tc.name, action, handled)
			}
		})
	}
	shortcuts.MoveDownEnabled = false
	if action, handled := historyKeyActionWith(shortcuts, keyK, 0, row); action != "suppress" || !handled {
		t.Errorf("disabled custom move-down = %q, %v; want suppress, true", action, handled)
	}
	if action, handled := historyKeyActionWith(shortcuts, keyJ, 0, row); action != "previousRow" || !handled {
		t.Errorf("enabled custom move-up = %q, %v; want previousRow, true", action, handled)
	}

	// Moving item navigation off ArrowUp frees that key for another action.
	freed := presentation.DefaultPanelShortcuts()
	freed.MoveUp = "J"
	freed.Copy = "ArrowUp"
	if action, handled := historyKeyActionWith(freed, keyUpArrow, nav, row); action != "copy" || !handled {
		t.Errorf("released ArrowUp bound to Copy = %q, %v; want copy, true", action, handled)
	}
	// The fixed Shift+Arrow range-selection gesture still falls through after
	// navigation keys are customized instead of matching a custom binding.
	if action, handled := historyKeyActionWith(shortcuts, keyUpArrow, shiftModifier|nav, row); action != "" || handled {
		t.Errorf("shift+up after custom navigation = %q, %v; want unhandled range gesture", action, handled)
	}
	if action, handled := historyKeyActionWith(shortcuts, keyJ, shiftModifier, row); action != "" || handled {
		t.Errorf("shift+J custom letter suffix = %q, %v; want unhandled", action, handled)
	}
}

func TestUnboundHistoryArrowKeyIgnoresNilEvent(t *testing.T) {
	if unboundHistoryArrowKey(0) {
		t.Error("nil event must not be treated as an unbound arrow")
	}
}

func TestCommandEnterActivates(t *testing.T) {
	if action, handled := historyKeyAction(keyReturn, commandModifier, presentation.HistoryRow{Kind: "text"}); action != "activate" || !handled {
		t.Errorf("command return = %q, %v", action, handled)
	}
	if action, handled := historyKeyAction(keyEnter, commandModifier, presentation.HistoryRow{Kind: "image"}); action != "activate" || !handled {
		t.Errorf("command enter on image = %q, %v", action, handled)
	}
}
