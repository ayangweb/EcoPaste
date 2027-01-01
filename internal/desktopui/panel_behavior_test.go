package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func panelHistoryItems() []presentation.HistoryItem {
	return []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "First clip", CanDelete: true, DeleteConfirm: true},
		{ID: "two", Kind: "text", Title: "Second clip", CanDelete: true, DeleteConfirm: true},
		{ID: "three", Kind: "text", Title: "Third clip", CanDelete: true, DeleteConfirm: true},
	}
}

func searchText(app *nsgotest.App) string {
	views := app.Query("id:history-search")
	if len(views) == 0 {
		return ""
	}
	return views[0].Text
}

func TestPanelSearchSpaceTogglesPreviewOnlyWhenEmpty(t *testing.T) {
	history := &fakeHistory{
		items: panelHistoryItems(),
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Preview body",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	if got := searchText(app); got != "" {
		t.Fatalf("space in the empty search field left %q behind", got)
	}
	app.Key("space")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Preview body") })

	app.Type("id:history-search", "First clip")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "First clip" })
	if app.Exists("text:Preview body") {
		t.Fatal("typing a space inside the query toggled the preview")
	}
}

func TestPanelSingleAndDoubleClickActions(t *testing.T) {
	cases := []struct {
		name      string
		behavior  presentation.PanelBehavior
		double    bool
		immediate bool
		copyID    string
		pasteID   string
	}{
		{name: "single paste", behavior: presentation.PanelBehavior{SingleClick: true, Paste: true}, immediate: true, pasteID: "one"},
		{name: "single copy", behavior: presentation.PanelBehavior{SingleClick: true}, immediate: true, copyID: "one"},
		{name: "single waits with double click enabled", behavior: presentation.PanelBehavior{SingleClick: true, DoubleClick: true, Paste: true}, pasteID: "one"},
		{name: "double paste", behavior: presentation.PanelBehavior{SingleClick: true, DoubleClick: true, Paste: true}, double: true, pasteID: "one"},
		{name: "double copy", behavior: presentation.PanelBehavior{SingleClick: true, DoubleClick: true}, double: true, copyID: "one"},
		{name: "double-only paste", behavior: presentation.PanelBehavior{DoubleClick: true, Paste: true}, double: true, pasteID: "one"},
		{name: "double-only copy", behavior: presentation.PanelBehavior{DoubleClick: true}, double: true, copyID: "one"},
		{name: "disabled", behavior: presentation.PanelBehavior{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			history := &fakeHistory{
				items:        panelHistoryItems(),
				panelOptions: presentation.HistoryPanelOptions{Behavior: tc.behavior},
			}
			app := startPanel(t, Model{History: history})
			app.WaitFor("text:First clip", 2*time.Second)
			if tc.double {
				app.DoublePress("text:First clip")
			} else {
				app.Press("text:First clip")
			}
			hasAction := tc.copyID != "" || tc.pasteID != ""
			if hasAction && (tc.immediate || tc.double) {
				waitHistory(t, app, history, func(h *fakeHistory) bool { return h.copyCalls+h.pasteCalls > 0 })
			} else if hasAction {
				// Single-click-only modes run the action immediately; with a
				// double-click action configured the single click must wait
				// through the double-click window first.
				app.Advance(singleClickDelay / 2)
				app.Settle()
				if copies, pastes := countCalls(history); copies != 0 || pastes != 0 {
					t.Fatalf("single click action ran before the double-click window elapsed: copies=%d pastes=%d", copies, pastes)
				}
				app.Advance(singleClickDelay / 2)
				waitHistory(t, app, history, func(h *fakeHistory) bool { return h.copyCalls+h.pasteCalls > 0 })
			}
			// Advance past any cancelled double-click timer to prove it never
			// fires after the interaction finished.
			app.Advance(singleClickDelay)
			app.Settle()
			history.mu.Lock()
			copyID, pasteID := history.copiedID, history.pastedID
			copyCalls, pasteCalls := history.copyCalls, history.pasteCalls
			history.mu.Unlock()
			if copyID != tc.copyID || pasteID != tc.pasteID {
				t.Fatalf("actions = (copy %q, paste %q), want (%q, %q)", copyID, pasteID, tc.copyID, tc.pasteID)
			}
			if tc.copyID != "" && copyCalls != 1 {
				t.Fatalf("copy calls = %d, want 1", copyCalls)
			}
			if tc.pasteID != "" && pasteCalls != 1 {
				t.Fatalf("paste calls = %d, want 1", pasteCalls)
			}
			if app.Exists("id:history-preview") {
				t.Fatal("a click opened the preview overlay")
			}
		})
	}
}

