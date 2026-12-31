package desktopui

import (
	"fmt"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func alignmentItems() []presentation.HistoryItem {
	return []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "First clip", CanDelete: true, DeleteConfirm: true, Favorite: true},
		{ID: "two", Kind: "text", Title: "Second clip", CanDelete: true, DeleteConfirm: true, Favorite: true},
	}
}

func alignmentPreview() presentation.HistoryPreview {
	return presentation.HistoryPreview{Enabled: true, Kind: "text", Title: "First clip", Text: "Preview body"}
}

func countCalls(history *fakeHistory) (copyCalls, pasteCalls int) {
	history.mu.Lock()
	defer history.mu.Unlock()
	return history.copyCalls, history.pasteCalls
}

// resetPasted clears the last pasted row so a follow-up waitForPaste proves
// the next key press pasted again instead of matching the previous action.
func resetPasted(history *fakeHistory) {
	history.mu.Lock()
	history.pastedID = ""
	history.mu.Unlock()
}

// TestPanelEnterAfterTabLeavesSearchPastes covers the reported regression:
// once Tab moves focus from the search field to a toolbar button, Return must
// still paste the selected row instead of pressing that button.
func TestPanelEnterAfterTabLeavesSearchPastes(t *testing.T) {
	history := &fakeHistory{items: alignmentItems()}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	app.Key("tab")
	app.WaitUntil(2*time.Second, func() bool { return app.Find("id:history-multi").Focused })
	app.Key("tab")
	app.WaitUntil(2*time.Second, func() bool { return app.Find("id:history-clear").Focused })
	app.Key("enter")
	waitForPaste(t, app, history, "one")
	if app.Exists("id:clear-confirm") {
		t.Fatal("Return pressed the focused toolbar button instead of pasting")
	}
}

func TestPanelFocusedToolbarButtonKeepsWindowKeys(t *testing.T) {
	t.Run("space previews", func(t *testing.T) {
		history := &fakeHistory{items: alignmentItems(), preview: alignmentPreview()}
		app := startPanel(t, Model{History: history})
		app.WaitFor("text:First clip", 2*time.Second)
		waitForSearchFocus(t, app, "panel open")
		app.Key("tab")
		app.WaitUntil(2*time.Second, func() bool { return app.Find("id:history-multi").Focused })

		app.Key("space")
		app.WaitFor("id:history-preview", 2*time.Second)
		if app.Exists("id:history-exit-multi") || app.Exists("id:clear-confirm") {
			t.Fatal("Space pressed the focused toolbar button instead of toggling preview")
		}
	})

	t.Run("delete removes the row", func(t *testing.T) {
		history := &fakeHistory{items: alignmentItems()}
		app := startPanel(t, Model{History: history})
		app.WaitFor("text:First clip", 2*time.Second)
		app.Focus("id:history-clear")

		app.Key("delete")
		app.WaitFor("id:delete-confirm", 2*time.Second)
		if app.Exists("id:clear-confirm") {
			t.Fatal("Delete pressed the focused toolbar button")
		}
	})

	t.Run("copy copies the selection", func(t *testing.T) {
		history := &fakeHistory{items: alignmentItems()}
		app := startPanel(t, Model{History: history})
		app.WaitFor("text:Second clip", 2*time.Second)
		app.Focus("id:history-clear")

		app.Key("down")
		app.Key("mod+c")
		waitForCopy(t, app, history, "two", nil)
	})

	t.Run("arrows and paging navigate", func(t *testing.T) {
		history := &fakeHistory{items: alignmentItems()}
		app := startPanel(t, Model{History: history})
		app.WaitFor("text:Second clip", 2*time.Second)
		app.Focus("id:history-clear")

		app.Key("down")
		app.Key("mod+c")
		waitForCopy(t, app, history, "two", nil)

		app.Focus("id:history-clear")
		app.Key("up")
		app.Key("mod+c")
		waitForCopy(t, app, history, "one", nil)

		app.Focus("id:history-clear")
		app.Key("end")
		app.Key("mod+c")
		waitForCopy(t, app, history, "two", nil)
	})

	t.Run("search shortcut returns focus to search", func(t *testing.T) {
		history := &fakeHistory{items: alignmentItems()}
		app := startPanel(t, Model{History: history})
		app.WaitFor("text:First clip", 2*time.Second)
		app.Focus("id:history-clear")

		app.Key("mod+f")
		waitForSearchFocus(t, app, "pressing the search shortcut from a toolbar button")
	})

	t.Run("shortcut help toggles", func(t *testing.T) {
		history := &fakeHistory{items: alignmentItems()}
		app := startPanel(t, Model{History: history})
		app.WaitFor("text:First clip", 2*time.Second)
		app.Focus("id:history-clear")

		app.Key("mod+k")
		app.WaitFor("text:"+i18n.T(i18n.PanelShortcutPasteNth)+" >> nth=0", 2*time.Second)
		app.Key("escape")
		app.WaitUntil(2*time.Second, func() bool {
			return !app.Exists("text:" + i18n.T(i18n.PanelShortcutPasteNth))
		})
	})
}

