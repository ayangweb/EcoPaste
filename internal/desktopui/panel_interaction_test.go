package desktopui

import (
	"fmt"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func assertNoPanelActions(t *testing.T, app *nsgotest.App, history *fakeHistory) {
	t.Helper()
	requireNoHistoryCalls(t, app, history, "component keyboard")
	history.mu.Lock()
	defer history.mu.Unlock()
	if history.copyCalls != 0 || history.copyTextCall != 0 || history.pasteCalls != 0 || history.favoriteTog != 0 || history.pinnedTog != 0 || history.deletedID != "" || history.clearCalls != 0 || history.editedID != "" || history.savedNoteID != "" || history.createdGroup.ID != "" {
		t.Fatalf("component keyboard reached history: copy=%d textCopy=%d paste=%d favorite=%d pin=%d delete=%q clear=%d edit=%q note=%q group=%q", history.copyCalls, history.copyTextCall, history.pasteCalls, history.favoriteTog, history.pinnedTog, history.deletedID, history.clearCalls, history.editedID, history.savedNoteID, history.createdGroup.ID)
	}
}

func TestPanelEditorsKeepNativeKeyboard(t *testing.T) {
	for _, tc := range []struct{ name, key, input, save string }{
		{"group", "mod+n", "group-name-input", ""},
		{"note", "mod+m", "note-editor-input", "note-save"},
		{"edit", "mod+e", "edit-editor-input", "edit-save"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			history := &fakeHistory{items: alignmentItems()}
			app := startPanel(t, Model{History: history})
			app.Key(tc.key)
			input := "id:" + tc.input
			app.WaitFor(input, time.Second)
			app.Clear(input)
			app.Type(input, "Alpha beta")
			app.Select(input, 0, 5)
			app.Key("mod+c")
			if app.Clipboard != "Alpha" {
				t.Fatalf("native Copy = %q", app.Clipboard)
			}
			app.Key("mod+x")
			if app.Find(input).Text != " beta" {
				t.Fatalf("native Cut = %q", app.Find(input).Text)
			}
			app.Select(input, 0, 0)
			app.Clipboard = "Pasted"
			app.Key("mod+v")
			if app.Find(input).Text != "Pasted beta" {
				t.Fatalf("native Paste = %q", app.Find(input).Text)
			}
			app.Select(input, 0, 6)
			app.Key("backspace")
			if app.Find(input).Text != " beta" {
				t.Fatalf("native Delete = %q", app.Find(input).Text)
			}
			for _, key := range []string{"mod+1", "mod+d", "mod+t", "mod+f", "mod+k", "pageup", "pagedown"} {
				app.Key(key)
			}
			assertNoPanelActions(t, app, history)
			if app.Exists("id:delete-confirm") || app.Exists("id:clear-confirm") || app.Exists("id:history-shortcuts-icon >> role:dialog") {
				t.Fatal("editor keyboard opened another panel component")
			}
			// Explicit submission still acts on the component that owns the draft.
			app.Clear(input)
			app.Type(input, "Saved draft")
			if tc.save == "" {
				app.Key("enter")
			} else {
				app.Press("id:" + tc.save)
			}
			app.WaitForGone(input, time.Second)
			switch tc.name {
			case "group":
				waitHistory(t, app, history, func(h *fakeHistory) bool { return h.createdGroup.Name == "Saved draft" })
			case "note":
				waitHistory(t, app, history, func(h *fakeHistory) bool { return h.savedNote == "Saved draft" })
			case "edit":
				waitHistory(t, app, history, func(h *fakeHistory) bool { return h.editedText == "Saved draft" })
			}
		})
	}
}

func TestPanelNonModalPopupsOwnKeyboard(t *testing.T) {
	for _, tc := range []struct {
		name  string
		open  func(*nsgotest.App)
		popup string
	}{
		{"filter", func(a *nsgotest.App) { a.Press("id:history-filter") }, "id:filter-text"},
		{"row menu", func(a *nsgotest.App) { a.RightClick("id:history-row-one") }, "id:row-menu-copy"},
		{"group menu", func(a *nsgotest.App) { a.RightClick("id:capsule-group-g0") }, "id:group-rename-g0"},
		{"overflow", func(a *nsgotest.App) { a.Press("id:group-overflow") }, "role:menu"},
		{"help", func(a *nsgotest.App) { a.Key("mod+k") }, "text:Paste by number >> nth=0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			groups := make([]presentation.GroupOption, 8)
			for i := range groups {
				groups[i] = presentation.GroupOption{ID: fmt.Sprintf("g%d", i), Name: fmt.Sprintf("Group %d", i)}
			}
			history := &fakeHistory{items: alignmentItems(), groups: groups}
			app := startPanel(t, Model{History: history})
			tc.open(app)
			app.WaitFor(tc.popup, time.Second)
			for _, key := range []string{"mod+c", "mod+v", "mod+1", "backspace", "mod+d", "mod+t", "mod+f"} {
				app.Key(key)
			}
			assertNoPanelActions(t, app, history)
			if tc.name != "help" {
				app.Key("mod+k")
				if app.Exists("text:Paste by number >> nth=0") {
					t.Fatal("shortcut help opened over another popup")
				}
			}
			app.Key("down")
			app.Key("escape")
			app.WaitForGone(tc.popup, time.Second)
			app.Focus("id:history-list")
			app.Key("mod+c")
			waitForCopy(t, app, history, "one", nil)
		})
	}
}

