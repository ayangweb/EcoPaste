package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func customNavigationShortcuts(s *settings.Shortcuts) {
	s.Window.MoveUp = settings.ShortcutBinding{Enabled: true, Keys: "W"}
	s.Window.MoveDown = settings.ShortcutBinding{Enabled: true, Keys: "S"}
	s.Window.PreviousCollection = settings.ShortcutBinding{Enabled: true, Keys: "Control+PageUp"}
	s.Window.NextCollection = settings.ShortcutBinding{Enabled: true, Keys: "Control+PageDown"}
}

func TestPanelNavigationShortcutsCanBeCustomized(t *testing.T) {
	history := &fakeHistory{
		updates: make(chan struct{}, 1),
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip", Favorite: true},
			{ID: "two", Kind: "text", Title: "Second clip", Favorite: true},
			{ID: "three", Kind: "text", Title: "Third clip", Favorite: true},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Third clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")
	updatePanelShortcuts(t, app, history, customNavigationShortcuts)

	copySelected := func(want string) {
		t.Helper()
		history.mu.Lock()
		history.copiedID = ""
		history.mu.Unlock()
		app.Key("mod+c")
		waitForCopy(t, app, history, want, nil)
	}

	// Single-letter bindings must not steal typing while the search field is
	// focused.
	app.Type("id:history-search", "w")
	if got := app.Find("id:history-search").Text; got != "w" {
		t.Fatalf("search text after typing w = %q, want w", got)
	}
	app.Clear("id:history-search")

	// Custom collection shortcuts work from the focused empty search field,
	// while the replaced arrow defaults no longer switch collections there.
	app.Key("right")
	requireCollection(t, app, history, "", false)
	app.Key("ctrl+pagedown")
	waitCollection(t, app, history, "", true)
	app.Key("ctrl+pageup")
	waitCollection(t, app, history, "", false)
	app.Key("right")
	requireCollection(t, app, history, "", false)

	app.Focus("id:history-list")
	app.Key("down")
	copySelected("one")
	app.Key("s")
	copySelected("two")
	app.Key("w")
	copySelected("one")
	app.Key("ctrl+pagedown")
	waitCollection(t, app, history, "", true)

	// Live rebinding honors disabled custom navigation keys as well.
	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		customNavigationShortcuts(s)
		s.Window.MoveDown.Enabled = false
		s.Window.NextCollection.Enabled = false
	})
	app.Focus("id:history-list")
	app.Key("ctrl+pageup")
	waitCollection(t, app, history, "", false)
	app.Key("ctrl+pagedown")
	requireCollection(t, app, history, "", false)
	app.Key("s")
	copySelected("one")
}

func TestPanelShortcutHelpShowsCustomNavigationKeys(t *testing.T) {
	history := &fakeHistory{updates: make(chan struct{}, 1), items: alignmentItems()}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")
	updatePanelShortcuts(t, app, history, customNavigationShortcuts)
	app.Focus("id:history-list")
	app.Key("mod+k")
	app.WaitFor("text:"+i18n.T(i18n.SettingsShortcutMoveUp)+" >> nth=0", 2*time.Second)
	app.WaitFor("text:W >> nth=0", 2*time.Second)
	app.WaitFor("text:S >> nth=0", 2*time.Second)
	if app.Exists("text:↑") || app.Exists("text:↓") || app.Exists("text:←") || app.Exists("text:→") {
		t.Fatal("stale default navigation arrows remained in the shortcut help")
	}
	app.Key("escape")
}

func TestPanelCustomCollectionShortcutWorksInPreviewWithoutSelection(t *testing.T) {
	history := &fakeHistory{updates: make(chan struct{}, 1), items: alignmentItems(), preview: alignmentPreview()}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")
	updatePanelShortcuts(t, app, history, customNavigationShortcuts)
	app.Key("space")
	app.WaitFor("id:history-preview-text", time.Second)
	app.Key("ctrl+pagedown")
	waitCollection(t, app, history, "", true)
}

func TestPanelReleasedDefaultArrowCanDriveAnotherAction(t *testing.T) {
	history := &fakeHistory{
		updates: make(chan struct{}, 1),
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip"},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")
	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.MoveUp = settings.ShortcutBinding{Enabled: true, Keys: "W"}
		s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "ArrowUp"}
	})
	app.Focus("id:history-list")
	app.Key("up")
	waitForCopy(t, app, history, "one", nil)
	app.Key("w")
	waitForCopy(t, app, history, "one", nil)
}

func TestPanelCustomNavigationKeepsShiftRangeSelection(t *testing.T) {
	history := selectionHistoryFixture(5)
	history.updates = make(chan struct{}, 1)
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Card 0", 2*time.Second)
	updatePanelShortcuts(t, app, history.fakeHistory, customNavigationShortcuts)
	app.Focus("id:history-list")
	app.Key("shift+down")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), 2*time.Second)
	app.Key("shift+up")
	app.WaitForGone("text:"+i18n.Tf(i18n.SelectedCount, 2), 2*time.Second)
}