func TestPanelListFocusKeepsWindowKeys(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), preview: alignmentPreview()}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Second clip", 2*time.Second)
	app.Focus("id:history-list")

	app.Key("down")
	app.Key("enter")
	waitForPaste(t, app, history, "two")

	app.Key("space")
	app.WaitFor("id:history-preview", 2*time.Second)
	app.Key("space")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:history-preview") })
}

func TestPanelSearchFieldKeepsEditingKeys(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), preview: alignmentPreview()}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")
	app.Type("id:history-search", "clip")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "clip" })
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		if len(history.queries) == 0 {
			return false
		}
		return history.queries[len(history.queries)-1].Keyword == "clip"
	})

	// Control+C and Control+V belong to the field while the query is edited.
	app.Key("mod+c")
	app.Key("mod+v")
	requireNoHistoryCalls(t, app, history, "editing keys reached panel actions")
	if searchText(app) != "clip" {
		t.Fatalf("query = %q, want %q", searchText(app), "clip")
	}

	// Space types inside a non-empty query instead of opening the preview.
	app.Key("space")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "clip " })
	if app.Exists("id:history-preview") {
		t.Fatal("Space opened the preview while a query was being typed")
	}

	// Backspace edits the query and never deletes the selected row.
	app.KeyPress("id:history-search", "Backspace")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "clip" })
	if app.Exists("id:delete-confirm") {
		t.Fatal("Backspace deleted a row while the query was being edited")
	}

	// Clearing the query re-arms delete and keeps focus in the search field.
	app.Clear("id:history-search")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "" })
	waitForSearchFocus(t, app, "clearing the query")
	app.Key("delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Press("id:delete-cancel")
	app.WaitForGone("id:delete-confirm", 2*time.Second)
	waitForSearchFocus(t, app, "cancelling delete")
}

func TestPanelSearchFieldRunsPanelNavAndModifiedShortcuts(t *testing.T) {
	items := make([]presentation.HistoryItem, 0, 21)
	// This row is filtered out by the query below; waiting for it to leave
	// proves the debounced reload finished before navigation starts, so its
	// select-first refresh cannot race the Command-Down selection.
	items = append(items, presentation.HistoryItem{ID: "unmatched", Kind: "text", Title: "Unmatched row"})
	for index := range 20 {
		items = append(items, presentation.HistoryItem{
			ID:    fmt.Sprintf("entry-%02d", index+1),
			Kind:  "text",
			Title: fmt.Sprintf("clip %02d", index+1),
		})
	}
	history := &fakeHistory{items: items, updates: make(chan struct{}, 1)}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Unmatched row", 2*time.Second)
	app.WaitFor("text:clip 01", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")
	app.Type("id:history-search", "clip")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		if len(history.queries) == 0 {
			return false
		}
		return history.queries[len(history.queries)-1].Keyword == "clip"
	})
	app.WaitForGone("text:Unmatched row", 2*time.Second)
	app.Settle()

	// Home and End stay with the search field editor.
	app.Key("end")
	app.Key("enter")
	waitForPaste(t, app, history, "entry-01")
	app.Focus("id:history-search")
	app.Key("home")
	resetPasted(history)
	app.Key("enter")
	waitForPaste(t, app, history, "entry-01")

	// Page Down and Command-Down still navigate while typing a query.
	app.Focus("id:history-search")
	app.Key("mod+down")
	resetPasted(history)
	app.Key("enter")
	waitForPaste(t, app, history, "entry-20")
	app.Focus("id:history-search")
	app.Key("mod+up")
	resetPasted(history)
	app.Key("enter")
	waitForPaste(t, app, history, "entry-01")
	app.Focus("id:history-search")
	app.Key("pagedown")
	if searchText(app) != "clip" {
		t.Fatalf("Page Down changed the query to %q", searchText(app))
	}
	resetPasted(history)
	app.Key("enter")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.pastedID != "" && history.pastedID != "entry-01"
	})
	history.mu.Lock()
	paged := history.pastedID
	history.mu.Unlock()
	if paged == "entry-20" {
		t.Fatalf("Page Down jumped to the last row instead of moving one page: %q", paged)
	}

	// Numbered paste runs from the search field as from the list.
	app.Focus("id:history-search")
	app.Key("mod+up")
	resetPasted(history)
	app.Key("mod+2")
	waitForPaste(t, app, history, "entry-02")

	// A customized Copy shortcut still runs from the search field; the
	// default Control+C stays with the field editor.
	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "Alt+Shift+C"}
	})
	app.Focus("id:history-search")
	app.Key("mod+c")
	requireNoHistoryCalls(t, app, history, "default Control+C ran Copy from the search field")
	app.Key("alt+shift+c")
	waitForCopy(t, app, history, "entry-02", nil)
}

