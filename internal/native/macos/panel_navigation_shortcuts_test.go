//go:build darwin

package macos

import (
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func configuredNavigationShortcuts() presentation.PanelShortcuts {
	shortcuts := presentation.DefaultPanelShortcuts()
	shortcuts.MoveUp = "J"
	shortcuts.MoveDown = "K"
	shortcuts.PreviousCollection = "Control+PageUp"
	shortcuts.NextCollection = "Control+PageDown"
	return shortcuts
}

func TestPanelCustomNavigationShortcutsDriveListSearchAndPreview(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.SetProp("groups", overflowingNavGroups)
		p.shortcuts = configuredNavigationShortcuts()
		p.refreshShortcutHelp()
		nav := functionModifier | numericPadModifier

		// J/K move the list selection; the replaced plain arrows no longer do,
		// and the table swallows them instead of falling back to NSTableView.
		f.focus(t, p.table)
		p.selectRow(0)
		if !f.key(keyK, 0) || p.selection != "two" {
			t.Fatalf("K selected %q, want two", p.selection)
		}
		if !f.key(keyJ, 0) || p.selection != "one" {
			t.Fatalf("J selected %q, want one", p.selection)
		}
		plainDown := interactionKeyEvent(f.window, keyDownArrow, nav, false)
		if !unboundHistoryArrowKey(plainDown) {
			t.Error("plain replaced arrow was not recognized as an unbound legacy arrow")
		}
		if unboundHistoryArrowKey(interactionKeyEvent(f.window, keyDownArrow, nav|shiftModifier, false)) ||
			unboundHistoryArrowKey(interactionKeyEvent(f.window, keyK, 0, false)) {
			t.Error("modified arrow or letter was treated as an unbound legacy arrow")
		}
		if f.key(keyDownArrow, nav) || p.selection != "one" {
			t.Errorf("replaced down arrow changed selection to %q", p.selection)
		}

		// Ctrl+PageUp/Down switch collections from the list.
		if !f.key(keyPageDown, controlModifier|nav) || p.groupID != "" || !p.favoriteOnly {
			t.Fatalf("list control-page-down selected (%q, %v), want favorite collection", p.groupID, p.favoriteOnly)
		}
		if !f.key(keyPageUp, controlModifier|nav) || p.groupID != "" || p.favoriteOnly {
			t.Fatalf("list control-page-up selected (%q, %v), want all collection", p.groupID, p.favoriteOnly)
		}

		// The configured collection shortcut works from the focused search
		// field, while single-letter navigation stays with text input.
		p.focusSearch()
		before := p.selection
		if f.key(keyJ, 0) || p.selection != before {
			t.Errorf("typing J in search moved selection to %q", p.selection)
		}
		if !f.key(keyPageDown, controlModifier|nav) || p.groupID != "" || !p.favoriteOnly {
			t.Fatalf("search control-page-down selected (%q, %v), want favorite collection", p.groupID, p.favoriteOnly)
		}
		if !f.key(keyPageUp, controlModifier|nav) || p.favoriteOnly {
			t.Fatalf("search control-page-up selected (%q, %v), want all collection", p.groupID, p.favoriteOnly)
		}

		// Without a text selection the preview forwards the configured
		// collection shortcut, while replaced horizontal arrows stay in the text.
		p.setPreview(presentation.PreviewContent{Active: true, Text: "Synthetic preview"})
		f.focus(t, p.previewText)
		f.events = nil
		previewWindow := send[objc.ID](p.previewText, sel("window"))
		for _, key := range []uint16{keyLeftArrow, keyRightArrow} {
			if p.handlePanelKeyEvent(interactionKeyEvent(previewWindow, key, nav, false)) {
				t.Errorf("preview lost replaced arrow %d", key)
			}
		}
		if p.favoriteOnly {
			t.Fatal("preview arrow keys changed the active collection")
		}
		if !p.handlePanelKeyEvent(interactionKeyEvent(previewWindow, keyPageDown, controlModifier|nav, false)) || !p.favoriteOnly {
			t.Fatalf("preview control-page-down did not switch collection")
		}
		if p.groupID != "" || !p.favoriteOnly {
			t.Fatalf("preview selected (%q, %v), want favorite collection", p.groupID, p.favoriteOnly)
		}
		if !slices.Contains(f.events, "hidePreview") {
			t.Errorf("preview collection change events = %v, want hidePreview", f.events)
		}
	})
}

func TestPanelDisabledCustomNavigationShortcutIsSuppressed(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		shortcuts := configuredNavigationShortcuts()
		shortcuts.MoveDownEnabled = false
		p.shortcuts = shortcuts
		f.focus(t, p.table)
		p.selectRow(0)
		if !f.key(keyK, 0) || p.selection != "one" {
			t.Errorf("disabled K was not consumed or changed selection to %q", p.selection)
		}
		assertInteractionEvents(t, f)
	})
}
