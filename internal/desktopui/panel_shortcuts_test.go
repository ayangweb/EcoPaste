package desktopui

import (
	"sync"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func TestPanelHonorsConfiguredShortcutsAndUpdatesLive(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip"},
		},
		updates: make(chan struct{}, 1),
	}
	var mu sync.Mutex
	bindings := shortcut.AppBindings(nil, false)
	bindings["copy"] = "Control+Shift+C"
	bindings["favorite"] = ""
	bindings["activate"] = ""
	bindings["pasteNth"] = ""
	model := Model{
		History: history,
		PanelShortcuts: func() map[string]string {
			mu.Lock()
			defer mu.Unlock()
			out := make(map[string]string, len(bindings))
			for key, value := range bindings {
				out[key] = value
			}
			return out
		},
	}
	app := startPanel(t, model)
	app.WaitFor("text:First clip", 2*time.Second)
	app.Focus("id:history-list")
	app.Key("down")

	// The default copy shortcut is replaced by the configured combination.
	app.Key("mod+c")
	time.Sleep(150 * time.Millisecond)
	if copiedID(history) != "" {
		t.Fatal("the replaced default copy shortcut still copied")
	}
	app.Key("mod+shift+c")
	app.WaitUntil(2*time.Second, func() bool { return copiedID(history) == "two" })
	if copiedID(history) != "two" {
		t.Fatal("custom copy did not copy")
	}

	// Disabled actions stop responding.
	app.Key("mod+d")
	app.Key("mod+1")
	app.Key("enter")
	time.Sleep(150 * time.Millisecond)
	history.mu.Lock()
	favorite, pasted := history.favoriteTog, history.pastedID
	history.mu.Unlock()
	if favorite != 0 {
		t.Fatalf("disabled favorite toggled %d times", favorite)
	}
	if pasted != "" {
		t.Fatalf("disabled paste shortcuts pasted %q", pasted)
	}

	// The cheat sheet shows the effective keys and marks disabled actions off.
	app.Press("id:history-shortcuts")
	app.WaitFor("text:"+i18n.T(i18n.SettingsShortcutsDisabled)+" >> nth=0", 2*time.Second)
	app.Key("escape")
	app.WaitUntil(2*time.Second, func() bool {
		return !app.Exists("text:" + i18n.T(i18n.SettingsShortcutsDisabled))
	})

	// A settings update rebinds the live panel: the update triggers a reload,
	// and the reloaded panel picks up the new favorite binding while the old
	// copy binding stays gone.
	before := queryCount(history)
	mu.Lock()
	bindings["copy"] = ""
	bindings["favorite"] = "Control+Alt+D"
	mu.Unlock()
	history.updates <- struct{}{}
	app.WaitUntil(2*time.Second, func() bool { return queryCount(history) > before })
	app.Key("mod+alt+d")
	app.WaitUntil(2*time.Second, func() bool { return favoriteTog(history) == 1 })
}

func queryCount(history *fakeHistory) int {
	history.mu.Lock()
	defer history.mu.Unlock()
	return len(history.queries)
}

func copiedID(history *fakeHistory) string {
	history.mu.Lock()
	defer history.mu.Unlock()
	return history.copiedID
}

func favoriteTog(history *fakeHistory) int {
	history.mu.Lock()
	defer history.mu.Unlock()
	return history.favoriteTog
}
