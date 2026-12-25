package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func updatePanelShortcuts(t *testing.T, app *nsgotest.App, history *fakeHistory, mutate func(*settings.Shortcuts)) {
	t.Helper()
	next := panelTestSettingsShortcuts()
	mutate(&next)
	history.mu.Lock()
	before := len(history.queries)
	options := history.panelOptions
	options.Shortcuts = presentation.PanelShortcutsFromSettings(next)
	history.panelOptions = options
	history.mu.Unlock()
	history.updates <- struct{}{}
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return len(history.queries) > before
	})
	app.Settle()
}

func TestPanelDeleteShortcutCanBeDisabledAndCustomized(t *testing.T) {
	history := &fakeHistory{
		updates: make(chan struct{}, 1),
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip", CanDelete: true, DeleteConfirm: true},
			{ID: "two", Kind: "text", Title: "Second clip", CanDelete: true, DeleteConfirm: true},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Delete.Enabled = false
	})
	app.Key("backspace")
	if app.Exists("id:delete-confirm") {
		t.Fatal("disabled delete shortcut still reacted to Backspace in empty search")
	}
	app.Press("text:First clip")
	app.Key("backspace")
	if app.Exists("id:delete-confirm") {
		t.Fatal("disabled delete shortcut still reacted to Backspace in the list")
	}

	app.Focus("id:history-search")
	waitForSearchFocus(t, app, "refocus search")
	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Delete = settings.ShortcutBinding{Enabled: true, Keys: "Alt+D"}
	})
	app.Key("backspace")
	if app.Exists("id:delete-confirm") {
		t.Fatal("old Backspace alias kept firing after Delete was customized")
	}
	app.Key("alt+d")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Press("id:delete-cancel")
	app.WaitForGone("id:delete-confirm", 2*time.Second)
}

func TestPanelShortcutSwitchesGatePreviewPasteAndClose(t *testing.T) {
	history := &fakeHistory{
		updates: make(chan struct{}, 1),
		items:   []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{Enabled: true, Kind: "text", Title: "First clip", Text: "Preview body"},
	}
	hidden := 0
	app := startPanel(t, Model{History: history, OnHide: func() { hidden++ }})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Preview.Enabled = false
		s.Window.Close.Enabled = false
		s.Window.Paste.Enabled = false
	})
	app.Key("space")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == " " })
	if app.Exists("id:history-preview") {
		t.Fatal("disabled preview shortcut still opened the preview")
	}
	app.Key("enter")
	time.Sleep(50 * time.Millisecond)
	history.mu.Lock()
	pastes := history.pasteCalls
	history.mu.Unlock()
	if pastes != 0 {
		t.Fatalf("disabled paste shortcut pasted %d times", pastes)
	}
	app.Key("escape")
	time.Sleep(50 * time.Millisecond)
	if hidden != 0 {
		t.Fatalf("disabled close shortcut hid the panel %d times", hidden)
	}

	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Paste = settings.ShortcutBinding{Enabled: true, Keys: "Alt+J"}
		s.Window.Close.Enabled = true
		s.Window.Delete = settings.ShortcutBinding{Enabled: false, Keys: "Backspace"}
	})
	app.Key("alt+j")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.pastedID == "one"
	})
	app.Key("escape")
	app.WaitUntil(2*time.Second, func() bool { return hidden == 1 })
}

func TestPanelNavigationShortcutsCanBeDisabled(t *testing.T) {
	history := &fakeHistory{
		updates: make(chan struct{}, 1),
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip"},
			{ID: "three", Kind: "text", Title: "Third clip"},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Third clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")
	app.Focus("id:history-clear")

	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.MoveUp.Enabled = false
		s.Window.MoveDown.Enabled = false
		s.Window.JumpFirst.Enabled = false
		s.Window.JumpLast.Enabled = false
		s.Window.PageUp.Enabled = false
		s.Window.PageDown.Enabled = false
	})
	app.Key("down")
	app.Key("end")
	app.Key("pagedown")
	app.Key("mod+c")
	waitForCopy(t, history, "one", nil)

	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.MoveDown.Enabled = true
	})
	app.Key("down")
	app.Key("mod+c")
	waitForCopy(t, history, "two", nil)

	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.JumpLast.Enabled = true
	})
	app.Key("end")
	app.Key("mod+c")
	waitForCopy(t, history, "three", nil)
}

func TestPanelShortcutHelpTracksLiveConfiguration(t *testing.T) {
	history := &fakeHistory{
		updates: make(chan struct{}, 1),
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip"},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("id:history-shortcuts")
	app.WaitFor("text:"+i18n.T(i18n.PanelShortcutPasteNth)+" >> nth=0", 2*time.Second)
	app.WaitFor("text:Backspace >> nth=0", 2*time.Second)
	app.Key("escape")
	app.WaitUntil(2*time.Second, func() bool {
		return !app.Exists("text:" + i18n.T(i18n.PanelShortcutPasteNth))
	})

	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Delete = settings.ShortcutBinding{Enabled: false, Keys: "Backspace"}
		s.Window.MoveDown.Enabled = false
		s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "Alt+Shift+C"}
		s.Window.ShortcutHelp = settings.ShortcutBinding{Enabled: true, Keys: "Alt+H"}
	})
	app.Key("alt+h")
	app.WaitFor("text:"+i18n.T(i18n.PanelShortcutPasteNth)+" >> nth=0", 2*time.Second)
	app.WaitFor("text:Alt+Shift+C", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.PanelShortcutHelp), 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.SettingsShortcutMoveUp), 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.SettingsShortcutJumpLast), 2*time.Second)
	if app.Exists("text:" + i18n.T(i18n.CommonDelete)) {
		t.Fatal("disabled delete shortcut is still listed in the help sheet")
	}
	if app.Exists("text:" + i18n.T(i18n.SettingsShortcutMoveDown)) {
		t.Fatal("disabled move down shortcut is still listed in the help sheet")
	}
	if app.Exists("text:Backspace") {
		t.Fatal("stale default Backspace label stayed in the help sheet")
	}
}

func TestPanelHasNoModifierKeyHintBadges(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip"},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.KeyDown("ctrl")
	app.Advance(100 * time.Millisecond)
	for _, id := range []string{"history-key-hint-one", "history-key-hint-two", "panel-key-hint", "history-toolbar-hint"} {
		if app.Exists("id:" + id) {
			t.Fatalf("modifier key hint badge %q is still rendered", id)
		}
	}
	app.KeyUp("ctrl")
}
