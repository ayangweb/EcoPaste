package desktopui

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func collectionScrollFixture(t *testing.T, count int) (*nsgotest.App, *panelState) {
	t.Helper()
	var state *panelState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = newPanelState(cx, Model{})
		groups := make([]presentation.GroupOption, count)
		for i := range groups {
			groups[i] = presentation.GroupOption{ID: fmt.Sprintf("g%d", i), Name: fmt.Sprintf("Group %d", i)}
		}
		state.groups.Set(groups)
		return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pt(42)}, Children: []core.Node{panelCapsules(cx, state)}}
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 42))
	app.WaitFor("id:collection-scroll", time.Second)
	return app, state
}

func assertCollectionVisible(t *testing.T, app *nsgotest.App, id string) {
	t.Helper()
	app.WaitUntil(time.Second, func() bool {
		rail := app.Find("id:collection-scroll").Bounds()
		button := app.Find("id:" + id).Bounds()
		return button.Origin.X >= rail.Origin.X-0.5 && button.Origin.X+button.Size.Width <= rail.Origin.X+rail.Size.Width+0.5
	})
}

func TestCollectionRailKeepsEveryCapsuleAtNormalWidth(t *testing.T) {
	app, _ := collectionScrollFixture(t, 12)
	widths := make(map[string]core.Points)
	for i := range 12 {
		id := fmt.Sprintf("capsule-group-g%d", i)
		button := app.WaitFor("id:"+id, time.Second)
		if button.Style.Hidden || button.Frame.Size.Width < 80 {
			t.Fatalf("%s hidden or compressed: %+v", id, button.Frame)
		}
		widths[id] = button.Frame.Size.Width
	}
	if app.Exists("id:group-overflow") {
		t.Fatal("horizontal rail still provides an overflow menu")
	}
	add := app.Find("id:group-add").Bounds()
	app.Scroll("id:collection-scroll", 10000)
	assertCollectionVisible(t, app, "capsule-group-g11")
	if got := app.Find("id:group-add").Bounds(); got != add {
		t.Fatalf("add button moved with scroll: %+v -> %+v", add, got)
	}
	for id, width := range widths {
		if got := app.Find("id:" + id).Frame.Size.Width; got != width {
			t.Fatalf("%s width changed after scrolling: %v -> %v", id, width, got)
		}
	}
	app.Resize(800, 42)
	for id, width := range widths {
		if got := app.Find("id:" + id).Frame.Size.Width; got != width {
			t.Fatalf("%s width changed with available room: %v -> %v", id, width, got)
		}
	}
}

func TestCollectionRailRevealsSelectionAndPreservesManualScrolling(t *testing.T) {
	app, state := collectionScrollFixture(t, 12)
	app.Post(func() { state.setCollection("g11", false) })
	assertCollectionVisible(t, app, "capsule-group-g11")
	if app.Find("id:collection-scroll").Offset.X == 0 {
		t.Fatal("selecting the last group did not scroll")
	}
	app.Scroll("id:collection-scroll", -10000)
	assertCollectionVisible(t, app, "capsule-all")
	app.Post(func() {
		state.groups.Set(append([]presentation.GroupOption(nil), state.groups.Get()...))
	})
	app.WaitUntil(time.Second, func() bool { return app.Find("id:collection-scroll").Offset.X == 0 })
	if app.Find("id:capsule-group-g11").Props.Selected != true {
		t.Fatal("manual scrolling changed the active collection")
	}
	app.Resize(300, 42)
	if got := app.Find("id:collection-scroll").Offset.X; got != 0 {
		t.Fatalf("resize pulled manual scrolling back to selection: %v", got)
	}
	app.Post(func() {
		groups := append([]presentation.GroupOption(nil), state.groups.Get()...)
		groups[11].Name = "Long renamed collection"
		state.groups.Set(groups)
	})
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:capsule-group-g11").Props.Label == "Long renamed collection"
	})
	if got := app.Find("id:collection-scroll").Offset.X; got != 0 {
		t.Fatalf("rename pulled manual scrolling back to selection: %v", got)
	}
	app.Post(func() { state.setCollection("", true) })
	assertCollectionVisible(t, app, "capsule-favorite")
	app.Post(func() { state.setCollection("g9", false) })
	assertCollectionVisible(t, app, "capsule-group-g9")
	app.Resize(260, 42)
	assertCollectionVisible(t, app, "capsule-group-g9")
	app.Post(func() { state.setCollection("", false) })
	assertCollectionVisible(t, app, "capsule-all")
}

func TestCollectionRailRevealsRenamedAndMovedSelection(t *testing.T) {
	app, state := collectionScrollFixture(t, 12)
	app.Post(func() { state.setCollection("g11", false) })
	assertCollectionVisible(t, app, "capsule-group-g11")
	app.Post(func() {
		groups := append([]presentation.GroupOption(nil), state.groups.Get()...)
		groups[11].Name = "Renamed collection with a longer label"
		state.groups.Set(groups)
	})
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:capsule-group-g11").Props.Label == "Renamed collection with a longer label"
	})
	assertCollectionVisible(t, app, "capsule-group-g11")
	app.Post(func() { state.groups.Set(state.groups.Get()[10:]) })
	assertCollectionVisible(t, app, "capsule-group-g11")
	if got := app.Find("id:collection-scroll"); got.Offset.X < 0 || got.Offset.X > got.Content.Width-got.Frame.Size.Width+0.5 {
		t.Fatalf("group removal left an invalid scroll offset: %v", got.Offset.X)
	}
}

func TestCollectionRailHorizontalWheelKeepsAddAndSelection(t *testing.T) {
	app, _ := collectionScrollFixture(t, 12)
	add := app.Find("id:group-add").Bounds()
	app.Wheel("id:collection-scroll", core.Point{X: -100}, core.Modifiers{})
	if x := app.Find("id:collection-scroll").Offset.X; math.Abs(float64(x)-100) > 0.5 {
		t.Fatalf("horizontal wheel offset = %v, want 100", x)
	}
	app.TouchpadScroll("id:collection-scroll", core.Point{}, core.Point{X: -30}, core.Point{X: -40})
	if x := app.Find("id:collection-scroll").Offset.X; math.Abs(float64(x)-170) > 0.5 {
		t.Fatalf("touchpad offset = %v, want 170", x)
	}
	if app.Find("id:group-add").Bounds() != add || !app.Find("id:capsule-all").Props.Selected {
		t.Fatal("scrolling moved add or changed the active collection")
	}
}

func TestCollectionRailReachesGroupsBeyondEachEagerRows(t *testing.T) {
	app, state := collectionScrollFixture(t, 64)
	app.WaitFor("id:capsule-group-g63", time.Second)
	app.Post(func() { state.setCollection("g63", false) })
	assertCollectionVisible(t, app, "capsule-group-g63")
}
