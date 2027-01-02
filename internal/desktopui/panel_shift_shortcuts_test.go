package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
)

func TestPanelShiftShortcutYieldsToSearchAndRunsFromList(t *testing.T) {
	for _, tc := range []struct {
		key, stored, typed string
	}{
		{"shift+a", "Shift+A", "A"},
		{"shift+space", "Shift+Space", " "},
		{"shift+enter", "Shift+Enter", ""},
		{"shift+escape", "Shift+Esc", ""},
	} {
		t.Run(tc.stored, func(t *testing.T) {
			history := &fakeHistory{
				updates: make(chan struct{}, 1),
				items: []presentation.HistoryItem{
					{ID: "one", Kind: "text", Title: "A clip"},
				},
			}
			app := startPanel(t, Model{History: history})
			app.WaitFor("text:A clip", 2*time.Second)
			waitForSearchFocus(t, app, "panel open")
			updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
				s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: tc.stored}
			})
			app.Key(tc.key)
			app.WaitUntil(2*time.Second, func() bool { return searchText(app) == tc.typed })
			requireNoHistoryCalls(t, app, history, "Shift shortcut took the search editor key")
			if copied, pasted := countCalls(history); copied != 0 || pasted != 0 {
				t.Fatalf("search key fired history actions: copy=%d paste=%d", copied, pasted)
			}
			app.Focus("id:history-list")
			app.Key(tc.key)
			waitForCopy(t, app, history, "one", nil)
			if _, pasted := countCalls(history); pasted != 0 {
				t.Fatal("custom Shift shortcut fired the default paste action")
			}
		})
	}
}

func TestPanelShiftShortcutRunsInPreview(t *testing.T) {
	for _, key := range []string{"Space", "Enter", "Esc"} {
		t.Run(key, func(t *testing.T) {
			history := &fakeHistory{
				updates: make(chan struct{}, 1),
				items:   []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Preview clip"}},
				preview: presentation.HistoryPreview{Enabled: true, Kind: "text", Title: "Preview clip", Text: "Preview body"},
			}
			app := startPanel(t, Model{History: history})
			app.WaitFor("text:Preview clip", 2*time.Second)
			updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
				s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "Shift+" + key}
			})
			app.Key("space")
			app.WaitFor("text:Preview body", 2*time.Second)
			app.Key(shortcut.NSGoKey("Shift+" + key))
			waitForCopy(t, app, history, "one", nil)
			app.WaitForGone("id:history-preview", 2*time.Second)
			if _, pasted := countCalls(history); pasted != 0 {
				t.Fatal("preview Shift shortcut fired the default paste action")
			}
		})
	}
}

func TestPanelShiftShortcutRebindSwitchAndHelp(t *testing.T) {
	history := &fakeHistory{
		updates: make(chan struct{}, 1),
		items:   []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "A clip"}},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:A clip", 2*time.Second)
	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "Shift+A"}
		s.Window.ShortcutHelp = settings.ShortcutBinding{Enabled: true, Keys: "Shift+F6"}
	})
	app.Focus("id:history-list")
	app.Key("shift+a")
	waitForCopy(t, app, history, "one", nil)
	app.Key("shift+f6")
	app.WaitFor("text:Shift+A", 2*time.Second)
	app.WaitFor("text:Shift+F6", 2*time.Second)
	app.Key("shift+f6")
	app.WaitForGone("text:"+i18n.T(i18n.PanelShortcutsTitle), 2*time.Second)

	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Copy = settings.ShortcutBinding{Enabled: false, Keys: "Shift+Space"}
	})
	app.Focus("id:history-list")
	beforeCopy, beforePaste := countCalls(history)
	app.Key("shift+a")
	app.Key("shift+space")
	requireNoHistoryCalls(t, app, history, "disabled or replaced Shift binding ran")
	if copies, pastes := countCalls(history); copies != beforeCopy || pastes != beforePaste {
		t.Fatalf("disabled binding changed calls (%d,%d) -> (%d,%d)", beforeCopy, beforePaste, copies, pastes)
	}
	app.Press("id:history-shortcuts")
	app.WaitFor("text:"+i18n.T(i18n.PanelShortcutsTitle)+" >> nth=0", 2*time.Second)
	if app.Exists("text:Shift+A") || app.Exists("text:Shift+Space") {
		t.Fatal("disabled or old Shift binding stayed in shortcut help")
	}
	app.Key("escape")
	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "Shift+Space"}
	})
	app.Focus("id:history-list")
	app.Key("shift+space")
	waitHistory(t, app, history, func(h *fakeHistory) bool { return h.copyCalls == beforeCopy+1 })
}

func TestPanelShiftRangeSelectionKeepsOwnership(t *testing.T) {
	history := selectionHistoryFixture(5)
	history.updates = make(chan struct{}, 1)
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Card 0", 2*time.Second)
	updatePanelShortcuts(t, app, history.fakeHistory, func(s *settings.Shortcuts) {
		s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "Shift+C"}
	})
	waitForSearchFocus(t, app, "empty search")
	app.Key("shift+down")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), 2*time.Second)
	app.Key("shift+down")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 3), 2*time.Second)
	app.Key("shift+up")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), 2*time.Second)
	app.PressWith("text:Card 4", core.Modifiers{Shift: true})
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 5), 2*time.Second)
	if copies, pastes := countCalls(history.fakeHistory); copies != 0 || pastes != 0 {
		t.Fatalf("range selection ran a clipboard action: copy=%d paste=%d", copies, pastes)
	}
}
