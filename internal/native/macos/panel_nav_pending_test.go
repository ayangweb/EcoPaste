//go:build darwin

package macos

import (
	"math"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestPanelNavWheelCancelsPendingCollectionReveal(t *testing.T) {
	for _, tc := range []struct {
		name    string
		precise bool
	}{{"ordinary wheel", false}, {"precise gesture", true}} {
		t.Run(tc.name, func(t *testing.T) {
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				nav, close := newPanelNavFixture(overflowingNavGroups)
				defer close()
				nav.applySelection("new", false)
				if !nav.revealPending {
					t.Fatal("missing collection did not request a reveal")
				}
				event := navWheelEvent(t, 0, -1, tc.precise)
				if event == 0 {
					return
				}
				nav.scroll.Send(sel("scrollWheel:"), event)
				if nav.revealPending {
					t.Fatal("user scrolling retained the pending reveal")
				}
				offset := bounds(nav.scroll.Send(sel("contentView"))).Origin.X
				nav.panel.groups = append(append([]presentation.GroupOption{}, overflowingNavGroups...),
					presentation.GroupOption{ID: "new", Name: "New"},
					presentation.GroupOption{ID: "after", Name: "Following"})
				nav.syncItems()
				if got := bounds(nav.scroll.Send(sel("contentView"))).Origin.X; math.Abs(got-offset) > 0.5 {
					t.Fatalf("late collection undid user scrolling: %.2f to %.2f", offset, got)
				}
			})
		})
	}
}
