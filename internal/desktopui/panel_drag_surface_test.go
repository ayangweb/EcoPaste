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

// The native blank-area drag intercepts presses before NSGo sees them, so a
// dialog or popup drawn over the history list must stop it from swallowing
// their presses: otherwise buttons inside the dialog never receive the click.
func TestPanelBlankDragYieldsToDialogsOverList(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "First clip", CanDelete: true, DeleteConfirm: true},
			{ID: "two", Kind: "text", Title: "Second clip", CanDelete: true, DeleteConfirm: true},
		},
	}
	var blankDrag func(x, y float64) bool
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		main, _, blank, _, _ := ClipboardPanelWindows(Model{History: history})
		blankDrag = blank
		return main(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(panelCardWidth, panelCardHeight))
	app.WaitFor("text:First clip", 2*time.Second)
	list := app.WaitFor("id:history-list", 2*time.Second).Bounds()
	second := app.WaitFor("id:history-row-two", 2*time.Second).Bounds()

	blankOverList := func(what string, b core.Bounds) {
		t.Helper()
		x := float64(b.Origin.X + b.Size.Width/2)
		y := float64(b.Origin.Y + b.Size.Height/2)
		left, top := float64(list.Origin.X), float64(list.Origin.Y)
		right, bottom := left+float64(list.Size.Width), top+float64(list.Size.Height)
		if x < left || x >= right || y <= float64(second.Origin.Y+second.Size.Height) || y >= bottom {
			t.Fatalf("%s center (%v, %v) is not over blank list background (list %v, second row bottom %v)", what, x, y, list, second.Origin.Y+second.Size.Height)
		}
		if blankDrag(x, y) {
			t.Fatalf("%s at (%v, %v) would start a window drag instead of reaching the dialog", what, x, y)
		}
	}

	app.Press("id:history-clear")
	app.WaitFor("id:clear-confirm", 2*time.Second)
	blankOverList("clear dialog cancel button", app.WaitFor("id:clear-cancel", 2*time.Second).Bounds())
	app.Press("id:clear-cancel")
	app.WaitForGone("id:clear-confirm", 2*time.Second)

	app.Focus("id:history-row-one")
	app.Key("mod+m")
	app.WaitFor("id:note-editor-input", 2*time.Second)
	blankOverList("note editor save button", app.WaitFor("id:note-save", 2*time.Second).Bounds())
	app.Press("id:note-cancel")
	app.WaitForGone("id:note-editor-input", 2*time.Second)

	// Without anything on top, the same background still drags the window.
	x := float64(list.Origin.X + list.Size.Width/2)
	y := float64(second.Origin.Y+second.Size.Height) + 60
	if !blankDrag(x, y) {
		t.Fatalf("blank list background at (%v, %v) no longer drags the window", x, y)
	}
}

// Popups hoisted over the list area (menus, the group prompt, the shortcut
// cheat sheet and dialogs covering the empty state) must keep their presses
// too, even when the list holds no rows.
func TestPanelBlankDragYieldsToPopupsOverEmptyList(t *testing.T) {
	history := &fakeHistory{}
	var blankDrag func(x, y float64) bool
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		main, _, blank, _, _ := ClipboardPanelWindows(Model{History: history})
		blankDrag = blank
		return main(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(panelCardWidth, panelCardHeight))
	app.WaitFor("id:panel-empty-overlay", 2*time.Second)
	list := app.WaitFor("id:history-list", 2*time.Second).Bounds()

	overBlankList := func(what string, b core.Bounds) {
		t.Helper()
		x := float64(b.Origin.X + b.Size.Width/2)
		y := float64(b.Origin.Y + b.Size.Height/2)
		left, top := float64(list.Origin.X), float64(list.Origin.Y)
		right, bottom := left+float64(list.Size.Width)-historyListScrollbarInset, top+float64(list.Size.Height)
		if x < left || x >= right || y < top || y >= bottom {
			t.Fatalf("%s center (%v, %v) is not over the empty list area (list %v)", what, x, y, list)
		}
		if blankDrag(x, y) {
			t.Fatalf("%s at (%v, %v) would start a window drag instead of reaching the popup", what, x, y)
		}
	}

	app.Press("id:history-clear")
	app.WaitFor("id:clear-confirm", 2*time.Second)
	overBlankList("clear dialog cancel button over the empty state", app.WaitFor("id:clear-cancel", 2*time.Second).Bounds())
	app.Press("id:clear-cancel")
	app.WaitForGone("id:clear-confirm", 2*time.Second)

	app.Press("id:history-filter")
	app.WaitFor("id:filter-text", 2*time.Second)
	overBlankList("filter menu item", app.WaitFor("id:filter-text", 2*time.Second).Bounds())
	app.Key("escape")
	app.WaitForGone("id:filter-text", 2*time.Second)

	app.Key("mod+n")
	app.WaitFor("id:group-name-input", 2*time.Second)
	overBlankList("group prompt field", app.WaitFor("id:group-name-input", 2*time.Second).Bounds())
	app.Key("escape")
	app.WaitForGone("id:group-name-input", 2*time.Second)

	app.Key("mod+k")
	app.WaitFor("text:Ctrl+1–0", 2*time.Second)
	overBlankList("shortcut cheat sheet row", app.WaitFor("text:Ctrl+1–0", 2*time.Second).Bounds())
	app.Key("escape")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Ctrl+1–0") })

	if !blankDrag(float64(list.Origin.X)+100, float64(list.Origin.Y)+200) {
		t.Fatal("empty list background no longer drags the window after the popups closed")
	}
}
