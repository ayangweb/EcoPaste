package desktopui

import (
	"math"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestHistoryRowSwatchParsing(t *testing.T) {
	for _, test := range []struct {
		name      string
		item      presentation.HistoryRow
		ok        bool
		gradients int
		checker   bool
	}{
		{"hex", presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "#f7788f"}, true, 0, false},
		{"short hex alpha", presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "#f780"}, true, 0, true},
		{"rgb", presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "rgb(255 128 0)"}, true, 0, false},
		{"hsl", presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "hsl(120deg 100% 25%)"}, true, 0, false},
		{"linear gradient", presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "linear-gradient(90deg, #ff0000, #0000ff)"}, true, 1, false},
		{"radial gradient alpha", presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "radial-gradient(#ff0000, #0000ff80)"}, true, 1, true},
		{"plain value", presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "not a color"}, false, 0, false},
		{"other sub kind", presentation.HistoryRow{Kind: "text", SubKind: "url", Title: "#f7788f"}, false, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			swatch, ok := historyRowSwatchFor(test.item)
			if ok != test.ok {
				t.Fatalf("historyRowSwatchFor(%q) ok = %v, want %v", test.item.Title, ok, test.ok)
			}
			if !ok {
				return
			}
			if len(swatch.gradients) != test.gradients {
				t.Fatalf("gradients = %d, want %d", len(swatch.gradients), test.gradients)
			}
			if got := historyRowSwatchNeedsChecker(swatch); got != test.checker {
				t.Fatalf("needs checker = %v, want %v", got, test.checker)
			}
		})
	}

	swatch, ok := historyRowSwatchFor(presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "#ff0000"})
	if !ok {
		t.Fatal("red swatch failed to parse")
	}
	red, green, blue, alpha := swatch.color.Components()
	if math.Abs(red-1) > 0.001 || green > 0.001 || blue > 0.001 || math.Abs(alpha-1) > 0.001 {
		t.Fatalf("red components = %.3f %.3f %.3f %.3f", red, green, blue, alpha)
	}
}

func TestHistoryRowColorSwatchLayout(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "color", Kind: "text", SubKind: "color", Title: "#f7788f", CreatedAt: time.Now()},
		{ID: "gradient", Kind: "text", SubKind: "color", Title: "linear-gradient(90deg, #ff0000, #0000ff)", CreatedAt: time.Now()},
		{ID: "plain", Kind: "text", Title: "plain text", CreatedAt: time.Now()},
	}}
	app := startPanelWithDisplay(t, history, presentation.PanelDisplay{
		TextMaxLines: 3, ImageMaxHeight: 64, FileMaxCount: 3, NoteDisplay: settings.NoteDisplayHover,
	})
	swatch := app.WaitFor("id:history-color-swatch-color", 2*time.Second)
	if swatch.Frame.Size.Width != historyRowColorSwatchSize || swatch.Frame.Size.Height != historyRowColorSwatchSize {
		t.Fatalf("swatch frame = %+v, want %dx%d", swatch.Frame, historyRowColorSwatchSize, historyRowColorSwatchSize)
	}
	title := app.WaitFor("text:#f7788f", 2*time.Second)
	if gap := title.Frame.Origin.X - (swatch.Frame.Origin.X + swatch.Frame.Size.Width); math.Abs(float64(gap-historyRowColorSwatchGap)) > 1 {
		t.Fatalf("title gap after swatch = %.1f, want %d", gap, historyRowColorSwatchGap)
	}
	gradient := app.WaitFor("id:history-color-swatch-gradient", 2*time.Second)
	if gradient.Frame.Size.Width != historyRowColorSwatchSize || gradient.Frame.Size.Height != historyRowColorSwatchSize {
		t.Fatalf("gradient swatch frame = %+v", gradient.Frame)
	}
	plain := app.WaitFor("text:plain text", 2*time.Second)
	if delta := title.Frame.Origin.X - plain.Frame.Origin.X; delta < historyRowColorSwatchSize+historyRowColorSwatchGap-1 {
		t.Fatalf("color title starts %.1fpt after plain title, want the swatch inset", delta)
	}
}
