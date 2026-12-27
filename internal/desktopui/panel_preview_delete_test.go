package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestPanelPreviewDeleteKeepsPreviewUntilDeletion(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "Protected clip", CanDelete: false},
			{ID: "two", Kind: "text", Title: "Removable clip", CanDelete: true, DeleteConfirm: true},
		},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "Clip",
			Text:    "Preview body",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Protected clip", 2*time.Second)

	// Deleting a protected row is a no-op and must leave the preview open.
	app.Press("text:Protected clip")
	app.Key("space")
	app.WaitFor("id:history-preview", 2*time.Second)
	app.Key("delete")
	if app.Exists("id:delete-confirm") {
		t.Fatal("Delete opened a confirmation for a protected row")
	}
	if !app.Exists("id:history-preview") {
		t.Fatal("Delete closed the preview of a protected row")
	}
	waitHistory(t, app, history, func(h *fakeHistory) bool { return h.deletedID == "" })

	// Cancelling the delete confirmation keeps the preview open.
	app.Key("escape")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:history-preview") })
	app.Press("text:Removable clip")
	app.Key("space")
	app.WaitFor("id:history-preview", 2*time.Second)
	app.Key("delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	// Wait out the confirmation dialog's enter transition before pressing its
	// cancel action.
	app.Advance(200 * time.Millisecond)
	if !app.Exists("id:history-preview") {
		t.Fatal("Delete confirmation closed the preview before confirmation")
	}
	app.Press("id:delete-cancel")
	app.WaitForGone("id:delete-confirm", 2*time.Second)
	if !app.Exists("id:history-preview") {
		t.Fatal("Cancelling delete closed the preview")
	}
	waitHistory(t, app, history, func(h *fakeHistory) bool { return h.deletedID == "" })

	// Confirming the deletion closes the preview like macOS does.
	app.Key("delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	app.Advance(200 * time.Millisecond)
	app.Press("id:delete-confirm-action")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:history-preview") })
	waitHistory(t, app, history, func(h *fakeHistory) bool { return h.deletedID == "two" })
}
