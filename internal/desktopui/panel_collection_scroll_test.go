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
	app.Post(func() { state.setCollection("g61", false) })
	assertCollectionVisible(t, app, "capsule-group-g61")
	assertCollectionVisible(t, app, "capsule-group-g60")
	assertCollectionVisible(t, app, "capsule-group-g62")
	app.Post(func() { state.setCollection("g63", false) })
	assertCollectionVisible(t, app, "capsule-group-g63")
}

func assertCollectionOffset(t *testing.T, app *nsgotest.App, want float64) {
	t.Helper()
	app.WaitUntil(time.Second, func() bool {
		return math.Abs(float64(app.Find("id:collection-scroll").Offset.X)-want) <= 0.5
	})
}

func TestCollectionRailRevealsNeighborsInBothDirectionsWithMinimumMovement(t *testing.T) {
	app, state := collectionScrollFixture(t, 12)
	rail := app.Find("id:collection-scroll").Bounds()
	last := app.Find("id:capsule-group-g5").Bounds()
	want := float64(last.Origin.X + last.Size.Width - rail.Origin.X - rail.Size.Width)
	app.Post(func() { state.setCollection("g4", false) })
	for _, id := range []string{"g3", "g4", "g5"} {
		assertCollectionVisible(t, app, "capsule-group-"+id)
	}
	assertCollectionOffset(t, app, want)

	// Moving backward also reveals the preceding neighbor and only scrolls
	// as far as needed to reach that neighbor's left edge.
	previous := app.Find("id:capsule-group-g2").Bounds()
	want += math.Min(0, float64(previous.Origin.X-rail.Origin.X))
	app.Post(func() { state.setCollection("g3", false) })
	assertCollectionVisible(t, app, "capsule-group-g3")
	assertCollectionVisible(t, app, "capsule-group-g2")
	assertCollectionVisible(t, app, "capsule-group-g4")
	assertCollectionOffset(t, app, want)

	// When the whole target already fits, changing collection keeps the offset.
	app.Resize(900, 42)
	app.Scroll("id:collection-scroll", -10000)
	app.Post(func() { state.setCollection("g1", false) })
	assertCollectionVisible(t, app, "capsule-group-g0")
	assertCollectionVisible(t, app, "capsule-group-g2")
	assertCollectionOffset(t, app, 0)
}

func TestCollectionRailTrimsContextBeforeClippingSelection(t *testing.T) {
	app, state := collectionScrollFixture(t, 12)
	app.Post(func() {
		groups := append([]presentation.GroupOption(nil), state.groups.Get()...)
		groups[5].Name = "A very long following collection name"
		state.groups.Set(groups)
	})
	app.Resize(260, 42)
	app.Post(func() { state.setCollection("g4", false) })
	assertCollectionVisible(t, app, "capsule-group-g4")
	app.WaitUntil(time.Second, func() bool {
		rail := app.Find("id:collection-scroll").Bounds()
		selected := app.Find("id:capsule-group-g4").Bounds()
		next := app.Find("id:capsule-group-g5").Bounds()
		right := rail.Origin.X + rail.Size.Width
		previous := app.Find("id:capsule-group-g3").Bounds()
		return selected.Origin.X > rail.Origin.X && previous.Origin.X < rail.Origin.X &&
			previous.Origin.X+previous.Size.Width > rail.Origin.X &&
			next.Origin.X < right && next.Origin.X+next.Size.Width > right
	})

	// A capsule wider than the viewport has no room for extra context.
	app.Resize(140, 42)
	app.Post(func() { state.setCollection("g5", false) })
	app.WaitUntil(time.Second, func() bool {
		rail := app.Find("id:collection-scroll").Bounds()
		selected := app.Find("id:capsule-group-g5").Bounds()
		return selected.Size.Width > rail.Size.Width && math.Abs(float64(selected.Origin.X-rail.Origin.X)) <= 0.5
	})
}

func TestCollectionRailContextUsesFreshNeighborLayout(t *testing.T) {
	app, state := collectionScrollFixture(t, 12)
	app.Post(func() {
		state.setCollection("g4", false)
		groups := append([]presentation.GroupOption(nil), state.groups.Get()...)
		groups[3].Name = "A much longer preceding collection"
		groups[5].Name = "A much longer following collection"
		state.groups.Set(groups)
	})
	assertCollectionVisible(t, app, "capsule-group-g4")
	app.WaitUntil(time.Second, func() bool {
		rail := app.Find("id:collection-scroll").Bounds()
		previous := app.Find("id:capsule-group-g3").Bounds()
		next := app.Find("id:capsule-group-g5").Bounds()
		right := rail.Origin.X + rail.Size.Width
		return previous.Origin.X < rail.Origin.X && previous.Origin.X+previous.Size.Width > rail.Origin.X &&
			next.Origin.X < right && next.Origin.X+next.Size.Width > right
	})
}