func TestPanelMiddleClickPastesPlainTextWhenEnabled(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "disabled", true: "enabled"}[enabled], func(t *testing.T) {
			history := &fakeHistory{
				items: panelHistoryItems(),
				panelOptions: presentation.HistoryPanelOptions{Behavior: presentation.PanelBehavior{
					MiddleClickPastePlain: enabled,
				}},
			}
			app := startPanel(t, Model{History: history})
			app.WaitFor("text:Second clip", 2*time.Second)

			app.MouseDown("text:Second clip", core.MouseButtonMiddle)
			app.MouseUp("text:Second clip", core.MouseButtonMiddle)
			if enabled {
				waitHistory(t, app, history, func(h *fakeHistory) bool { return h.pastePlainCalls == 1 })
			} else {
				app.Settle()
			}
			history.mu.Lock()
			plainID, plainCalls := history.pastedPlainID, history.pastePlainCalls
			normalID, pasteCalls := history.pastedID, history.pasteCalls
			history.mu.Unlock()
			if enabled {
				if plainID != "two" || plainCalls != 1 || normalID != "" || pasteCalls != 0 {
					t.Fatalf("plain paste = (%q, %d), normal paste = (%q, %d)", plainID, plainCalls, normalID, pasteCalls)
				}
				if app.Exists("id:history-preview") {
					t.Fatal("middle click opened the preview overlay")
				}
				return
			}
			if plainCalls != 0 || pasteCalls != 0 {
				t.Fatalf("disabled middle click still pasted: plain=%d normal=%d", plainCalls, pasteCalls)
			}
		})
	}
}

func TestPanelOpenBehaviorPreservesAndResetsView(t *testing.T) {
	history := &fakeHistory{items: panelHistoryItems()}
	env := func(lifecycle core.Lifecycle) core.Environment {
		return panelTestEnv(lifecycle)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Environment(env(core.LifecycleActive)), nsgotest.Size(420, 612))
	app.WaitFor("text:First clip", 2*time.Second)

	// Select the second row and narrow the view to favorites before hiding.
	app.Press("text:Second clip")
	app.Type("id:history-search", "Second")
	app.WaitUntil(2*time.Second, func() bool { return len(app.Query("text:First clip")) == 0 })

	history.mu.Lock()
	history.openBehavior = presentation.HistoryOpenBehavior{Filter: "preserve", GroupID: "preserve"}
	history.openSet = true
	history.mu.Unlock()
	app.SetEnvironment(env(core.LifecycleInactive))
	app.SetEnvironment(env(core.LifecycleActive))
	app.WaitFor("text:Second clip", 2*time.Second)
	if app.Exists("text:First clip") {
		t.Fatal("preserve open behavior dropped the search query")
	}
	if got := searchText(app); got != "Second" {
		t.Fatalf("search text after preserved open = %q, want Second", got)
	}

	history.mu.Lock()
	history.openBehavior = presentation.HistoryOpenBehavior{ScrollTop: true}
	history.mu.Unlock()
	app.SetEnvironment(env(core.LifecycleInactive))
	app.SetEnvironment(env(core.LifecycleActive))
	app.WaitFor("text:First clip", 2*time.Second)
	if got := searchText(app); got != "" {
		t.Fatalf("search text after reset open = %q, want empty", got)
	}
	app.Key("enter")
	waitHistory(t, app, history, func(h *fakeHistory) bool { return h.pastedID == "one" })
}

func TestPanelSelectionAfterDeleteMovesToNeighbor(t *testing.T) {
	history := &fakeHistory{
		items: panelHistoryItems(),
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "Clip",
			Text:    "Preview body",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)

	app.Press("text:Second clip")
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Key("delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Press("id:delete-confirm-action")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Second clip") })
	app.Key("escape")
	app.Key("enter")
	waitHistory(t, app, history, func(h *fakeHistory) bool { return h.pastedID == "three" })

	// Deleting the last row falls back to the new last row.
	app.Key("space")
	app.Key("delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Press("id:delete-confirm-action")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Third clip") })
	app.Key("escape")
	app.Key("enter")
	waitHistory(t, app, history, func(h *fakeHistory) bool { return h.pastedID == "one" })
}

func TestPanelModNCreatesGroupAndEscapeClosesPrompt(t *testing.T) {
	history := &fakeHistory{items: panelHistoryItems()}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)

	app.Key("mod+n")
	app.WaitFor("id:group-name-input", 2*time.Second)
	app.Key("escape")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:group-name-input") })

	app.Key("mod+n")
	app.WaitFor("id:group-name-input", 2*time.Second)
	app.Type("id:group-name-input", "Work")
	app.Key("enter")
	waitHistory(t, app, history, func(h *fakeHistory) bool { return h.createdGroup.Name == "Work" })
}