func TestPanelSearchIMEAndSelectionKeepKeyboard(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), updates: make(chan struct{}, 1)}
	app := startPanel(t, Model{History: history})
	app.Compose("id:history-search", "候选")
	for _, key := range []string{"enter", "down", "mod+1", "mod+d", "mod+k"} {
		app.Key(key)
	}
	assertNoPanelActions(t, app, history)
	if app.Exists("id:history-preview") {
		t.Fatal("composition opened a preview")
	}
	app.Compose("id:history-search", "")
	app.Type("id:history-search", "clip")
	app.Select("id:history-search", 0, 4)
	app.Key("mod+c")
	if app.Clipboard != "clip" {
		t.Fatalf("search Copy = %q", app.Clipboard)
	}
	app.Key("mod+alt+c")
	assertNoPanelActions(t, app, history)
	app.Key("backspace")
	if searchText(app) != "" || app.Exists("id:delete-confirm") {
		t.Fatal("deleting search selection reached the history")
	}
	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "Enter"}
		s.Window.Paste.Enabled = false
	})
	app.Type("id:history-search", "clip")
	app.Select("id:history-search", 0, 4)
	app.Key("enter")
	assertNoPanelActions(t, app, history)
}

func TestPanelAltBindingsStayLocalDuringSearchAndWorkInList(t *testing.T) {
	history := &fakeHistory{items: alignmentItems(), updates: make(chan struct{}, 1)}
	app := startPanel(t, Model{History: history})
	updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
		s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "Alt+Shift+C"}
	})
	app.Type("id:history-search", "clip")
	app.Key("alt+shift+c")
	assertNoPanelActions(t, app, history)
	app.Focus("id:history-list")
	app.Key("alt+shift+c")
	waitForCopy(t, app, history, "one", nil)
}

func TestPanelListActivationRespectsShortcutSettings(t *testing.T) {
	for _, focus := range []string{"history-list", "history-row-one"} {
		t.Run(focus, func(t *testing.T) {
			history := &fakeHistory{items: alignmentItems(), updates: make(chan struct{}, 1)}
			app := startPanel(t, Model{History: history})
			updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
				s.Window.Paste.Enabled = false
				s.Window.Preview.Enabled = false
				s.Window.MoveUp.Enabled = false
				s.Window.MoveDown.Enabled = false
				s.Window.JumpFirst.Enabled = false
				s.Window.JumpLast.Enabled = false
				s.Window.PageUp.Enabled = false
				s.Window.PageDown.Enabled = false
			})
			app.Focus("id:" + focus)
			for _, key := range []string{"enter", "space", "down", "end", "pagedown", "up", "home", "pageup"} {
				app.Key(key)
			}
			assertNoPanelActions(t, app, history)
			if app.Exists("id:history-preview") {
				t.Fatal("disabled preview opened from the list")
			}
			app.Key("mod+c")
			waitForCopy(t, app, history, "one", nil)
			history.mu.Lock()
			history.copyCalls = 0
			history.copiedID = ""
			history.mu.Unlock()
			updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
				s.Window.Paste = settings.ShortcutBinding{Enabled: true, Keys: "Control+Shift+J"}
			})
			app.Focus("id:" + focus)
			app.Key("enter")
			assertNoPanelActions(t, app, history)
			app.Key("mod+shift+j")
			waitForPaste(t, app, history, "one")
		})
	}
}

func TestPanelShortcutRebindingReleasesEachGeneration(t *testing.T) {
	history := &fakeHistory{items: alignmentItems()}
	var state *panelState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		preparePanelScope(cx)
		state = newPanelState(cx, Model{History: history})
		return panelMainRoot(cx, state, state.model)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 560))
	app.WaitFor("text:First clip", time.Second)
	app.Focus("id:history-list")
	baseline := len(app.KeyCommands())
	for range 100 {
		previous := state.shortcutOwner
		app.Post(state.rebindShortcuts)
		app.Settle()
		if previous == state.shortcutOwner || !previous.Disposed() {
			t.Fatal("old shortcut generation retained its scope")
		}
		if count := len(app.KeyCommands()); count != baseline {
			t.Fatalf("shortcut count grew from %d to %d", baseline, count)
		}
	}
	for range 3 {
		app.Key("mod+n")
		app.WaitFor("id:group-name-input", time.Second)
		app.Key("escape")
		app.WaitForGone("id:group-name-input", time.Second)
	}
	app.Focus("id:history-list")
	app.Key("mod+c")
	waitForCopy(t, app, history, "one", nil)
}
