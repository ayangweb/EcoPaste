//go:build darwin

package macos

import (
	"math"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

var overflowingNavGroups = []presentation.GroupOption{
	{ID: "g1", Name: "123"},
	{ID: "g2", Name: "wew"},
	{ID: "g3", Name: "dsdsd"},
	{ID: "g4", Name: "dsdsdsd"},
	{ID: "g5", Name: "sdsdd"},
	{ID: "g6", Name: "ddssdsd"},
}

func TestPanelNavScrollSelectionAndClippedHitTargets(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavFixture(overflowingNavGroups)
		defer close()
		setFrame(nav.surface, 0, 0, nav.width, panelNavHeight)
		var emitted string
		nav.panel.cx = previewTestEmitter(func(name string, value any) {
			if name == "group" {
				emitted = value.(string)
			}
		})
		nav.scrollTo(1e6)
		last := nav.capsules[len(nav.capsules)-1]
		assertNavCapsuleVisible(t, nav, last)
		frame := send[CGRect](last, sel("convertRect:toView:"), bounds(last), nav.surface)
		point := CGPoint{X: frame.Origin.X + frame.Size.Width/2, Y: panelNavHeight / 2}
		if hit := nav.surface.Send(sel("hitTest:"), point); hit != last {
			t.Errorf("scrolled last capsule hit = %v, want %v", hit, last)
		}
		if hit := nav.surface.Send(sel("hitTest:"), CGPoint{X: nav.width - panelNavPaddingEnd - panelNavActionSize/2, Y: panelNavHeight / 2}); hit != nav.plus {
			t.Error("scrolling document covers the new-group button")
		}
		first := nav.capsules[0]
		frame = send[CGRect](first, sel("convertRect:toView:"), bounds(first), nav.surface)
		if hit := nav.surface.Send(sel("hitTest:"), CGPoint{X: frame.Origin.X + frame.Size.Width/2, Y: panelNavHeight / 2}); hit == first {
			t.Error("clipped capsule still receives pointer hits")
		}
		last.Send(sel("performClick:"), objc.ID(0))
		if emitted != "g6" || nav.groupID != "g6" {
			t.Errorf("scrolled click emits %q and selects %q, want g6", emitted, nav.groupID)
		}
		if nav.panel.groupCapsule("g6") != last || navsByBackground[nav.document] != nav {
			t.Error("scrolling lost the group popover anchor or empty-space drag owner")
		}
		nav.applySelection("", true)
		assertNavCapsuleVisible(t, nav, nav.capsules[1])
		nav.scrollTo(1e6)
		offset := bounds(nav.scroll.Send(sel("contentView"))).Origin.X
		nav.applySelection("", true)
		nav.syncItems()
		if got := bounds(nav.scroll.Send(sel("contentView"))).Origin.X; got != offset {
			t.Errorf("repeated collection props reset manual scrolling from %.2f to %.2f", offset, got)
		}
		nav.applySelection("new", false)
		if !nav.revealPending {
			t.Error("selection arriving before the group list must wait for its capsule")
		}
		nav.panel.groups = append(append([]presentation.GroupOption{}, overflowingNavGroups...), presentation.GroupOption{ID: "new", Name: "New group"})
		nav.syncItems()
		assertNavCapsuleVisible(t, nav, nav.capsules[len(nav.capsules)-1])
		if nav.revealPending {
			t.Error("the new collection was not revealed when its group arrived")
		}
	})
}

func TestPanelNavScrollSurvivesGroupAndLanguageChanges(t *testing.T) {
	previous := i18n.Current()
	defer i18n.SetLanguage(string(previous))
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavFixture(append([]presentation.GroupOption{}, overflowingNavGroups...))
		defer close()
		nav.scrollTo(80)
		for _, language := range []i18n.Language{i18n.LanguageEnUS, i18n.LanguageZhCN} {
			i18n.SetLanguage(string(language))
			nav.refreshLanguage()
			if got := bounds(nav.scroll.Send(sel("contentView"))).Origin.X; got != 80 {
				t.Errorf("language %s reset scroll offset to %.2f", language, got)
			}
		}
		nav.panel.groups[0].Name = "A much longer renamed group"
		nav.syncItems()
		if got := bounds(nav.scroll.Send(sel("contentView"))).Origin.X; got != 80 {
			t.Errorf("rename reset scroll offset to %.2f", got)
		}
		nav.applySelection("g6", false)
		nav.panel.groups[1].Name = "Another long group name before the selected group"
		nav.syncItems()
		assertNavCapsuleVisible(t, nav, nav.capsules[len(nav.capsules)-1])
		nav.width = 300
		nav.layout()
		assertNavCapsuleVisible(t, nav, nav.capsules[len(nav.capsules)-1])
		nav.width = 420
		nav.layout()
		nav.scrollTo(1e6)
		nav.panel.groups = nav.panel.groups[:1]
		nav.syncItems()
		if got := bounds(nav.scroll.Send(sel("contentView"))).Origin.X; got != 0 {
			t.Errorf("removing overflow left a blank viewport at %.2f", got)
		}
		nav.panel.groups = nil
		nav.syncItems()
		assertNavCapsuleVisible(t, nav, nav.capsules[0])
		for _, width := range []float64{200, 900, 420} {
			nav.width = width
			nav.layout()
			clip := bounds(nav.scroll.Send(sel("contentView")))
			if clip.Origin.X < 0 || clip.Origin.X > max(0, bounds(nav.document).Size.Width-clip.Size.Width)+0.02 {
				t.Errorf("width %.0f left invalid clip bounds %+v", width, clip)
			}
		}
	})
}

