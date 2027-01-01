//go:build darwin

package macos

import (
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func TestMoveGroupMenuFreezesTargetsAndGroupIDs(t *testing.T) {
	withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
		var requests []presentation.BatchRequest
		p.cx = selectionTestEmitter(func(name string, data any) {
			if name == "batch" {
				requests = append(requests, data.(presentation.BatchRequest))
			}
		})
		p.groups = []presentation.GroupOption{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}}
		move := p.prepareMoveGroupMenu()
		if move == nil {
			t.Fatal("selected row has no move menu")
		}
		defer move.menu.Send(sel("release"))
		p.moveGroupMenu = move
		defer func() { p.moveGroupMenu = nil }()
		if next := p.prepareMoveGroupMenu(); next != nil {
			next.menu.Send(sel("release"))
			t.Fatal("opened a second move menu")
		}
		before := p.selection
		p.selection = "3"
		p.groups = []presentation.GroupOption{{ID: "b", Name: "Renamed"}, {ID: "a", Name: "A"}}
		item := move.menu.Send(sel("itemAtIndex:"), int64(2))
		historyTargetChooseMoveGroup(0, 0, item)
		p.finishMoveGroupMenu(move)
		if len(requests) != 1 || requests[0].Action != presentation.BatchMove ||
			!slices.Equal(requests[0].IDs, []string{before}) || requests[0].GroupID != "a" {
			t.Fatalf("move followed a refreshed selection/group index: %+v", requests)
		}
		p.query = "a different query"
		p.finishMoveGroupMenu(move)
		if len(requests) != 1 {
			t.Fatal("changed query still submitted an old menu")
		}
	})
}

func TestMoveGroupMenuEmptyMixedAndCancelledSelections(t *testing.T) {
	withHistorySelectionPanel(t, func(p *Panel, _ *[]string) {
		p.startSelection()
		if move := p.prepareMoveGroupMenu(); move != nil {
			move.menu.Send(sel("release"))
			t.Fatal("empty multiselection opened a move menu")
		}
		p.rows[0].GroupID = "a"
		p.rows[1].GroupID = "b"
		p.selectMultiple(0, false, false)
		p.selectMultiple(1, false, false)
		move := p.prepareMoveGroupMenu()
		if move == nil {
			t.Fatal("checked rows have no move menu")
		}
		defer move.menu.Send(sel("release"))
		if !slices.Equal(move.request.IDs, []string{"0", "1"}) {
			t.Fatalf("batch targets = %v", move.request.IDs)
		}
		if state := send[int64](move.menu.Send(sel("itemAtIndex:"), int64(0)), sel("state")); state != 0 {
			t.Fatal("mixed groups incorrectly checked Ungrouped")
		}
		p.cx = selectionTestEmitter(func(name string, _ any) {
			if name == "batch" {
				t.Fatal("cancelled menu submitted a move")
			}
		})
		p.finishMoveGroupMenu(move)
		p.moveGroupMenu = move
		move.choice = 0
		p.cancelInteractions()
		p.finishMoveGroupMenu(move)
		p.moveGroupMenu = nil
		p.rows = nil
		p.selection = ""
		if next := p.prepareMoveGroupMenu(); next != nil {
			next.menu.Send(sel("release"))
			t.Fatal("empty list opened a move menu")
		}
	})
}

func TestMoveGroupShortcutUsesConfiguredBinding(t *testing.T) {
	shortcuts := presentation.DefaultPanelShortcuts()
	row := presentation.HistoryRow{ID: "image", Kind: "image"}
	if _, ok := historyKeyActionWith(shortcuts, 46, commandModifier|shiftModifier, row); ok {
		t.Fatal("unassigned move shortcut captured a key")
	}
	shortcuts.MoveToGroupEnabled = true
	shortcuts.MoveToGroup = "Command+Shift+M"
	if action, ok := historyKeyActionWith(shortcuts, 46, commandModifier|shiftModifier, row); !ok || action != "moveToGroup" {
		t.Fatalf("default shortcut = %q, %v", action, ok)
	}
	shortcuts.MoveToGroupEnabled = false
	if _, ok := historyKeyActionWith(shortcuts, 46, commandModifier|shiftModifier, row); ok {
		t.Fatal("disabled shortcut is still handled")
	}
	shortcuts.MoveToGroupEnabled = true
	shortcuts.MoveToGroup = "Alt+G"
	if action, ok := historyKeyActionWith(shortcuts, 5, alternateModifier, row); !ok || action != "moveToGroup" {
		t.Fatalf("custom shortcut = %q, %v", action, ok)
	}
	if _, ok := historyKeyActionWith(shortcuts, 46, commandModifier|shiftModifier, row); ok {
		t.Fatal("custom binding retained the default")
	}
	if shortcutTitleKey(shortcut.MoveToGroup) == "" {
		t.Fatal("settings row has no title")
	}
}

func TestMenuShortcutKeyEquivalents(t *testing.T) {
	for _, tc := range []struct {
		keys string
		key  string
		mods uint64
	}{
		{"Command+Shift+M", "m", commandModifier | shiftModifier},
		{"Control+Alt+G", "g", controlModifier | alternateModifier},
		{"Enter", "\r", 0},
		{"Alt+F2", "\uf705", alternateModifier},
		{"Command+ArrowDown", "\uf701", commandModifier},
		{"", "", 0},
	} {
		key, mods := menuShortcut(tc.keys)
		if key != tc.key || mods != tc.mods {
			t.Errorf("menuShortcut(%q) = %q/%x, want %q/%x", tc.keys, key, mods, tc.key, tc.mods)
		}
	}
}
