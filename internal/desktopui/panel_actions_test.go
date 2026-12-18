package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func startActionPanel(t *testing.T, history *fakeHistory) *nsgotest.App {
	t.Helper()
	return startPanel(t, Model{History: history})
}

func TestPanelRowMenuActionsMatchItemKind(t *testing.T) {
	t.Run("plain text shows copy plain and note", func(t *testing.T) {
		history := &fakeHistory{items: []presentation.HistoryItem{{
			ID: "plain", Kind: "text", Title: "Plain text", CanDelete: true,
		}}}
		app := startActionPanel(t, history)
		app.RightClick("id:history-row-plain")
		app.WaitFor("id:row-menu-copy-plain", 2*time.Second)
		app.WaitFor("text:Enter", 2*time.Second)
		app.WaitFor("text:Ctrl+Alt+C", 2*time.Second)
		app.WaitFor("id:row-menu-note", 2*time.Second)
		app.WaitFor("id:row-menu-delete", 2*time.Second)
		for _, id := range []string{"row-menu-open", "row-menu-reveal", "row-menu-save-image"} {
			if app.Exists("id:" + id) {
				t.Fatalf("plain text menu showed %s", id)
			}
		}
		app.Press("id:row-menu-copy-plain")
		app.WaitUntil(2*time.Second, func() bool {
			history.mu.Lock()
			defer history.mu.Unlock()
			return history.copiedID == "plain" && history.copyPlain
		})
	})

	t.Run("url opens and hides copy plain", func(t *testing.T) {
		history := &fakeHistory{items: []presentation.HistoryItem{{
			ID: "url", Kind: "text", SubKind: "url", Title: "www.example.com",
		}}}
		app := startActionPanel(t, history)
		app.RightClick("id:history-row-url")
		app.WaitFor("id:row-menu-open", 2*time.Second)
		app.WaitFor("id:row-menu-copy-plain", 2*time.Second)
		if app.Exists("id:row-menu-reveal") || app.Exists("id:row-menu-save-image") {
			t.Fatal("url menu showed unrelated actions")
		}
		app.Press("id:row-menu-open")
		app.WaitUntil(2*time.Second, func() bool {
			history.mu.Lock()
			defer history.mu.Unlock()
			return history.openedID == "url"
		})
	})

	t.Run("email sends mail", func(t *testing.T) {
		history := &fakeHistory{items: []presentation.HistoryItem{{
			ID: "mail", Kind: "text", SubKind: "email", Title: "hello@example.com",
		}}}
		app := startActionPanel(t, history)
		app.RightClick("id:history-row-mail")
		app.WaitFor("id:row-menu-open", 2*time.Second)
		app.Press("id:row-menu-open")
		app.WaitUntil(2*time.Second, func() bool {
			history.mu.Lock()
			defer history.mu.Unlock()
			return history.openedID == "mail"
		})
	})

	t.Run("path and files reveal", func(t *testing.T) {
		history := &fakeHistory{items: []presentation.HistoryItem{
			{ID: "path", Kind: "text", SubKind: "path", Title: "/tmp/demo.txt"},
			{ID: "files", Kind: "files", Title: "a.txt", Files: []presentation.HistoryFile{{Name: "a.txt"}}},
		}}
		app := startActionPanel(t, history)
		app.RightClick("id:history-row-path")
		app.WaitFor("id:row-menu-reveal", 2*time.Second)
		app.WaitFor("id:row-menu-copy-plain", 2*time.Second)
		if app.Exists("id:row-menu-open") || app.Exists("id:row-menu-save-image") {
			t.Fatal("path menu showed unrelated actions")
		}
		app.Press("id:row-menu-reveal")
		app.WaitUntil(2*time.Second, func() bool {
			history.mu.Lock()
			defer history.mu.Unlock()
			return history.revealedID == "path"
		})
		app.Settle()
		app.RightClick("id:history-row-files")
		app.WaitFor("id:row-menu-reveal", 2*time.Second)
		app.Press("id:row-menu-reveal")
		app.WaitUntil(2*time.Second, func() bool {
			history.mu.Lock()
			defer history.mu.Unlock()
			return history.revealedID == "files"
		})
	})

	t.Run("image saves and hides delete when protected", func(t *testing.T) {
		history := &fakeHistory{items: []presentation.HistoryItem{{
			ID: "pic", Kind: "image", Title: "100 × 100",
		}}}
		app := startActionPanel(t, history)
		app.RightClick("id:history-row-pic")
		app.WaitFor("id:row-menu-save-image", 2*time.Second)
		if app.Exists("id:row-menu-open") || app.Exists("id:row-menu-reveal") || app.Exists("id:row-menu-delete") {
			t.Fatal("image menu showed unrelated actions")
		}
		app.Press("id:row-menu-save-image")
		app.WaitUntil(2*time.Second, func() bool {
			history.mu.Lock()
			defer history.mu.Unlock()
			return history.savedImageID == "pic"
		})
	})

	t.Run("note menu opens the editor for that row", func(t *testing.T) {
		history := &fakeHistory{items: []presentation.HistoryItem{{
			ID: "one", Kind: "text", Title: "First",
		}}}
		app := startActionPanel(t, history)
		app.RightClick("id:history-row-one")
		app.WaitFor("id:row-menu-note", 2*time.Second)
		app.Press("id:row-menu-note")
		app.WaitFor("id:note-editor", 2*time.Second)
	})
}

func TestPanelOpenShortcutAndFailureNotice(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{{
		ID: "url", Kind: "text", SubKind: "url", Title: "example.com",
	}}}
	app := startActionPanel(t, history)
	app.Key("mod+o")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.openedID == "url"
	})

	history.mu.Lock()
	history.openErr = i18n.Error(i18n.ErrorOpenUnsupported)
	history.openedID = ""
	history.mu.Unlock()
	app.Key("mod+o")
	app.WaitFor("text:"+i18n.T(i18n.ErrorOpenUnsupported)+" >> nth=0", 2*time.Second)

	app.Key("mod+k")
	app.WaitFor("text:"+i18n.T(i18n.PanelShortcutOpen), 2*time.Second)
}

func TestPanelRevealShortcutRoutesFiles(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{{
		ID: "files", Kind: "files", Title: "a.txt",
		Files: []presentation.HistoryFile{{Name: "a.txt"}},
	}}}
	app := startActionPanel(t, history)
	app.Key("mod+o")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.revealedID == "files"
	})
}
