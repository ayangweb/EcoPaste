package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestPanelEditsHistoryNote(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", Note: "old note"}},
		preview: presentation.HistoryPreview{
			Enabled: true, Kind: "text", Title: "First clip", Text: "First clip",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:"+i18n.T(i18n.NoteDetailPrefix)+"old note", 2*time.Second)
	app.Press("text:" + i18n.T(i18n.NoteDetailPrefix) + "old note")
	app.Key("space")
	app.WaitFor("id:history-note", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.MenuEditNote), 2*time.Second)
	app.Press("id:history-note")
	app.WaitFor("id:note-editor-input", 2*time.Second)
	app.Clear("id:note-editor-input")
	app.Type("id:note-editor-input", "updated note")
	app.Press("id:note-save")
	app.WaitFor("text:"+i18n.T(i18n.NoticeNoteSaved)+" >> nth=0", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.NoteDetailPrefix)+"updated note", 2*time.Second)
	history.mu.Lock()
	savedID, savedText := history.savedNoteID, history.savedNote
	history.mu.Unlock()
	if savedID != "one" || savedText != "updated note" {
		t.Fatalf("saved note = (%q, %q), want (one, updated note)", savedID, savedText)
	}
}

func TestPanelNoteEditorShortcutAndFailureNotice(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{
			Enabled: true, Kind: "text", Title: "First clip", Text: "First clip",
		},
		saveNoteErr: errors.New("disk full"),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	app.Key("space")
	app.WaitFor("id:history-note", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.MenuAddNote), 2*time.Second)
	app.Key("mod+m")
	app.WaitFor("id:note-editor-input", 2*time.Second)
	app.Type("id:note-editor-input", "will fail")
	app.Press("id:note-save")
	app.WaitFor("text:"+i18n.T(i18n.NoticeNoteSaveFailed)+" >> nth=0", 2*time.Second)
	app.WaitFor("text:disk full", 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:note-editor-input") })
	if app.Exists("id:note-editor-input") {
		t.Fatal("note editor stayed open after a failed save")
	}
}