func TestPanelNavScrollOwnersAreReleased(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		beforeScrolls, beforeBackgrounds, beforeCapsules := len(navsByScroll), len(navsByBackground), len(navsByCapsule)
		for range 3 {
			panel := NewPanel(nil).(*Panel)
			panel.cx = previewTestEmitter(func(string, any) {})
			panel.SetProp("groups", overflowingNavGroups)
			window := newPanelFixtureWindow(t, panel, CGRect{Size: CGSize{Width: 420, Height: 560}})
			panel.nav.applySelection("g6", false)
			assertNavCapsuleVisible(t, panel.nav, panel.nav.capsules[len(panel.nav.capsules)-1])
			panel.Close()
			window.Send(sel("close"))
			window.Send(sel("release"))
		}
		if len(navsByScroll) != beforeScrolls || len(navsByBackground) != beforeBackgrounds || len(navsByCapsule) != beforeCapsules {
			t.Errorf("closing the panel leaked owners: scrolls %d→%d, backgrounds %d→%d, capsules %d→%d",
				beforeScrolls, len(navsByScroll), beforeBackgrounds, len(navsByBackground), beforeCapsules, len(navsByCapsule))
		}
	})
}

func assertNavCapsuleVisible(t *testing.T, nav *panelNav, capsule objc.ID) {
	t.Helper()
	frame := send[CGRect](capsule, sel("frame"))
	visible := bounds(nav.scroll.Send(sel("contentView")))
	if frame.Origin.X < visible.Origin.X-0.5 || frame.Origin.X+frame.Size.Width > visible.Origin.X+visible.Size.Width+0.5 || math.Abs(visible.Origin.Y) > 0.5 {
		t.Errorf("capsule frame %+v is outside the horizontal viewport %+v", frame, visible)
	}
}

func TestPanelNavOverflowKeepsEveryGroupAndCapsuleWidth(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavFixture(overflowingNavGroups)
		defer close()
		for index, capsule := range nav.capsules {
			if send[bool](capsule, sel("isHidden")) {
				t.Errorf("capsule %q is hidden; every collection must remain reachable", nav.items[index].label)
			}
			if got, want := bounds(capsule).Size.Width, capsuleWidth(nav.items[index].label, panelNavCapsulePad); got != want {
				t.Errorf("capsule %q width = %.2f, want the normal width %.2f", nav.items[index].label, got, want)
			}
		}
	})
}

func TestPanelNavSelectionRevealsOneNeighborOnEachSide(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavFixture(overflowingNavGroups)
		defer close()
		for _, tc := range []struct {
			name, group string
			selected    int
			fromEnd     bool
		}{
			{"forward", "g4", 5, false},
			{"backward", "g2", 3, true},
		} {
			nav.applySelection("", false)
			if tc.fromEnd {
				nav.scrollTo(1e6)
			} else {
				nav.scrollTo(0)
			}
			before := bounds(nav.scroll.Send(sel("contentView")))
			previous := send[CGRect](nav.capsules[tc.selected-1], sel("frame"))
			next := send[CGRect](nav.capsules[tc.selected+1], sel("frame"))
			want := min(max(before.Origin.X, next.Origin.X+next.Size.Width-before.Size.Width), previous.Origin.X)
			nav.applySelection(tc.group, false)
			for _, index := range []int{tc.selected - 1, tc.selected, tc.selected + 1} {
				assertNavCapsuleVisible(t, nav, nav.capsules[index])
			}
			if got := bounds(nav.scroll.Send(sel("contentView"))).Origin.X; math.Abs(got-want) > 0.5 {
				t.Errorf("%s selection moved to %.2f, want minimum offset %.2f", tc.name, got, want)
			}
		}
		// A viewport already covering the selection and its two neighbors stays put.
		nav.applySelection("", false)
		previous := send[CGRect](nav.capsules[2], sel("frame"))
		next := send[CGRect](nav.capsules[4], sel("frame"))
		clip := bounds(nav.scroll.Send(sel("contentView")))
		offset := (max(0, next.Origin.X+next.Size.Width-clip.Size.Width) + previous.Origin.X) / 2
		nav.scrollTo(offset)
		nav.applySelection("g2", false)
		if got := bounds(nav.scroll.Send(sel("contentView"))).Origin.X; math.Abs(got-offset) > 0.5 {
			t.Errorf("an already visible interval moved from %.2f to %.2f", offset, got)
		}
	})
}

