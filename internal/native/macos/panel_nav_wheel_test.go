//go:build darwin

package macos

import (
	"math"
	"sync"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var navWheelCG struct {
	once    sync.Once
	err     error
	create  func(uintptr, uint32, uint32, int32, int32, int32) uintptr
	setInt  func(uintptr, uint32, int64)
	release func(uintptr)
}

// These events stay inside the fixture's responder chain; none are posted to
// the system event queue or delivered to another application.
func navWheelEvent(t *testing.T, dx, dy int32, precise bool) objc.ID {
	t.Helper()
	navWheelCG.once.Do(func() {
		library, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW)
		if err != nil {
			navWheelCG.err = err
			return
		}
		purego.RegisterLibFunc(&navWheelCG.create, library, "CGEventCreateScrollWheelEvent2")
		purego.RegisterLibFunc(&navWheelCG.setInt, library, "CGEventSetIntegerValueField")
		purego.RegisterLibFunc(&navWheelCG.release, library, "CFRelease")
	})
	if navWheelCG.err != nil {
		t.Errorf("load CoreGraphics scroll event functions: %v", navWheelCG.err)
		return 0
	}
	const pixelUnits, lineUnits = 0, 1
	units := uint32(lineUnits)
	if precise {
		units = pixelUnits
	}
	cgEvent := navWheelCG.create(0, units, 2, dy, dx, 0)
	if cgEvent == 0 {
		t.Error("create scroll wheel CGEvent returned nil")
		return 0
	}
	defer navWheelCG.release(cgEvent)
	if precise {
		const scrollEventIsContinuous = 88
		navWheelCG.setInt(cgEvent, scrollEventIsContinuous, 1)
	}
	event := objc.ID(class("NSEvent")).Send(sel("eventWithCGEvent:"), cgEvent)
	if event == 0 {
		t.Error("create scroll wheel NSEvent returned nil")
		return 0
	}
	if got := send[bool](event, sel("hasPreciseScrollingDeltas")); got != precise {
		t.Errorf("event precise deltas = %v, want %v", got, precise)
	}
	return event
}

func navWheelWindow(view objc.ID, size CGSize) objc.ID {
	window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		CGRect{Size: size}, uint64(0), uint64(2), false)
	window.Send(sel("setReleasedWhenClosed:"), false)
	window.Send(sel("setContentView:"), view)
	// Native responsive scrolling is prepared when a view participates in a
	// displayed window. Hidden, never-drawn controls can drop their first wheel.
	window.Send(sel("orderFront:"), objc.ID(0))
	window.Send(sel("displayIfNeeded"))
	return window
}

func withNavWheelFixture(t *testing.T, run func(*panelNav)) {
	t.Helper()
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		nav, close := newPanelNavFixture(overflowingNavGroups)
		defer close()
		if send[bool](nav.scroll, sel("hasHorizontalScroller")) {
			t.Error("navigation must scroll without a scroller changing the capsule height")
		}
		window := navWheelWindow(nav.surface, CGSize{Width: nav.width, Height: panelNavHeight})
		defer func() {
			window.Send(sel("close"))
			window.Send(sel("release"))
		}()
		nav.layout()
		nav.applySelection("g3", false)
		events := 0
		nav.panel.cx = previewTestEmitter(func(string, any) { events++ })
		run(nav)
		if nav.groupID != "g3" || nav.favorite {
			t.Errorf("wheel changed collection to group %q, favorite %v", nav.groupID, nav.favorite)
		}
		if events != 0 {
			t.Errorf("wheel emitted %d panel actions, want none", events)
		}
	})
}

// AppKit applies native wheel deltas on its display clock. Pure horizontal
// events must move both controls; a mixed event can stay still when AppKit
// chooses the vertical axis under usesPredominantAxisScrolling.
func settleNavWheelOffsets(clip, reference objc.ID, mustMove bool) (float64, float64, bool) {
	deadline := time.Now().Add(time.Second)
	var stableSince time.Time
	got, want := bounds(clip).Origin.X, bounds(reference).Origin.X
	for time.Now().Before(deadline) {
		previous, previousReference := got, want
		until := objc.ID(class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.02)
		objc.ID(class("NSRunLoop")).Send(sel("mainRunLoop")).Send(sel("runUntilDate:"), until)
		got, want = bounds(clip).Origin.X, bounds(reference).Origin.X
		moved := !mustMove || math.Abs(got-90) > 0.01 && math.Abs(want-90) > 0.01
		stable := math.Abs(got-previous) <= 0.01 && math.Abs(want-previousReference) <= 0.01
		if moved && stable && math.Abs(got-want) <= 0.01 {
			if stableSince.IsZero() {
				stableSince = time.Now()
			}
			if time.Since(stableSince) >= 60*time.Millisecond {
				return got, want, true
			}
		} else {
			stableSince = time.Time{}
		}
	}
	return got, want, false
}

