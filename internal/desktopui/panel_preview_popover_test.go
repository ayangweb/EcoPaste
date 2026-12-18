package desktopui

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

func TestPreviewPopoverAnchorsToSelectedRow(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()},
			{ID: "two", Kind: "text", Title: "Second clip", CreatedAt: time.Now()},
		},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Preview body follows the selection",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	app.Key("space")
	card := app.WaitFor("id:history-preview", 2*time.Second)
	if card.Props.Role != core.RoleDialog {
		t.Fatalf("preview popover role = %v, want dialog", card.Props.Role)
	}
	if card.Props.Label != "First clip" {
		t.Fatalf("preview popover label = %q, want the preview title", card.Props.Label)
	}
	if card.Frame.Size.Width != previewPopoverWidth {
		t.Fatalf("preview popover width = %v, want %v", card.Frame.Size.Width, previewPopoverWidth)
	}

	checkCenteredOn := func(rowID string) {
		t.Helper()
		row := app.WaitFor("id:"+rowID, 2*time.Second)
		card := app.WaitFor("id:history-preview", 2*time.Second)
		rowCenter := row.Bounds().Origin.Y + row.Bounds().Size.Height/2
		cardCenter := card.Bounds().Origin.Y + card.Bounds().Size.Height/2
		if math.Abs(float64(rowCenter-cardCenter)) > 1 {
			t.Fatalf("preview popover center %v, want aligned with %s center %v", cardCenter, rowID, rowCenter)
		}
	}
	checkCenteredOn("history-row-one")
	firstY := card.Bounds().Origin.Y

	app.Key("down")
	app.WaitFor("text:Preview body follows the selection", 2*time.Second)
	if !app.Exists("id:history-preview") {
		t.Fatal("preview closed when moving to the next row")
	}
	checkCenteredOn("history-row-two")
	if secondY := app.Find("id:history-preview").Bounds().Origin.Y; secondY <= firstY {
		t.Fatalf("preview popover stayed at y=%v after selecting the next row", secondY)
	}
}

func TestPreviewPopoverDismissesOnPressOutside(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Preview body",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Press("id:history-shortcuts")
	if app.Exists("id:history-preview") {
		t.Fatal("preview popover stayed open after pressing outside")
	}
}

func TestPreviewPopoverHidesWhenAnchorScrollsOut(t *testing.T) {
	var items []presentation.HistoryItem
	for i := 0; i < 40; i++ {
		items = append(items, presentation.HistoryItem{
			ID:        fmt.Sprintf("clip-%02d", i),
			Kind:      "text",
			Title:     fmt.Sprintf("Clip %02d", i),
			CreatedAt: time.Now(),
		})
	}
	history := &fakeHistory{
		items: items,
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "Clip 00",
			Text:    "Preview body",
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Clip 00", 2*time.Second)
	app.Press("text:Clip 00")
	app.Key("space")
	app.WaitFor("id:history-preview", 2*time.Second)
	app.Scroll("id:history-list", 700)
	app.WaitUntil(2*time.Second, func() bool {
		card := app.Find("id:history-preview")
		return card != nil && card.Style.Opacity == 0 && card.Props.PointerEvents == core.PointerEventsNone
	})
	if card := app.Find("id:history-preview"); card == nil || card.Style.Opacity != 0 || card.Props.PointerEvents != core.PointerEventsNone {
		t.Fatal("preview popover stayed visible after its row scrolled out of view")
	}
	app.Scroll("id:history-list", -900)
	app.WaitUntil(2*time.Second, func() bool {
		card := app.Find("id:history-preview")
		return card != nil && card.Style.Opacity != 0 && card.Props.PointerEvents != core.PointerEventsNone
	})
	if card := app.Find("id:history-preview"); card == nil || card.Style.Opacity == 0 {
		t.Fatal("preview popover did not return when its row came back into view")
	}
}

func TestPreviewPopoverMaxHeightFitsDisplayWorkArea(t *testing.T) {
	cases := []struct {
		name          string
		visibleHeight float64
		want          float64
	}{
		{name: "unknown display keeps macOS cap", visibleHeight: 0, want: previewCardMaxHeight},
		{name: "tall display keeps macOS cap", visibleHeight: 1200, want: previewCardMaxHeight},
		{name: "short work area leaves screen margin", visibleHeight: 500, want: 428},
		{name: "tiny work area keeps image floor", visibleHeight: 200, want: previewImageMinHeight},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := previewPopoverMaxHeightFor(tc.visibleHeight); got != tc.want {
				t.Fatalf("previewPopoverMaxHeightFor(%v) = %v, want %v", tc.visibleHeight, got, tc.want)
			}
		})
	}
}
