package desktopui

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func startRowRevealTest(t *testing.T, item presentation.HistoryItem, os core.OS, reduced bool) *nsgotest.App {
	t.Helper()
	item.ID = "one"
	history := &fakeHistory{
		items: []presentation.HistoryItem{item, {ID: "two", Kind: "text", Title: "Following card"}},
		panelOptions: presentation.HistoryPanelOptions{Display: presentation.PanelDisplay{
			TextMaxLines: 3, ImageMaxHeight: 96, FileMaxCount: 3, NoteDisplay: settings.NoteDisplayHover,
		}},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Size(420, 612), nsgotest.ManualFrames(), nsgotest.Environment(core.Environment{
		OS: os, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, ReduceMotion: reduced,
	}))
	app.WaitFor("id:history-row-reveal-one", time.Second)
	app.Advance(panelFadeDuration)
	return app
}

func TestPanelHoverRevealCoordinatesContentAndHeight(t *testing.T) {
	image := writePanelImage(t)
	cases := []struct {
		name string
		item presentation.HistoryItem
	}{
		{"long text", presentation.HistoryItem{Kind: "text", Note: "Short note", Title: "Original headline\n" + strings.Repeat("A long original line to wrap ", 30)}},
		{"wide image", presentation.HistoryItem{Kind: "image", Note: "Short note", ImagePath: image, ImageWidth: 4096, ImageHeight: 1024}},
		{"tall image", presentation.HistoryItem{Kind: "image", Note: "Short note", ImagePath: image, ImageWidth: 80, ImageHeight: 2048}},
		{"files", presentation.HistoryItem{Kind: "files", Note: "Short note", Files: []presentation.HistoryFile{{Name: strings.Repeat("long-file-name", 30)}, {Name: "second.txt"}, {Name: "third.txt"}}}},
		{"long note", presentation.HistoryItem{Kind: "text", Note: strings.Repeat("A long wrapping note ", 30), Title: "Short original"}},
	}
	for _, os := range []core.OS{core.OSWindows, core.OSLinux} {
		var shortNoteHeight float64
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%s/%s", os, tc.name), func(t *testing.T) {
				app := startRowRevealTest(t, tc.item, os, false)
				row := app.Find("id:history-row-one")
				width, noteHeight := row.ShownFrame.Size.Width, row.ShownFrame.Size.Height
				if tc.name != "long note" {
					if shortNoteHeight != 0 && float64(noteHeight) != shortNoteHeight {
						t.Fatalf("hidden original changed a short note's height: %v -> %v", shortNoteHeight, noteHeight)
					}
					shortNoteHeight = float64(noteHeight)
				}
				contentWidth := app.Find("id:history-row-reveal-one").ShownFrame.Size.Width
				followingY := shownRowY(app.Find("id:history-row-two"))
				app.Hover("id:history-row-one")
				originalHeight := app.Find("id:history-row-one").Frame.Size.Height
				if originalHeight == noteHeight {
					t.Fatalf("note and original did not measure independently: both %vpt", noteHeight)
				}
				if got := app.Find("id:history-row-one").ShownFrame.Size.Height; math.Abs(float64(got-noteHeight)) > 0.1 {
					t.Fatalf("height jumped at fade start: %v -> %v", noteHeight, got)
				}
				app.Advance(historyRowRevealDuration / 2)
				mid := app.Find("id:history-row-one").ShownFrame.Size.Height
				if mid <= min(noteHeight, originalHeight) || mid >= max(noteHeight, originalHeight) {
					t.Fatalf("height did not interpolate: %v -> %v -> %v", noteHeight, mid, originalHeight)
				}
				noteAlpha := app.Animated("id:history-row-reveal-note-one").Opacity
				originalAlpha := app.Animated("id:history-row-reveal-original-one").Opacity
				if noteAlpha <= 0 || noteAlpha >= 1 || originalAlpha <= 0 || originalAlpha >= 1 || math.Abs(float64(noteAlpha+originalAlpha-1)) > 0.001 {
					t.Fatalf("content did not crossfade: note=%v original=%v", noteAlpha, originalAlpha)
				}
				progress := (mid - noteHeight) / (originalHeight - noteHeight)
				if math.Abs(float64(progress)-float64(originalAlpha)) > 0.02 {
					t.Fatalf("height and content diverged: height=%v fade=%v", progress, originalAlpha)
				}
				following := app.Find("id:history-row-two")
				followingProgress := (shownRowY(following) - followingY) / (absoluteOriginY(following) - followingY)
				if math.Abs(followingProgress-float64(originalAlpha)) > 0.02 {
					t.Fatalf("following card did not follow the animated row height: progress=%v fade=%v", followingProgress, originalAlpha)
				}
				for _, selector := range []string{"id:history-row-reveal-note-one", "id:history-row-reveal-original-one"} {
					if got := app.Find(selector).ShownFrame.Size.Width; got != contentWidth {
						t.Fatalf("%s width changed from %v to %v", selector, contentWidth, got)
					}
				}
				app.Advance(historyRowRevealDuration / 2)
				if app.Exists("id:history-row-reveal-note-one") {
					t.Fatal("outgoing note stayed visible after the fade")
				}
				row = app.Find("id:history-row-one")
				if row.ShownFrame.Size.Width != width || row.ShownFrame.Size.Height != originalHeight {
					t.Fatalf("original row did not settle at fixed width and its own height: %+v", row.ShownFrame)
				}
				app.Hover("id:history-search")
				app.Advance(historyRowRevealDuration)
				if row = app.Find("id:history-row-one"); row.ShownFrame.Size.Width != width || row.ShownFrame.Size.Height != noteHeight {
					t.Fatalf("note did not restore its independent height: %+v", row.ShownFrame)
				}
			})
		}
	}
}

