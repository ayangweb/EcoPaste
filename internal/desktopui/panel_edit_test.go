package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestPanelEditsHistoryText(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{
			Enabled: true, Kind: "text", Title: "First clip", Text: "First clip",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.RightClick("id:history-row-one")
	app.WaitFor("id:row-menu-edit", 2*time.Second)
	app.Press("id:row-menu-edit")
	app.WaitFor("id:edit-editor-input", 2*time.Second)
	app.Clear("id:edit-editor-input")
	app.Type("id:edit-editor-input", "Updated clip")
	app.Press("id:edit-save")
	app.WaitFor("text:"+i18n.T(i18n.NoticeEditSaved)+" >> nth=0", 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:edit-editor-input") })
	app.WaitFor("text:Updated clip", 2*time.Second)
	history.mu.Lock()
	editedID, editedText := history.editedID, history.editedText
	history.mu.Unlock()
	if editedID != "one" || editedText != "Updated clip" {
		t.Fatalf("saved edit = (%q, %q), want (one, Updated clip)", editedID, editedText)
	}
}

func TestPanelEditEditorShortcutAndFailureKeepsDraft(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{
			Enabled: true, Kind: "text", Title: "First clip", Text: "First clip",
		},
		saveEditErr: errors.New("disk full"),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	app.Key("mod+e")
	app.WaitFor("id:edit-editor-input", 2*time.Second)
	app.Type("id:edit-editor-input", " will fail")
	app.Press("id:edit-save")
	app.WaitFor("text:"+i18n.T(i18n.NoticeEditSaveFailed)+" >> nth=0", 2*time.Second)
	app.WaitFor("text:disk full", 2*time.Second)
	if !app.Exists("id:edit-editor-input") {
		t.Fatal("edit editor closed after a failed save")
	}
	history.mu.Lock()
	editedID := history.editedID
	history.mu.Unlock()
	if editedID != "" {
		t.Fatalf("failed save recorded edit %q", editedID)
	}
	app.Press("id:edit-cancel")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:edit-editor-input") })
}

func TestPanelEditCancelDiscardsChanges(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	app.Key("mod+e")
	app.WaitFor("id:edit-editor-input", 2*time.Second)
	app.Type("id:edit-editor-input", " changed")
	app.Press("id:edit-cancel")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:edit-editor-input") })
	history.mu.Lock()
	editedID := history.editedID
	history.mu.Unlock()
	if editedID != "" {
		t.Fatalf("cancel saved edit %q", editedID)
	}
}

func TestPanelEditShowsRichHintAndHandlesUnchangedSave(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", SubKind: "html", Title: "Rich clip"}},
		editContent: presentation.EditContent{
			ID: "one", Text: "Rich clip", Rich: true,
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Rich clip", 2*time.Second)
	app.Press("text:Rich clip")
	app.Key("mod+e")
	app.WaitFor("id:edit-editor-input", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.EditRichHint), 2*time.Second)
	// Saving untouched text closes the editor without writing.
	app.Press("id:edit-save")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:edit-editor-input") })
	history.mu.Lock()
	editedID := history.editedID
	history.mu.Unlock()
	if editedID != "" {
		t.Fatalf("unchanged save wrote edit %q", editedID)
	}
}

func TestPanelEditMenuIgnoresNonTextRows(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "img", Kind: "image", Title: "Screenshot"}},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Screenshot", 2*time.Second)
	app.RightClick("id:history-row-img")
	app.WaitFor("id:row-menu-copy", 2*time.Second)
	if app.Exists("id:row-menu-edit") {
		t.Fatal("image row offered the text edit item")
	}
}

func TestPanelEditShortcutIgnoresNonTextRows(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "img", Kind: "image", Title: "Screenshot"}},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Screenshot", 2*time.Second)
	app.Press("text:Screenshot")
	app.Key("mod+e")
	time.Sleep(150 * time.Millisecond)
	if app.Exists("id:edit-editor-input") {
		t.Fatal("edit shortcut opened the editor for an image row")
	}
	history.mu.Lock()
	previewed := history.previewedID
	history.mu.Unlock()
	if previewed != "" && previewed != "img" {
		t.Fatalf("edit shortcut previewed unexpected item %q", previewed)
	}
}

func TestPanelEditOpenFailureShowsNotice(t *testing.T) {
	history := &fakeHistory{
		items:          []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		editContentErr: errors.New("database locked"),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	app.Key("mod+e")
	app.WaitFor("text:"+i18n.T(i18n.NoticeEditOpenFailed)+" >> nth=0", 2*time.Second)
	app.WaitFor("text:database locked", 2*time.Second)
	if app.Exists("id:edit-editor-input") {
		t.Fatal("edit editor opened after a failed load")
	}
}

func TestPanelEditShortcutIgnoresSelectionMode(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip"},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("id:history-multi")
	app.WaitFor("id:history-exit-multi", 2*time.Second)
	app.Key("mod+e")
	time.Sleep(150 * time.Millisecond)
	if app.Exists("id:edit-editor-input") {
		t.Fatal("edit shortcut opened the editor in selection mode")
	}
}
