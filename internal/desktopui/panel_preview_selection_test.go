package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func previewSelectionHistory() *fakeHistory {
	return &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "Preview clip", CreatedAt: time.Now()},
			{ID: "two", Kind: "text", Title: "Second clip", CreatedAt: time.Now()},
		},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "Preview clip",
			Text:    "Alpha beta gamma",
		},
	}
}

func waitForCopyResult(t *testing.T, history *fakeHistory, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		history.mu.Lock()
		ok := check()
		history.mu.Unlock()
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for preview selection copy")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPanelCopyShortcutCopiesPreviewSelection(t *testing.T) {
	history := previewSelectionHistory()
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Preview clip", 2*time.Second)
	app.Press("text:Preview clip")
	app.Key("space")
	app.WaitFor("id:history-preview-text", 2*time.Second)
	app.SelectTextRange("id:history-preview-text-area", "id:history-preview-text", 0, "id:history-preview-text", 5)
	app.Key("mod+c")
	waitForCopyResult(t, history, func() bool {
		return history.copyTextCall == 1 && history.copiedText == "Alpha"
	})
	history.mu.Lock()
	copyCalls, copiedID := history.copyCalls, history.copiedID
	history.mu.Unlock()
	if copyCalls != 0 || copiedID != "" {
		t.Fatalf("whole-entry copy ran for a preview selection: calls=%d id=%q", copyCalls, copiedID)
	}
	if !app.Exists("id:history-preview") {
		t.Fatal("copying a preview selection closed the preview")
	}
	app.WaitFor("text:"+i18n.T(i18n.NoticeCopied)+" >> nth=0", 2*time.Second)
}

func TestPanelCopyShortcutCopiesWholeItemWithoutSelection(t *testing.T) {
	history := previewSelectionHistory()
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Preview clip", 2*time.Second)
	app.Press("text:Preview clip")
	app.Key("space")
	app.WaitFor("id:history-preview", 2*time.Second)
	app.Key("mod+c")
	waitForCopyResult(t, history, func() bool {
		return history.copyCalls == 1 && history.copiedID == "one"
	})
	history.mu.Lock()
	copyTextCall := history.copyTextCall
	history.mu.Unlock()
	if copyTextCall != 0 {
		t.Fatalf("preview selection copy ran without a selection: %d", copyTextCall)
	}
	app.WaitForGone("id:history-preview", 2*time.Second)
}

func TestPanelCopyShortcutIgnoresSelectionAfterPreviewCloses(t *testing.T) {
	history := previewSelectionHistory()
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Preview clip", 2*time.Second)
	app.Press("text:Preview clip")
	app.Key("space")
	app.WaitFor("id:history-preview-text", 2*time.Second)
	app.SelectTextRange("id:history-preview-text-area", "id:history-preview-text", 0, "id:history-preview-text", 5)
	app.Press("id:history-preview-close")
	app.WaitForGone("id:history-preview", 2*time.Second)
	// Closing the preview returns focus to the search field, where Ctrl+C
	// belongs to the field; return to the list before asserting that the
	// stale preview selection no longer owns the whole-entry copy shortcut.
	app.Focus("id:history-list")
	app.Key("mod+c")
	waitForCopyResult(t, history, func() bool {
		return history.copyCalls == 1 && history.copiedID == "one"
	})
	history.mu.Lock()
	copyTextCall := history.copyTextCall
	history.mu.Unlock()
	if copyTextCall != 0 {
		t.Fatalf("stale preview selection copied after close: %d", copyTextCall)
	}
}

func TestPanelCopyShortcutIgnoresSelectionAfterNavigatingPreview(t *testing.T) {
	history := previewSelectionHistory()
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Preview clip", 2*time.Second)
	app.Press("text:Preview clip")
	app.Key("space")
	app.WaitFor("id:history-preview-text", 2*time.Second)
	app.SelectTextRange("id:history-preview-text-area", "id:history-preview-text", 0, "id:history-preview-text", 5)
	app.Key("down")
	app.Key("mod+c")
	waitForCopyResult(t, history, func() bool {
		return history.copyCalls == 1 && history.copiedID == "two"
	})
	history.mu.Lock()
	copyTextCall := history.copyTextCall
	history.mu.Unlock()
	if copyTextCall != 0 {
		t.Fatalf("selection from the previous preview copied after navigation: %d", copyTextCall)
	}
}

func TestPanelCopyShortcutCopiesRichPreviewSelection(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Rich clip", CreatedAt: time.Now()}},
		preview: presentation.HistoryPreview{
			Enabled:    true,
			Kind:       "text",
			Title:      "Rich clip",
			Text:       "Rich HTML",
			RichFormat: "html",
			RichText:   "<p>Rich <b>HTML</b></p>",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Rich clip", 2*time.Second)
	app.Press("text:Rich clip")
	app.Key("space")
	app.WaitFor("id:history-preview-text", 2*time.Second)
	app.SelectTextRange("id:history-preview-text-area", "id:history-preview-text", 0, "id:history-preview-text", 4)
	app.Key("mod+c")
	waitForCopyResult(t, history, func() bool {
		return history.copyTextCall == 1 && history.copiedText == "Rich"
	})
	if !app.Exists("id:history-preview") {
		t.Fatal("copying a rich preview selection closed the preview")
	}
}

func TestPanelCopyShortcutShowsNoticeWhenSelectionCopyFails(t *testing.T) {
	history := previewSelectionHistory()
	history.copyTextErr = errors.New("writer unavailable")
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Preview clip", 2*time.Second)
	app.Press("text:Preview clip")
	app.Key("space")
	app.WaitFor("id:history-preview-text", 2*time.Second)
	app.SelectTextRange("id:history-preview-text-area", "id:history-preview-text", 0, "id:history-preview-text", 5)
	app.Key("mod+c")
	app.WaitFor("text:"+i18n.T(i18n.NoticeCopyFailed)+" >> nth=0", 2*time.Second)
	if !app.Exists("id:history-preview") {
		t.Fatal("failed selection copy closed the preview")
	}
}
