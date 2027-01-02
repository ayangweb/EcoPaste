//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

// TestPreviewKeyActionKeepsNavigation covers the keyboard contract while the
// preview popover is open: navigation actions must stay navigation (so the
// popover follows the selection) rather than becoming a hide request.
func TestPreviewKeyActionKeepsNavigation(t *testing.T) {
	row := presentation.HistoryRow{ID: "a", Kind: "text"}
	nav := functionModifier | numericPadModifier
	cases := []struct {
		name   string
		key    uint16
		flags  uint64
		want   string
		handle bool
	}{
		{"space closes", keySpace, 0, "hide", true},
		{"escape closes", keyEscape, 0, "hide", true},
		{"return activates", keyReturn, 0, "activate", true},
		{"enter activates", keyEnter, 0, "activate", true},
		{"up navigates", keyUpArrow, nav, "previousRow", true},
		{"down navigates", keyDownArrow, nav, "nextRow", true},
		{"page up navigates", keyPageUp, nav, "pageUp", true},
		{"page down navigates", keyPageDown, nav, "pageDown", true},
		{"home navigates", keyHome, nav, "firstRow", true},
		{"end navigates", keyEnd, nav, "lastRow", true},
		{"command C copies", keyC, commandModifier, "copy", true},
		{"delete removes", keyDelete, 0, "delete", true},
		{"letters are left alone", keyF, 0, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action, handled := previewKeyAction(tc.key, tc.flags, row)
			if action != tc.want || handled != tc.handle {
				t.Errorf("previewKeyAction() = %q, %v; want %q, %v", action, handled, tc.want, tc.handle)
			}
		})
	}
}

func TestPreviewSuppressesDisabledNavigation(t *testing.T) {
	shortcuts := presentation.DefaultPanelShortcuts()
	shortcuts.JumpFirstEnabled = false
	shortcuts.JumpLastEnabled = false
	shortcuts.PageDownEnabled = false
	nav := functionModifier | numericPadModifier
	row := presentation.HistoryRow{ID: "a", Kind: "text"}
	for _, tc := range []struct {
		key   uint16
		flags uint64
	}{
		{key: keyHome, flags: nav},
		{key: keyPageDown, flags: nav},
		{key: keyDownArrow, flags: commandModifier | nav},
	} {
		action, handled := previewKeyActionWith(shortcuts, tc.key, tc.flags, row)
		if action != "suppress" || !handled {
			t.Errorf("key %d = %q, %v; want suppress, true", tc.key, action, handled)
		}
	}
}

// TestPreviewNavigationIsNotHide guards the specific regression: switching
// rows with the arrow keys must never dismiss the popover.
func TestPreviewNavigationIsNotHide(t *testing.T) {
	nav := functionModifier | numericPadModifier
	for _, key := range []uint16{keyUpArrow, keyDownArrow, keyPageUp, keyPageDown, keyHome, keyEnd} {
		action, handled := previewKeyAction(key, nav, presentation.HistoryRow{Kind: "text"})
		if !handled {
			t.Fatalf("key %d should be handled while previewing", key)
		}
		if action == "hide" {
			t.Fatalf("key %d closed the preview; it must navigate", key)
		}
	}
}

func TestPreviewUsesConfiguredNavigationBindings(t *testing.T) {
	shortcuts := presentation.DefaultPanelShortcuts()
	shortcuts.MoveUp = "J"
	shortcuts.MoveDown = "K"
	shortcuts.PreviousCollection = "Control+PageUp"
	shortcuts.NextCollection = "Control+PageDown"
	row := presentation.HistoryRow{ID: "a", Kind: "text"}
	nav := functionModifier | numericPadModifier
	cases := []struct {
		name   string
		key    uint16
		flags  uint64
		action string
	}{
		{"J steps back", keyJ, 0, "previousRow"},
		{"K steps forward", keyK, 0, "nextRow"},
		{"control page up selects previous collection", keyPageUp, controlModifier | nav, "previousCollection"},
		{"control page down selects next collection", keyPageDown, controlModifier | nav, "nextCollection"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action, handled := previewKeyActionWith(shortcuts, tc.key, tc.flags, row)
			if action != tc.action || !handled {
				t.Errorf("previewKeyActionWith() = %q, %v; want %q, true", action, handled, tc.action)
			}
		})
	}
	// The replaced left/right defaults are no longer collection actions, so the
	// preview text keeps them for caret movement or horizontal scrolling.
	for _, key := range []uint16{keyLeftArrow, keyRightArrow} {
		if action, handled := previewKeyActionWith(shortcuts, key, nav, row); action != "" || handled {
			t.Errorf("replaced preview arrow %d still mapped to %q, %v", key, action, handled)
		}
	}
	// A configured horizontal-arrow collection key stays local to the preview.
	shortcuts.PreviousCollection = "Control+ArrowLeft"
	if action, handled := previewKeyActionWith(shortcuts, keyLeftArrow, controlModifier|nav, row); action != "" || handled {
		t.Errorf("control-left collection key leaked to the preview: %q, %v", action, handled)
	}
}
