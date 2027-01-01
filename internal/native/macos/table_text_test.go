//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestHistoryRowTextUsesNoteUntilHover(t *testing.T) {
	row := presentation.HistoryRow{Title: "original", Detail: "Safari · 刚刚", Note: "note"}
	display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}

	title, _, detail := historyRowText(row, display, false)
	if title != "备注：note" || detail != "Safari · 刚刚" {
		t.Errorf("default title = %q, detail = %q", title, detail)
	}
	title, _, detail = historyRowText(row, display, true)
	if title != "original" || detail != "Safari · 刚刚" {
		t.Errorf("hovered title = %q, detail = %q", title, detail)
	}
}

func TestHistoryRowTextKeepsNoteWhenHoverDisabled(t *testing.T) {
	row := presentation.HistoryRow{Title: "original", Detail: "Safari · 刚刚", Note: "note"}
	title, _, detail := historyRowText(row, presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayOnly}, true)
	if title != "备注：note" || detail != "Safari · 刚刚" {
		t.Errorf("title = %q, detail = %q", title, detail)
	}
}