func TestPanelNavLongNeighborsShareAvailableViewport(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		groups := append([]presentation.GroupOption{}, overflowingNavGroups...)
		for index := range groups {
			groups[index].Name = "A long collection name that is truncated"
		}
		nav, close := newPanelNavFixture(groups)
		defer close()
		nav.width = 300
		nav.layout()
		for _, selectedIndex := range []int{3, 4, 3} {
			nav.applySelection(groups[selectedIndex-2].ID, false)
			previous := send[CGRect](nav.capsules[selectedIndex-1], sel("frame"))
			selected := send[CGRect](nav.capsules[selectedIndex], sel("frame"))
			next := send[CGRect](nav.capsules[selectedIndex+1], sel("frame"))
			clip := bounds(nav.scroll.Send(sel("contentView")))
			assertNavCapsuleVisible(t, nav, nav.capsules[selectedIndex])
			leftContext := selected.Origin.X - clip.Origin.X
			rightContext := clip.Origin.X + clip.Size.Width - selected.Origin.X - selected.Size.Width
			if math.Abs(leftContext-rightContext) > 0.5 ||
				clip.Origin.X <= previous.Origin.X || clip.Origin.X >= previous.Origin.X+previous.Size.Width ||
				clip.Origin.X+clip.Size.Width <= next.Origin.X ||
				clip.Origin.X+clip.Size.Width >= next.Origin.X+next.Size.Width {
				t.Errorf("narrow viewport did not share remaining width between neighbors: previous=%+v selected=%+v next=%+v clip=%+v", previous, selected, next, clip)
			}
		}
		nav.applySelection("g6", false)
		clip := bounds(nav.scroll.Send(sel("contentView")))
		limit := bounds(nav.document).Size.Width - clip.Size.Width
		if math.Abs(clip.Origin.X-limit) > 0.5 {
			t.Errorf("last collection offset %.2f did not clamp to %.2f", clip.Origin.X, limit)
		}
		assertNavCapsuleVisible(t, nav, nav.capsules[len(nav.capsules)-1])
		nav.applySelection("", false)
		if got := bounds(nav.scroll.Send(sel("contentView"))).Origin.X; got != 0 {
			t.Errorf("first collection offset %.2f did not clamp to zero", got)
		}
		assertNavCapsuleVisible(t, nav, nav.capsules[0])
	})
}

func TestPanelNavLayoutPreservesManualOffsetWithSelectedCapsuleVisible(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavFixture(append([]presentation.GroupOption{}, overflowingNavGroups...))
		defer close()
		nav.applySelection("g4", false)
		selected := send[CGRect](nav.capsules[5], sel("frame"))
		clip := bounds(nav.scroll.Send(sel("contentView")))
		offset := selected.Origin.X + selected.Size.Width - clip.Size.Width
		nav.scrollTo(offset)
		assertNavCapsuleVisible(t, nav, nav.capsules[5])
		nav.layout()
		nav.applySelection("g4", false)
		nav.panel.groups[5].Name = "Rename only the following collection"
		nav.syncItems()
		if got := bounds(nav.scroll.Send(sel("contentView"))).Origin.X; math.Abs(got-offset) > 0.5 {
			t.Errorf("layout, repeated props or rename restored discarded context: %.2f to %.2f", offset, got)
		}
		// A one-point resize reveals only the clipped edge of the selection.
		nav.width--
		nav.layout()
		if got := bounds(nav.scroll.Send(sel("contentView"))).Origin.X; math.Abs(got-(offset+1)) > 0.5 {
			t.Errorf("resize restored following collections instead of only selection: %.2f, want %.2f", got, offset+1)
		}
		assertNavCapsuleVisible(t, nav, nav.capsules[5])
	})
}

func TestPanelNavPendingSelectionRevealsNeighborsWhenTheyArrive(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavFixture(overflowingNavGroups)
		defer close()
		nav.applySelection("new", false)
		if !nav.revealPending {
			t.Fatal("missing collection lost its pending reveal")
		}
		nav.panel.groups = append(append([]presentation.GroupOption{}, overflowingNavGroups...),
			presentation.GroupOption{ID: "new", Name: "New"},
			presentation.GroupOption{ID: "after1", Name: "One"},
			presentation.GroupOption{ID: "after2", Name: "Two"})
		nav.syncItems()
		for index := len(nav.capsules) - 4; index < len(nav.capsules)-1; index++ {
			assertNavCapsuleVisible(t, nav, nav.capsules[index])
		}
		if nav.revealPending {
			t.Error("arriving collection did not consume its pending context reveal")
		}
	})
}
