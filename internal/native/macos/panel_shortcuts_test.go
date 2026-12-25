//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestShortcutHelpItemsAreComplete(t *testing.T) {
	items := shortcutHelpItems()
	if len(items) != 21 {
		t.Fatalf("shortcut help lists %d items, want the full panel reference", len(items))
	}
	seen := map[string]bool{}
	for _, item := range items {
		if item.Label == "" || item.Keys == "" {
			t.Errorf("empty shortcut row: %+v", item)
		}
		if seen[item.Keys] {
			t.Errorf("duplicate shortcut keys %q", item.Keys)
		}
		seen[item.Keys] = true
	}
	if height := shortcutHelpHeight(); height < shortcutHelpHeader {
		t.Errorf("shortcut help height %v is too small", height)
	}
}

func TestShortcutHelpHidesDisabledNavigation(t *testing.T) {
	shortcuts := presentation.DefaultPanelShortcuts()
	shortcuts.MoveUpEnabled = false
	shortcuts.PageDownEnabled = false
	items := shortcutHelpItemsFor(shortcuts)
	if len(items) != 19 {
		t.Fatalf("filtered shortcut help lists %d items, want 19", len(items))
	}
	for _, item := range items {
		if item.Keys == "↑" || item.Keys == "⇟" {
			t.Errorf("disabled navigation row %+v is still listed", item)
		}
	}
}
