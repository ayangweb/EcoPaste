package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func waitForSearchFocus(t *testing.T, app *nsgotest.App, context string) {
	t.Helper()
	app.WaitUntil(2*time.Second, func() bool { return app.Find("id:history-search").Focused })
	if !app.Find("id:history-search").Focused {
		t.Fatalf("%s did not restore search focus", context)
	}
}

func TestPanelClosingDialogsRestoresSearchFocus(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{{ID: "g-work", Name: "Work"}},
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip", CanDelete: true, DeleteConfirm: true, Favorite: true},
			{ID: "two", Kind: "text", Title: "Second clip", CanDelete: true, DeleteConfirm: true, Favorite: true},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	app.Key("mod+n")
	app.WaitFor("id:group-name-input", 2*time.Second)
	app.Key("escape")
	app.WaitForGone("id:group-name-input", 2*time.Second)
	waitForSearchFocus(t, app, "closing the group prompt")

	app.Key("mod+m")
	app.WaitFor("id:note-editor-input", 2*time.Second)
	app.Key("escape")
	app.WaitForGone("id:note-editor-input", 2*time.Second)
	waitForSearchFocus(t, app, "closing the note editor with Escape")

	app.Key("mod+m")
	app.WaitFor("id:note-editor-input", 2*time.Second)
	app.Press("id:note-cancel")
	app.WaitForGone("id:note-editor-input", 2*time.Second)
	waitForSearchFocus(t, app, "closing the note editor with Cancel")

	app.Press("id:history-clear")
	app.WaitFor("id:clear-confirm", 2*time.Second)
	app.Press("id:clear-cancel")
	app.WaitForGone("id:clear-confirm", 2*time.Second)
	waitForSearchFocus(t, app, "cancelling clear history")

	app.Press("id:history-clear")
	app.WaitFor("id:clear-confirm", 2*time.Second)
	history.mu.Lock()
	queriesBefore := len(history.queries)
	history.mu.Unlock()
	app.Press("id:clear-protected")
	app.WaitForGone("id:clear-confirm", 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.clearCalls == 1 && len(history.queries) > queriesBefore
	})
	app.Settle()
	waitForSearchFocus(t, app, "confirming clear history")

	app.Focus("id:history-row-one")
	app.Key("delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Press("id:delete-cancel")
	app.WaitForGone("id:delete-confirm", 2*time.Second)
	waitForSearchFocus(t, app, "cancelling delete")

	app.Focus("id:history-row-one")
	app.Key("delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Press("id:delete-confirm-action")
	app.WaitForGone("id:delete-confirm", 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.deletedID == "one"
	})
	waitForSearchFocus(t, app, "confirming delete")

	app.RightClick("id:capsule-group-g-work")
	app.WaitFor("id:group-delete-g-work", 2*time.Second)
	app.Press("id:group-delete-g-work")
	app.WaitFor("id:group-delete-confirm", 2*time.Second)
	app.Press("id:group-delete-cancel")
	app.WaitForGone("id:group-delete-confirm", 2*time.Second)
	waitForSearchFocus(t, app, "cancelling group deletion")

	app.RightClick("id:capsule-group-g-work")
	app.WaitFor("id:group-delete-g-work", 2*time.Second)
	app.Press("id:group-delete-g-work")
	app.WaitFor("id:group-delete-confirm", 2*time.Second)
	app.Press("id:group-delete-confirm-action")
	app.WaitForGone("id:group-delete-confirm", 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.deletedGroup == "g-work"
	})
	waitForSearchFocus(t, app, "confirming group deletion")
}

func TestPanelClosingMenusRestoresSearchFocus(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitForSearchFocus(t, app, "panel open")

	app.Press("id:history-filter")
	app.WaitFor("id:filter-text", 2*time.Second)
	app.Press("id:filter-text")
	app.WaitForGone("id:filter-text", 2*time.Second)
	waitForSearchFocus(t, app, "selecting a filter")

	app.Press("id:history-filter")
	app.WaitFor("id:filter-text", 2*time.Second)
	app.Key("escape")
	app.WaitForGone("id:filter-text", 2*time.Second)
	waitForSearchFocus(t, app, "dismissing the filter menu")

	app.Press("id:history-shortcuts")
	app.WaitFor("text:Ctrl+1–0", 2*time.Second)
	app.Key("escape")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Ctrl+1–0") })
	waitForSearchFocus(t, app, "closing shortcut help with Escape")

	app.Press("id:history-shortcuts")
	app.WaitFor("text:Ctrl+1–0", 2*time.Second)
	app.Key("mod+k")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Ctrl+1–0") })
	waitForSearchFocus(t, app, "closing shortcut help with the shortcut")
}
