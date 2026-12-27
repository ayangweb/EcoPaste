package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func waitShortcutSuspend(t *testing.T, history *fakeHistory, want bool) {
	t.Helper()
	select {
	case got := <-history.shortcutSuspend:
		if got != want {
			t.Fatalf("shortcut suspended = %v, want %v", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("shortcut suspended = %v was not reported", want)
	}
}

func requireNoShortcutSuspend(t *testing.T, history *fakeHistory) {
	t.Helper()
	select {
	case got := <-history.shortcutSuspend:
		t.Fatalf("unexpected shortcut suspended = %v", got)
	default:
	}
}

func TestPanelItemShortcutMenuAndSave(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip", Shortcut: "Control+Alt+2"},
		},
		shortcutSuspend: make(chan bool, 8),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("id:history-row-one", 2*time.Second)

	app.RightClick("id:history-row-one")
	app.WaitFor("id:row-menu-shortcut", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.MenuSetShortcut), 2*time.Second)
	if app.Exists("id:row-menu-clear-shortcut") {
		t.Fatal("item without a shortcut showed Clear Shortcut")
	}
	app.Press("id:row-menu-shortcut")
	app.WaitFor("id:item-shortcut-editor", 2*time.Second)
	app.WaitFor("id:item-shortcut-recorder", 2*time.Second)
	if view := app.Find("id:item-shortcut-clear"); view == nil || !view.Props.Disabled {
		t.Fatal("empty shortcut allowed clearing")
	}

	app.Press("id:item-shortcut-recorder")
	waitShortcutSuspend(t, history, true)
	app.WaitFor("text:"+i18n.T(i18n.SettingsRecording)+" >> nth=0", 2*time.Second)
	app.KeyDown("ctrl")
	app.KeyDown("alt")
	app.KeyDown("k")
	waitShortcutSuspend(t, history, false)
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.savedShortcutID == "one" && history.savedShortcutValue == "Control+Alt+K"
	})
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:item-shortcut-editor") })
	app.WaitFor("text:"+i18n.T(i18n.NoticeShortcutSaved)+" >> nth=0", 2*time.Second)
	history.mu.Lock()
	shortcut := history.items[0].Shortcut
	history.mu.Unlock()
	if shortcut != "Control+Alt+K" {
		t.Fatalf("saved item shortcut = %q, want Control+Alt+K", shortcut)
	}
	requireNoShortcutSuspend(t, history)

	app.RightClick("id:history-row-one")
	app.WaitFor("id:row-menu-shortcut", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.MenuChangeShortcut), 2*time.Second)
	app.WaitFor("id:row-menu-clear-shortcut", 2*time.Second)
}

func TestPanelItemShortcutStartsWithExistingValueAndClears(t *testing.T) {
	history := &fakeHistory{
		items:           []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", Shortcut: "Control+Alt+1"}},
		shortcutSuspend: make(chan bool, 8),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("id:history-row-one", 2*time.Second)

	app.RightClick("id:history-row-one")
	app.WaitFor("id:row-menu-clear-shortcut", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.MenuChangeShortcut), 2*time.Second)
	app.Press("id:row-menu-shortcut")
	app.WaitFor("id:item-shortcut-clear", 2*time.Second)
	if view := app.Find("id:item-shortcut-clear"); view == nil || view.Props.Disabled {
		t.Fatal("clear was disabled for a shortcut item")
	}
	app.Press("id:item-shortcut-cancel")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:item-shortcut-editor") })
	requireNoShortcutSuspend(t, history)

	app.RightClick("id:history-row-one")
	app.WaitFor("id:row-menu-clear-shortcut", 2*time.Second)
	app.Press("id:row-menu-clear-shortcut")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.savedShortcutID == "one" && history.savedShortcutValue == ""
	})
	app.WaitFor("text:"+i18n.T(i18n.NoticeShortcutCleared)+" >> nth=0", 2*time.Second)
	app.RightClick("id:history-row-one")
	app.WaitFor("text:"+i18n.T(i18n.MenuSetShortcut), 2*time.Second)
	if app.Exists("id:row-menu-clear-shortcut") {
		t.Fatal("cleared item still showed Clear Shortcut")
	}
}

func TestPanelItemShortcutRejectsDuplicateAndRetries(t *testing.T) {
	history := &fakeHistory{
		items:           []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		saveShortcutErr: errors.New("Shortcut already in use"),
		shortcutSuspend: make(chan bool, 8),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("id:history-row-one", 2*time.Second)
	app.RightClick("id:history-row-one")
	app.WaitFor("id:row-menu-shortcut", 2*time.Second)
	app.Press("id:row-menu-shortcut")
	app.WaitFor("id:item-shortcut-recorder", 2*time.Second)
	app.Press("id:item-shortcut-recorder")
	waitShortcutSuspend(t, history, true)

	app.KeyDown("ctrl")
	app.KeyDown("alt")
	app.KeyDown("k")
	waitShortcutSuspend(t, history, false)
	waitShortcutSuspend(t, history, true)
	app.WaitFor("text:"+i18n.T(i18n.NoticeShortcutFailed)+" >> nth=0", 2*time.Second)
	app.WaitFor("text:Shortcut already in use >> nth=0", 2*time.Second)
	if !app.Exists("id:item-shortcut-editor") {
		t.Fatal("failed save closed the shortcut editor")
	}
	app.WaitFor("text:"+i18n.T(i18n.SettingsRecording)+" >> nth=0", 2*time.Second)

	history.mu.Lock()
	history.saveShortcutErr = nil
	history.mu.Unlock()
	app.KeyDown("ctrl")
	app.KeyDown("alt")
	app.KeyDown("j")
	waitShortcutSuspend(t, history, false)
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:item-shortcut-editor") })
	app.WaitFor("text:"+i18n.T(i18n.NoticeShortcutSaved)+" >> nth=0", 2*time.Second)
	history.mu.Lock()
	saved := history.savedShortcutValue
	history.mu.Unlock()
	if saved != "Control+Alt+J" {
		t.Fatalf("retried shortcut = %q, want Control+Alt+J", saved)
	}
	requireNoShortcutSuspend(t, history)
}

func TestPanelItemShortcutClosesOnEscapeAndButton(t *testing.T) {
	history := &fakeHistory{
		items:           []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		shortcutSuspend: make(chan bool, 8),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("id:history-row-one", 2*time.Second)
	app.RightClick("id:history-row-one")
	app.WaitFor("id:row-menu-shortcut", 2*time.Second)
	app.Press("id:row-menu-shortcut")
	app.WaitFor("id:item-shortcut-recorder", 2*time.Second)
	app.Press("id:item-shortcut-recorder")
	waitShortcutSuspend(t, history, true)
	app.Key("escape")
	waitShortcutSuspend(t, history, false)
	if !app.Exists("id:item-shortcut-editor") {
		t.Fatal("escape during recording closed the editor")
	}
	app.Press("id:item-shortcut-cancel")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:item-shortcut-editor") })
	requireNoShortcutSuspend(t, history)
	history.mu.Lock()
	savedID := history.savedShortcutID
	history.mu.Unlock()
	if savedID != "" {
		t.Fatalf("canceling saved shortcut for %q", savedID)
	}
}
