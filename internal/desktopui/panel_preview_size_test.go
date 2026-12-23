package desktopui

import (
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestPreviewCardSizesToContentLikeMacOSPopover(t *testing.T) {
	t.Run("short text stays compact instead of covering the list", func(t *testing.T) {
		history := &fakeHistory{
			items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Short clip", CreatedAt: time.Now()}},
			preview: presentation.HistoryPreview{
				Enabled: true,
				Kind:    "text",
				Title:   "Short clip",
				Text:    "brew install --cask mole-app",
			},
		}
		app := startPanel(t, Model{History: history})
		app.WaitFor("text:Short clip", 2*time.Second)
		app.Press("text:Short clip")
		app.Key("space")
		app.WaitFor("id:history-preview-text", 2*time.Second)
		app.WaitUntil(2*time.Second, func() bool {
			height := app.Find("id:history-preview").Frame.Size.Height
			return height >= previewCardMinHeight && height <= 240
		})
		card := app.Find("id:history-preview")
		if card.Frame.Size.Height < previewCardMinHeight {
			t.Fatalf("short preview height = %v, want at least %v", card.Frame.Size.Height, previewCardMinHeight)
		}
		if card.Frame.Size.Height > 240 {
			t.Fatalf("short preview height = %v, want content-sized card under 240pt", card.Frame.Size.Height)
		}
	})

	t.Run("long text stops at the popover height cap", func(t *testing.T) {
		history := &fakeHistory{
			items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "Long clip", CreatedAt: time.Now()}},
			preview: presentation.HistoryPreview{
				Enabled: true,
				Kind:    "text",
				Title:   "Long clip",
				Text:    strings.Repeat("long clipboard preview line\n", 80),
			},
		}
		app := startPanel(t, Model{History: history})
		app.WaitFor("text:Long clip", 2*time.Second)
		app.Press("text:Long clip")
		app.Key("space")
		app.WaitFor("id:history-preview-text", 2*time.Second)
		app.WaitUntil(2*time.Second, func() bool {
			height := app.Find("id:history-preview").Frame.Size.Height
			return height >= previewCardMaxHeight-1 && height <= previewCardMaxHeight+0.5
		})
		card := app.Find("id:history-preview")
		if card.Frame.Size.Height > previewCardMaxHeight+0.5 {
			t.Fatalf("long preview height = %v, want capped at %v", card.Frame.Size.Height, previewCardMaxHeight)
		}
		if card.Frame.Size.Height < previewCardMaxHeight-1 {
			t.Fatalf("long preview height = %v, want the %v cap", card.Frame.Size.Height, previewCardMaxHeight)
		}
	})
}