func TestPanelCustomPasteShortcutWorksFromSearchField(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), updates: make(chan struct{}, 1)}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Paste = settings.ShortcutBinding{Enabled: true, Keys: "Alt+J"}
	})
	app.Focus("id:history-search")
	app.Type("id:history-search", "Second")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "Second" })
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		if len(history.queries) == 0 {
			return false
		}
		return history.queries[len(history.queries)-1].Keyword == "Second"
	})
	app.Settle()

	// Plain Enter no longer pastes once Paste is customized, and the search
	// field keeps focus for continued editing.
	app.Key("enter")
	requireNoHistoryCalls(t, app, history, "plain Enter pasted with a customized paste shortcut")
	waitForSearchFocus(t, app, "submitting with a customized paste shortcut")

	app.Key("alt+j")
	waitForPaste(t, app, history, "two")

	// The customized key also pastes from a focused toolbar button.
	app.Focus("id:history-clear")
	resetPasted(history)
	app.Key("alt+j")
	waitForPaste(t, app, history, "two")
}

// TestPanelEnterBoundWindowActionRunsFromSearchField covers the reported bug: a
// window shortcut bound to Enter must run while the query is being typed, and
// Enter must not paste when Paste is customized or disabled.
func TestPanelEnterBoundWindowActionRunsFromSearchField(t *testing.T) {
	cases := []struct {
		name  string
		paste settings.ShortcutBinding
	}{
		{name: "customized paste", paste: settings.ShortcutBinding{Enabled: true, Keys: "Alt+J"}},
		{name: "disabled paste", paste: settings.ShortcutBinding{Enabled: false, Keys: "Alt+J"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			history := &fakeHistory{items: alignmentItems(), updates: make(chan struct{}, 1)}
			app := startPanel(t, Model{History: history})
			app.WaitFor("text:First clip", 2*time.Second)
			waitForSearchFocus(t, app, "panel open")

			updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
				s.Window.Paste = tc.paste
				s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "Enter"}
			})
			app.Focus("id:history-search")
			app.Type("id:history-search", "clip")
			app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "clip" })
			app.WaitUntil(2*time.Second, func() bool {
				history.mu.Lock()
				defer history.mu.Unlock()
				if len(history.queries) == 0 {
					return false
				}
				return history.queries[len(history.queries)-1].Keyword == "clip"
			})
			app.Settle()

			app.Key("enter")
			waitForCopy(t, app, history, "one", nil)
			if _, pasteCalls := countCalls(history); pasteCalls != 0 {
				t.Fatalf("Enter pasted %d time(s) while Copy was bound to Enter", pasteCalls)
			}
		})
	}
}

func TestPanelCustomDeleteShortcutStillDeletesWhileTyping(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), updates: make(chan struct{}, 1)}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Delete = settings.ShortcutBinding{Enabled: true, Keys: "Alt+D"}
	})
	app.Focus("id:history-search")
	app.Type("id:history-search", "clip")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "clip" })

	app.Key("alt+d")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Press("id:delete-cancel")
	app.WaitForGone("id:delete-confirm", 2*time.Second)
	waitForSearchFocus(t, app, "cancelling delete from the search field")

	app.KeyPress("id:history-search", "Backspace")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "cli" })
	if app.Exists("id:delete-confirm") {
		t.Fatal("Backspace deleted a row after Delete was customized")
	}
}

