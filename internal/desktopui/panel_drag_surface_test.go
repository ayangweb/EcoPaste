package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPanelBlankAreasDragWindow(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip"},
			{ID: "two", Kind: "text", Title: "Second clip"},
		},
	}
	var blankDrag func(x, y float64) bool
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		main, _, blank, _, _ := ClipboardPanelWindows(Model{History: history})
		blankDrag = blank
		return main(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(panelCardWidth, panelCardHeight))

	surface := app.WaitFor("id:panel-surface", 2*time.Second)
	if surface.Props.WindowDrag != core.WindowDragOn {
		t.Fatalf("panel surface WindowDrag = %v, want on", surface.Props.WindowDrag)
	}
	first := app.WaitFor("id:history-row-one", 2*time.Second).Bounds()
	second := app.WaitFor("id:history-row-two", 2*time.Second).Bounds()
	list := app.WaitFor("id:history-list", 2*time.Second).Bounds()
	if blankDrag == nil {
		t.Fatal("panel windows returned no blank list drag hit test")
	}

	centerX := float64(first.Origin.X + first.Size.Width/2)
	rowCenterY := float64(first.Origin.Y + first.Size.Height/2)
	if blankDrag(centerX, rowCenterY) {
		t.Fatal("row card center would drag the window")
	}
	gapY := float64(first.Origin.Y+first.Size.Height+second.Origin.Y) / 2
	if !blankDrag(centerX, gapY) {
		t.Fatalf("gap between row cards at y=%v does not drag the window", gapY)
	}
	belowY := float64(second.Origin.Y+second.Size.Height) + 60
	if belowY >= float64(list.Origin.Y+list.Size.Height)-20 {
		t.Fatalf("test layout leaves no room below rows: row bottom %v, list bottom %v", second.Origin.Y+second.Size.Height, list.Origin.Y+list.Size.Height)
	}
	if !blankDrag(centerX, belowY) {
		t.Fatalf("empty area below rows at y=%v does not drag the window", belowY)
	}
	scrollbarX := float64(list.Origin.X+list.Size.Width) - 3
	if blankDrag(scrollbarX, belowY) {
		t.Fatalf("scrollbar strip at x=%v would drag the window instead of scrolling", scrollbarX)
	}
	if blankDrag(centerX, float64(list.Origin.Y)-10) {
		t.Fatal("header area was reported as blank list background")
	}
}

func TestPanelEmptyListBackgroundDragsWindow(t *testing.T) {
	history := &fakeHistory{}
	var blankDrag func(x, y float64) bool
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		main, _, blank, _, _ := ClipboardPanelWindows(Model{History: history})
		blankDrag = blank
		return main(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(panelCardWidth, panelCardHeight))

	list := app.WaitFor("id:history-list", 2*time.Second).Bounds()
	app.WaitFor("id:panel-empty-overlay", 2*time.Second)
	x := float64(list.Origin.X + list.Size.Width/2)
	y := float64(list.Origin.Y + list.Size.Height/2)
	if blankDrag == nil || !blankDrag(x, y) {
		t.Fatalf("empty list center (%v, %v) does not drag the window", x, y)
	}
}