func TestPanelNavWheelMapsVerticalLines(t *testing.T) {
	cases := []struct {
		name  string
		start float64
		dy    int32
		want  float64
	}{
		{"one line", 0, -1, 17},
		{"multiple lines", 0, -3, 51},
		{"toward later groups", 90, -2, 124},
		{"toward earlier groups", 90, 2, 56},
		{"clamp beginning", 90, 1000, 0},
		{"clamp end", 90, -1000, math.Inf(1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withNavWheelFixture(t, func(nav *panelNav) {
				nav.scroll.Send(sel("setHorizontalLineScroll:"), 17.0)
				nav.scrollTo(tc.start)
				event := navWheelEvent(t, 0, tc.dy, false)
				if event == 0 {
					return
				}
				if got := send[float64](event, sel("scrollingDeltaY")); got != float64(tc.dy) {
					t.Errorf("wheel line delta = %.2f, want %d", got, tc.dy)
				}
				nav.scroll.Send(sel("scrollWheel:"), event)
				clip := nav.scroll.Send(sel("contentView"))
				want := tc.want
				if math.IsInf(want, 1) {
					want = bounds(nav.document).Size.Width - bounds(clip).Size.Width
				}
				if got := bounds(clip).Origin.X; math.Abs(got-want) > 0.01 {
					t.Errorf("scroll offset = %.2f, want %.2f", got, want)
				}
			})
		})
	}
}

func TestPanelNavWheelPreservesNativeHorizontalAndPreciseScrolling(t *testing.T) {
	cases := []struct {
		name    string
		dx, dy  int32
		precise bool
	}{
		{"horizontal wheel forward", -1, 0, false},
		{"horizontal wheel backward", 1, 0, false},
		{"vertical predominant wheel", -1, -2, false},
		{"horizontal predominant wheel", -2, -1, false},
		{"precise horizontal forward", -13, 0, true},
		{"precise horizontal backward", 13, 0, true},
		{"precise vertical only", 0, -13, true},
		{"precise vertical predominant", -13, -17, true},
		{"precise horizontal predominant", -17, -13, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withNavWheelFixture(t, func(nav *panelNav) {
				// Compare against a plain AppKit control, including its treatment
				// of diagonal deltas, rather than duplicating native wheel math.
				native := objc.ID(class("NSScrollView")).Send(sel("new"))
				defer native.Send(sel("release"))
				native.Send(sel("setBorderType:"), int64(0))
				native.Send(sel("setHasHorizontalScroller:"), false)
				native.Send(sel("setHasVerticalScroller:"), false)
				native.Send(sel("setHorizontalLineScroll:"), 17.0)
				native.Send(sel("setHorizontalScrollElasticity:"), int64(1))
				native.Send(sel("setVerticalScrollElasticity:"), int64(1))
				window := navWheelWindow(native, bounds(nav.scroll).Size)
				defer func() {
					window.Send(sel("close"))
					window.Send(sel("release"))
				}()
				document := objc.ID(class("NSView")).Send(sel("new"))
				defer document.Send(sel("release"))
				document.Send(sel("setFrame:"), bounds(nav.document))
				native.Send(sel("setDocumentView:"), document)
				nativeClip := native.Send(sel("contentView"))
				nativeClip.Send(sel("scrollToPoint:"), CGPoint{X: 90})
				native.Send(sel("reflectScrolledClipView:"), nativeClip)
				nav.scroll.Send(sel("setHorizontalLineScroll:"), 17.0)
				nav.scrollTo(90)
				native.Send(sel("layoutSubtreeIfNeeded"))
				window.Send(sel("displayIfNeeded"))
				nativeEvent := navWheelEvent(t, tc.dx, tc.dy, tc.precise)
				event := navWheelEvent(t, tc.dx, tc.dy, tc.precise)
				if nativeEvent == 0 || event == 0 {
					return
				}
				native.Send(sel("scrollWheel:"), nativeEvent)
				nav.scroll.Send(sel("scrollWheel:"), event)
				mustMove := tc.dx != 0 && tc.dy == 0
				got, want, settled := settleNavWheelOffsets(nav.scroll.Send(sel("contentView")), nativeClip, mustMove)
				if !settled {
					t.Errorf("wheel offsets did not settle within one second: navigation %.2f, native %.2f", got, want)
				}
				if math.Abs(got-want) > 0.01 {
					t.Errorf("offset = %.2f, plain NSScrollView = %.2f; want native scrolling behavior", got, want)
				}
				if mustMove && want == 90 {
					t.Error("native horizontal event did not move the control")
				}
				if mustMove && got == 90 {
					t.Error("horizontal event did not move the navigation")
				}
				if tc.dx == 0 && (math.Abs(got-90) > 0.01 || math.Abs(want-90) > 0.01) {
					t.Errorf("precise vertical event moved horizontally: navigation %.2f, native %.2f", got, want)
				}
			})
		})
	}
}

func TestPanelNavWheelReachesScrollViewFromCapsule(t *testing.T) {
	withNavWheelFixture(t, func(nav *panelNav) {
		nav.scrollTo(0)
		capsule := nav.capsules[0]
		frame := bounds(capsule)
		point := send[CGPoint](capsule, sel("convertPoint:toView:"),
			CGPoint{X: frame.Size.Width / 2, Y: frame.Size.Height / 2}, nav.surface)
		hit := nav.surface.Send(sel("hitTest:"), point)
		if hit != capsule {
			t.Errorf("hit view = %v, want first capsule %v", hit, capsule)
			return
		}
		event := navWheelEvent(t, 0, -1, false)
		if event == 0 {
			return
		}
		hit.Send(sel("scrollWheel:"), event)
		if got, want := bounds(nav.scroll.Send(sel("contentView"))).Origin.X,
			send[float64](nav.scroll, sel("horizontalLineScroll")); math.Abs(got-want) > 0.01 {
			t.Errorf("wheel through capsule moved %.2f, want one line %.2f", got, want)
		}
	})
}
