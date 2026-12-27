package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestPanelNavigationKeysJumpAndPage(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "One"},
		{ID: "two", Kind: "text", Title: "Two"},
		{ID: "three", Kind: "text", Title: "Three"},
		{ID: "four", Kind: "text", Title: "Four"},
		{ID: "five", Kind: "text", Title: "Five"},
	}}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Five", 2*time.Second)
	app.Focus("id:history-list")

	app.Key("end")
	app.Key("mod+c")
	waitForCopy(t, app, history, "five", nil)

	app.Key("home")
	app.Key("mod+c")
	waitForCopy(t, app, history, "one", nil)

	app.Key("mod+down")
	app.Key("mod+c")
	waitForCopy(t, app, history, "five", nil)

	app.Key("mod+up")
	app.Key("mod+c")
	waitForCopy(t, app, history, "one", nil)

	app.Key("pagedown")
	app.Key("mod+c")
	waitForCopy(t, app, history, "five", nil)

	app.Key("pageup")
	app.Key("mod+c")
	waitForCopy(t, app, history, "one", nil)
}

func TestPanelCopyPlainShortcutMatchesTextKind(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "One"},
		{ID: "two", Kind: "image", Title: "Two"},
	}}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Two", 2*time.Second)
	app.Focus("id:history-list")
	plain, rich := true, false
	app.Key("mod+alt+c")
	waitForCopy(t, app, history, "one", &plain)
	app.Key("down")
	app.Key("mod+alt+c")
	waitForCopy(t, app, history, "two", &rich)
}

func TestPanelPasteShortcutDismissesPreview(t *testing.T) {
	history := &fakeHistory{
		items:   []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{Enabled: true, Kind: "text", Title: "First clip", Text: "Preview body"},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Key("mod+v")
	waitForPaste(t, app, history, "one")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Preview body") })
}

func TestPanelPreviewNavigationKeepsPreviewAndCopyClosesIt(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip"},
		},
		preview: presentation.HistoryPreview{Enabled: true, Kind: "text", Title: "First clip", Text: "Preview body"},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Second clip", 2*time.Second)
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Key("down")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Key("mod+c")
	waitForCopy(t, app, history, "two", nil)
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Preview body") })
}