func TestPanelModifiedDeleteKeyStillDeletesWhileTyping(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), updates: make(chan struct{}, 1)}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Delete = settings.ShortcutBinding{Enabled: true, Keys: "Alt+Backspace"}
	})
	app.Focus("id:history-search")
	app.Type("id:history-search", "clip")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "clip" })

	app.Key("alt+backspace")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Press("id:delete-cancel")
	app.WaitForGone("id:delete-confirm", 2*time.Second)
	waitForSearchFocus(t, app, "cancelling a modified Delete key")

	app.KeyPress("id:history-search", "Backspace")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "cli" })
	if app.Exists("id:delete-confirm") {
		t.Fatal("Backspace deleted a row after Delete was customized to Alt+Backspace")
	}
}

func TestPanelSearchFieldRunsWindowActions(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), updates: make(chan struct{}, 1)}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	app.Key("mod+d")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.favoriteTog == 1
	})
	app.Key("mod+t")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.pinnedTog == 1
	})
	app.Key("mod+k")
	app.WaitFor("text:Ctrl+1–0", 2*time.Second)
	app.Key("mod+k")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Ctrl+1–0") })

	// Ctrl+N opens the new-group prompt while a query is being edited.
	app.Key("mod+n")
	app.WaitFor("id:group-name-input", 2*time.Second)
	app.Key("escape")
	app.WaitForGone("id:group-name-input", 2*time.Second)
	waitForSearchFocus(t, app, "closing the group prompt")
}

func TestPanelPreviewFocusEnterPastesAndDismissesPreview(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), preview: alignmentPreview()}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	app.Key("space")
	app.WaitFor("id:history-preview", 2*time.Second)
	app.Key("enter")
	waitForPaste(t, app, history, "one")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:history-preview") })
}

func TestPanelDisabledPasteAndPreviewFallThroughToFocusedButton(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), preview: alignmentPreview(), updates: make(chan struct{}, 1)}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Paste.Enabled = false
		s.Window.Preview.Enabled = false
	})
	app.Focus("id:history-search")
	app.Key("enter")
	requireNoHistoryCalls(t, app, history, "disabled paste still pasted")
	waitForSearchFocus(t, app, "Enter with paste disabled")

	// With Paste disabled, Return falls through to the focused button like the
	// macOS panel, which leaves unclaimed keys to the focused control.
	app.Focus("id:history-clear")
	app.Key("enter")
	app.WaitFor("id:clear-confirm", 2*time.Second)
	app.Key("escape")
	app.WaitForGone("id:clear-confirm", 2*time.Second)

	// With Preview disabled, Space also falls through to the focused button.
	app.Focus("id:history-clear")
	app.Key("space")
	app.WaitFor("id:clear-confirm", 2*time.Second)
	app.Key("escape")
	app.WaitForGone("id:clear-confirm", 2*time.Second)
}

func TestPanelDialogKeepsItsOwnKeyboard(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), updates: make(chan struct{}, 1)}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	app.Press("id:history-clear")
	app.WaitFor("id:clear-confirm", 2*time.Second)
	app.Focus("id:clear-cancel")
	app.Key("enter")
	app.WaitForGone("id:clear-confirm", 2*time.Second)
	requireNoHistoryCalls(t, app, history, "Return on a dialog button reached the panel paste shortcut")
	waitForSearchFocus(t, app, "closing the clear dialog with Return")
}

func TestSearchKeyReserveRules(t *testing.T) {
	for _, key := range []string{"space", "tab", "backspace", "delete", "escape", "left", "right", "home", "end", "ctrl+c", "control+shift+c", "ctrl+alt+c"} {
		if !searchEditingKey(key) {
			t.Errorf("searchEditingKey(%q) = false, want true", key)
		}
	}
	// Enter never edits the query, so a shortcut bound to it still runs from the field.
	for _, key := range []string{"ctrl+v", "alt+j", "alt+shift+c", "ctrl+d", "f5", "shift+enter", "enter"} {
		if searchEditingKey(key) {
			t.Errorf("searchEditingKey(%q) = true, want false", key)
		}
	}
	for _, key := range []string{"backspace", "delete"} {
		if !isUnmodifiedDeletionKey(key) {
			t.Errorf("isUnmodifiedDeletionKey(%q) = false, want true", key)
		}
	}
	for _, key := range []string{"alt+backspace", "ctrl+delete", "alt+d", "ctrl+d", "f5"} {
		if isUnmodifiedDeletionKey(key) {
			t.Errorf("isUnmodifiedDeletionKey(%q) = true, want false", key)
		}
	}
}