func TestCollectionRailNeighborContextClampsAtLastGroup(t *testing.T) {
	app, state := collectionScrollFixture(t, 12)
	app.Post(func() { state.setCollection("g10", false) })
	assertCollectionVisible(t, app, "capsule-group-g10")
	assertCollectionVisible(t, app, "capsule-group-g11")
	rail := app.Find("id:collection-scroll")
	want := float64(rail.Content.Width - rail.Frame.Size.Width)
	assertCollectionOffset(t, app, want)
	app.Post(func() { state.setCollection("g11", false) })
	assertCollectionVisible(t, app, "capsule-group-g11")
	assertCollectionOffset(t, app, want)
}

func TestCollectionRailNeighborContextClampsAtFirstCollection(t *testing.T) {
	app, state := collectionScrollFixture(t, 12)
	app.Post(func() { state.setCollection("g11", false) })
	assertCollectionVisible(t, app, "capsule-group-g11")
	app.Post(func() { state.setCollection("", false) })
	assertCollectionVisible(t, app, "capsule-all")
	assertCollectionVisible(t, app, "capsule-favorite")
	assertCollectionOffset(t, app, 0)
}

func TestCollectionRailLayoutDoesNotRestoreManuallyHiddenContext(t *testing.T) {
	app, state := collectionScrollFixture(t, 12)
	app.Post(func() { state.setCollection("g4", false) })
	assertCollectionVisible(t, app, "capsule-group-g5")
	app.Scroll("id:collection-scroll", -25)
	assertCollectionVisible(t, app, "capsule-group-g4")
	rail := app.Find("id:collection-scroll")
	want := float64(rail.Offset.X)
	last := app.Find("id:capsule-group-g5").Bounds()
	viewport := rail.Bounds()
	if last.Origin.X+last.Size.Width <= viewport.Origin.X+viewport.Size.Width {
		t.Fatal("fixture did not manually hide the following context")
	}
	app.Resize(400, 42)
	assertCollectionOffset(t, app, want)
	app.Post(func() {
		groups := append([]presentation.GroupOption(nil), state.groups.Get()...)
		groups[5].Name = "Long renamed following collection"
		state.groups.Set(groups)
	})
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:capsule-group-g5").Props.Label == "Long renamed following collection"
	})
	assertCollectionVisible(t, app, "capsule-group-g4")
	assertCollectionOffset(t, app, want)
	app.Post(func() { state.setCollection("g4", false) })
	app.Settle()
	assertCollectionOffset(t, app, want)
}

func TestCollectionRailLayoutDoesNotRestoreManuallyHiddenPrecedingContext(t *testing.T) {
	app, state := collectionScrollFixture(t, 12)
	app.Post(func() { state.setCollection("g4", false) })
	assertCollectionVisible(t, app, "capsule-group-g3")
	rail := app.Find("id:collection-scroll").Bounds()
	previous := app.Find("id:capsule-group-g3").Bounds()
	app.Scroll("id:collection-scroll", previous.Origin.X-rail.Origin.X+10)
	assertCollectionVisible(t, app, "capsule-group-g4")
	want := float64(app.Find("id:collection-scroll").Offset.X)
	if app.Find("id:capsule-group-g3").Bounds().Origin.X >= rail.Origin.X {
		t.Fatal("fixture did not manually hide the preceding context")
	}
	app.Resize(400, 42)
	assertCollectionOffset(t, app, want)
	app.Post(func() {
		groups := append([]presentation.GroupOption(nil), state.groups.Get()...)
		groups[5].Name = "Long renamed following collection"
		state.groups.Set(groups)
	})
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:capsule-group-g5").Props.Label == "Long renamed following collection"
	})
	assertCollectionVisible(t, app, "capsule-group-g4")
	assertCollectionOffset(t, app, want)
}

func TestCollectionRailRevealsContextWhenSelectedGroupArrives(t *testing.T) {
	app, state := collectionScrollFixture(t, 12)
	app.Post(func() { state.setCollection("later", false) })
	app.Settle()
	if app.Exists("id:capsule-group-later") {
		t.Fatal("fixture already mounted the pending selected collection")
	}
	app.Post(func() {
		groups := append([]presentation.GroupOption(nil), state.groups.Get()...)
		state.groups.Set(append(groups,
			presentation.GroupOption{ID: "later", Name: "Later"},
			presentation.GroupOption{ID: "next", Name: "Next"},
			presentation.GroupOption{ID: "last", Name: "Last"},
		))
	})
	for _, id := range []string{"g11", "later", "next"} {
		app.WaitFor("id:capsule-group-"+id, time.Second)
		assertCollectionVisible(t, app, "capsule-group-"+id)
	}
}

func TestCollectionRailManualScrollCancelsPendingGroupContext(t *testing.T) {
	app, state := collectionScrollFixture(t, 12)
	app.Post(func() { state.setCollection("later", false) })
	app.Settle()
	app.Wheel("id:collection-scroll", core.Point{X: -100}, core.Modifiers{})
	assertCollectionOffset(t, app, 100)
	app.Post(func() {
		groups := append([]presentation.GroupOption(nil), state.groups.Get()...)
		state.groups.Set(append(groups, presentation.GroupOption{ID: "later", Name: "Later"}))
	})
	app.WaitFor("id:capsule-group-later", time.Second)
	app.Settle()
	assertCollectionOffset(t, app, 100)
	if !app.Find("id:capsule-group-later").Props.Selected {
		t.Fatal("manual scrolling changed the pending collection")
	}
}