func TestPanelHoverRevealReversesFromDisplayedState(t *testing.T) {
	app := startRowRevealTest(t, presentation.HistoryItem{Kind: "text", Note: "Short note", Title: "Headline\n" + strings.Repeat("Original words ", 60)}, core.OSWindows, false)
	noteHeight := app.Find("id:history-row-one").ShownFrame.Size.Height
	app.Hover("id:history-row-one")
	app.Advance(historyRowRevealDuration / 3)
	height := app.Find("id:history-row-one").ShownFrame.Size.Height
	alpha := app.Animated("id:history-row-reveal-original-one").Opacity
	app.Hover("id:history-search")
	if got := app.Find("id:history-row-one").ShownFrame.Size.Height; math.Abs(float64(got-height)) > 0.1 {
		t.Fatalf("height snapped on reversal: %v -> %v", height, got)
	}
	if got := app.Animated("id:history-row-reveal-original-one").Opacity; math.Abs(float64(got-alpha)) > 0.001 {
		t.Fatalf("content snapped on reversal: %v -> %v", alpha, got)
	}
	app.Advance(historyRowRevealDuration / 2)
	if got := app.Find("id:history-row-one").ShownFrame.Size.Height; got <= noteHeight || got >= height {
		t.Fatalf("reverse height did not continue smoothly: %v -> %v -> %v", height, got, noteHeight)
	}
	app.Advance(historyRowRevealDuration / 2)
	app.WaitFor("text:"+i18n.T(i18n.NoteDetailPrefix)+"Short note", time.Second)
	if app.Exists("id:history-row-reveal-original-one") || app.Find("id:history-row-one").ShownFrame.Size.Height != noteHeight {
		t.Fatal("cancelled forward fade changed the completed reverse state")
	}
}

func TestPanelHoverRevealHonorsReducedMotion(t *testing.T) {
	for _, runtimeChange := range []bool{false, true} {
		t.Run(fmt.Sprint(runtimeChange), func(t *testing.T) {
			app := startRowRevealTest(t, presentation.HistoryItem{Kind: "text", Note: "Short note", Title: "Headline\n" + strings.Repeat("Original words ", 60)}, core.OSLinux, !runtimeChange)
			app.Hover("id:history-row-one")
			if runtimeChange {
				app.Advance(historyRowRevealDuration / 3)
				app.SetEnvironment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, ReduceMotion: true})
				if app.Animated("id:history-row-reveal-original-one").Opacity != 1 || app.Exists("id:history-row-reveal-note-one") {
					t.Fatal("runtime reduced motion did not finish the crossfade")
				}
				app.Hover("id:history-search")
				row := app.Find("id:history-row-one")
				if row.ShownFrame != row.Frame || app.Exists("id:history-row-reveal-original-one") {
					t.Fatal("a reveal after enabling reduced motion did not snap immediately")
				}
				return
			}
			row := app.Find("id:history-row-one")
			if row.ShownFrame != row.Frame || app.Animated("id:history-row-reveal-original-one").Opacity != 1 || app.Exists("id:history-row-reveal-note-one") {
				t.Fatalf("reduced motion did not settle content and height immediately: shown=%+v final=%+v alpha=%v note=%v", row.ShownFrame, row.Frame, app.Animated("id:history-row-reveal-original-one").Opacity, app.Exists("id:history-row-reveal-note-one"))
			}
		})
	}
}

func shownRowY(view *nsgotest.View) float64 {
	var y float64
	for v := view; v != nil; v = v.Parent {
		y += float64(v.ShownFrame.Origin.Y - v.Offset.Y)
	}
	return y
}
