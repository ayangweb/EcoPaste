package desktopui

import (
	"errors"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func openSelectedPreview(t *testing.T, app *nsgotest.App, end int) {
	t.Helper()
	app.Focus("id:history-list")
	app.Key("space")
	app.WaitFor("id:history-preview-text", time.Second)
	app.SelectTextRange("id:history-preview-text-area", "id:history-preview-text", 0, "id:history-preview-text", end)
}

func TestPanelPreviewPlainCopyKeepsExactSelection(t *testing.T) {
	for _, fail := range []bool{false, true} {
		name := "success"
		if fail {
			name = "failure"
		}
		t.Run(name, func(t *testing.T) {
			history := previewSelectionHistory()
			want := " \t😀\n "
			history.preview.Text = want
			if fail {
				history.copyTextErr = errors.New("writer unavailable")
			}
			app := startPanel(t, Model{History: history})
			openSelectedPreview(t, app, len(utf16.Encode([]rune(want))))
			app.Key("mod+alt+c")
			waitHistory(t, app, history, func(h *fakeHistory) bool {
				return h.copyTextCall == 1 && h.copiedText == want
			})
			if fail {
				app.WaitFor("text:"+i18n.T(i18n.NoticeCopyFailed)+" >> nth=0", time.Second)
			}
			requireNoHistoryCalls(t, app, history, "preview fragment copy")
			history.mu.Lock()
			calls := history.copyCalls
			history.mu.Unlock()
			if calls != 0 || !app.Exists("id:history-preview") {
				t.Fatal("fragment copy fell back to the whole entry or closed the preview")
			}
		})
	}
}

func TestPanelPreviewStandardCopySurvivesDisabledOrReboundAction(t *testing.T) {
	for _, key := range []string{"", "Control+Shift+J"} {
		name := key
		if name == "" {
			name = "disabled"
		}
		t.Run(name, func(t *testing.T) {
			history := previewSelectionHistory()
			history.updates = make(chan struct{}, 1)
			app := startPanel(t, Model{History: history})
			updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
				s.Window.Copy = settings.ShortcutBinding{Enabled: key != "", Keys: key}
			})
			openSelectedPreview(t, app, 5)
			app.Key("mod+c")
			waitHistory(t, app, history, func(h *fakeHistory) bool { return h.copyTextCall == 1 && h.copiedText == "Alpha" })
			if key != "" {
				app.Key("mod+shift+j")
				waitHistory(t, app, history, func(h *fakeHistory) bool { return h.copyTextCall == 2 && h.copiedText == "Alpha" })
			}
			history.mu.Lock()
			calls := history.copyCalls
			history.mu.Unlock()
			if calls != 0 {
				t.Fatal("selected copy reached the whole entry")
			}
		})
	}
}

func TestPanelPreviewSelectionKeysBeatCustomCopy(t *testing.T) {
	for _, key := range []string{"Control+A", "Shift+Right"} {
		t.Run(key, func(t *testing.T) {
			history := previewSelectionHistory()
			history.updates = make(chan struct{}, 1)
			app := startPanel(t, Model{History: history})
			updatePanelShortcuts(t, app, history, func(s *settings.Shortcuts) {
				s.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: key}
			})
			openSelectedPreview(t, app, 5)
			if key == "Control+A" {
				app.Key("mod+a")
			} else {
				app.Key("shift+right")
			}
			assertNoPanelActions(t, app, history)
			app.Key("mod+c")
			waitHistory(t, app, history, func(h *fakeHistory) bool { return h.copyTextCall == 1 })
			if key == "Control+A" {
				history.mu.Lock()
				got := history.copiedText
				history.mu.Unlock()
				if got != history.preview.Text {
					t.Fatalf("native Select All copied %q", got)
				}
			}
		})
	}
}

func TestPanelPreviewSelectionDoesNotFollowFocus(t *testing.T) {
	history := previewSelectionHistory()
	app := startPanel(t, Model{History: history})
	openSelectedPreview(t, app, 5)
	app.Focus("id:history-search")
	app.Key("mod+c")
	assertNoPanelActions(t, app, history)
	if !app.Exists("id:history-preview") {
		t.Fatal("focusing search unexpectedly closed the preview")
	}
	app.Focus("id:history-list")
	app.Key("mod+c")
	waitForCopy(t, app, history, "one", nil)
	history.mu.Lock()
	calls := history.copyTextCall
	history.mu.Unlock()
	if calls != 0 {
		t.Fatal("stale preview fragment followed focus to the list")
	}
}
