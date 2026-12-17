package desktopui

import (
	"math"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestPanelChromeMatchesMacOSGeometry(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()}},
	}
	app := startPanel(t, Model{History: history, OpenSettings: func() {}})
	app.WaitFor("id:history-clear", 2*time.Second)

	toolbar := []string{
		"history-toolbar-clear",
		"history-toolbar-filter",
		"history-toolbar-settings",
		"history-toolbar-pin",
	}
	var previousEnd float64
	for i, id := range toolbar {
		view := app.WaitFor("id:"+id, 2*time.Second)
		if math.Abs(float64(view.Frame.Size.Width)-panelHeaderIconSize) > 0.5 ||
			math.Abs(float64(view.Frame.Size.Height)-panelHeaderIconSize) > 0.5 {
			t.Fatalf("%s size = %v x %v, want %v square", id, view.Frame.Size.Width, view.Frame.Size.Height, panelHeaderIconSize)
		}
		if i > 0 {
			if gap := float64(view.Frame.Origin.X) - previousEnd; math.Abs(gap-2) > 0.5 {
				t.Fatalf("%s gap from previous toolbar icon = %v, want 2", id, gap)
			}
		}
		previousEnd = float64(view.Frame.Origin.X + view.Frame.Size.Width)
	}
	for _, id := range []string{"history-clear", "history-filter", "history-open-settings", "history-pin-window"} {
		app.WaitFor("id:"+id, 2*time.Second)
	}

	search := app.WaitFor("id:history-search", 2*time.Second)
	if math.Abs(float64(search.Frame.Size.Height)-26) > 0.5 {
		t.Fatalf("search height = %v, want 26", search.Frame.Size.Height)
	}

	footer := app.WaitFor("id:history-footer", 2*time.Second)
	if math.Abs(float64(footer.Frame.Size.Height)-30) > 0.5 {
		t.Fatalf("footer height = %v, want 30", footer.Frame.Size.Height)
	}
	shortcuts := app.WaitFor("id:history-shortcuts", 2*time.Second)
	if math.Abs(float64(shortcuts.Frame.Size.Width)-26) > 0.5 || math.Abs(float64(shortcuts.Frame.Size.Height)-26) > 0.5 {
		t.Fatalf("shortcut button size = %v x %v, want 26 square", shortcuts.Frame.Size.Width, shortcuts.Frame.Size.Height)
	}
}
