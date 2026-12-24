package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPanelEmptySearchDeleteKeysRemoveSelectedRow(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "First clip", CanDelete: true, DeleteConfirm: true},
		{ID: "two", Kind: "text", Title: "Second clip", CanDelete: true, DeleteConfirm: true},
	}}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	// With an empty query Backspace stays with the text field and must not
	// delete the selected row, whether the search box or the list owns focus.
	app.Key("backspace")
	time.Sleep(150 * time.Millisecond)
	if app.Exists("id:delete-confirm") {
		t.Fatal("Backspace deleted the selected row while the search was empty")
	}
	waitForSearchFocus(t, app, "pressing backspace with an empty query")

	app.Key("delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Press("id:delete-cancel")
	app.WaitForGone("id:delete-confirm", 2*time.Second)
	waitForSearchFocus(t, app, "cancelling delete with delete")

	app.Press("text:First clip")
	app.WaitUntil(2*time.Second, func() bool { return !app.Find("id:history-search").Focused })
	app.Key("backspace")
	time.Sleep(150 * time.Millisecond)
	if app.Exists("id:delete-confirm") {
		t.Fatal("Backspace deleted the selected row from the list")
	}
	app.Key("delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Press("id:delete-cancel")
	app.WaitForGone("id:delete-confirm", 2*time.Second)
}

func TestPanelSearchDeleteKeysYieldToTextEditingWithQuery(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "First clip", CanDelete: true, DeleteConfirm: true},
		{ID: "two", Kind: "text", Title: "Second clip", CanDelete: true, DeleteConfirm: true},
	}}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)

	app.Type("id:history-search", "First")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "First" })
	app.Key("delete")
	if app.Exists("id:delete-confirm") {
		t.Fatal("Delete removed a row while the search query was non-empty")
	}
	app.KeyPress("id:history-search", "Backspace")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "Firs" })
	if app.Exists("id:delete-confirm") {
		t.Fatal("Backspace removed a row while the search query was non-empty")
	}

	// Clearing the query re-arms the empty-search delete shortcuts.
	app.Clear("id:history-search")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "" })
	app.Key("delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Press("id:delete-cancel")
	app.WaitForGone("id:delete-confirm", 2*time.Second)
	waitForSearchFocus(t, app, "cancelling delete after clearing query")
}

func TestPanelResetOpenRearmsSearchDeleteShortcuts(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "First clip", CanDelete: true, DeleteConfirm: true},
		{ID: "two", Kind: "text", Title: "Second clip", CanDelete: true, DeleteConfirm: true},
	}}
	env := func(lifecycle core.Lifecycle) core.Environment {
		return panelTestEnv(lifecycle)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Environment(env(core.LifecycleActive)), nsgotest.Size(420, 612))
	app.WaitFor("text:First clip", 2*time.Second)
	app.Type("id:history-search", "Second")
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "Second" })

	history.mu.Lock()
	history.openBehavior = presentation.HistoryOpenBehavior{ScrollTop: true}
	history.openSet = true
	history.mu.Unlock()
	app.SetEnvironment(env(core.LifecycleInactive))
	app.SetEnvironment(env(core.LifecycleActive))
	app.WaitFor("text:First clip", 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool { return searchText(app) == "" })
	waitForSearchFocus(t, app, "reset open")
	app.Key("delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Press("id:delete-cancel")
	app.WaitForGone("id:delete-confirm", 2*time.Second)
}
