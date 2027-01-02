//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestShortcutHelpItemsAreComplete(t *testing.T) {
	items := shortcutHelpItems()
	if len(items) != 24 {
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

func TestShortcutHelpShowsAnActionEnabledAfterConstruction(t *testing.T) {
	withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
		p.shortcuts = presentation.DefaultPanelShortcuts()
		p.refreshShortcutHelp()
		p.shortcuts.MoveToGroupEnabled = true
		p.shortcuts.MoveToGroup = "Alt+G"
		p.refreshShortcutHelp()
		items := shortcutHelpItemsFor(p.shortcuts)
		if len(items) != 25 || len(p.shortcutLabels) < len(items) {
			t.Fatalf("help allocated %d labels for %d enabled actions", len(p.shortcutLabels), len(items))
		}
		found := false
		for index, item := range items {
			if item.Label != i18n.T(i18n.SettingsShortcutMoveToGroup) {
				continue
			}
			found = true
			if send[bool](p.shortcutLabels[index], sel("isHidden")) ||
				goString(p.shortcutKeys[index].Send(sel("stringValue"))) != formatShortcutGlyphs("Alt+G") {
				t.Error("newly configured action is missing from native help")
			}
		}
		if !found {
			t.Fatal("move-to-group action has no help row")
		}
	})
}

func TestShortcutHelpHidesDisabledNavigation(t *testing.T) {
	shortcuts := presentation.DefaultPanelShortcuts()
	shortcuts.MoveUpEnabled = false
	shortcuts.PageDownEnabled = false
	items := shortcutHelpItemsFor(shortcuts)
	shortcuts.PreviousCollectionEnabled = false
	shortcuts.NextCollectionEnabled = false
	items = shortcutHelpItemsFor(shortcuts)
	if len(items) != 20 {
		t.Fatalf("filtered shortcut help lists %d items, want 20", len(items))
	}
	for _, item := range items {
		if item.Keys == "↑" || item.Keys == "⇟" || item.Keys == "←" || item.Keys == "→" {
			t.Errorf("disabled navigation row %+v is still listed", item)
		}
	}
}

func TestShortcutHelpUsesConfiguredNavigationKeys(t *testing.T) {
	shortcuts := presentation.DefaultPanelShortcuts()
	shortcuts.MoveUp = "J"
	shortcuts.MoveDown = "K"
	shortcuts.PreviousCollection = "Control+PageUp"
	shortcuts.NextCollection = "Control+PageDown"
	items := shortcutHelpItemsFor(shortcuts)
	want := map[string]string{
		i18n.T(i18n.SettingsShortcutMoveUp):             formatShortcutGlyphs("J"),
		i18n.T(i18n.SettingsShortcutMoveDown):           formatShortcutGlyphs("K"),
		i18n.T(i18n.SettingsShortcutPreviousCollection): formatShortcutGlyphs("Control+PageUp"),
		i18n.T(i18n.SettingsShortcutNextCollection):     formatShortcutGlyphs("Control+PageDown"),
	}
	found := 0
	for _, item := range items {
		if expected, ok := want[item.Label]; ok {
			found++
			if item.Keys != expected {
				t.Errorf("help row %q keys = %q, want %q", item.Label, item.Keys, expected)
			}
		}
	}
	if found != len(want) {
		t.Fatalf("help listed %d configured navigation rows, want %d", found, len(want))
	}
}
