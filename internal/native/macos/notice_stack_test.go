//go:build darwin

package macos

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func settleNoticeStack(host *noticeHost) {
	for range 30 {
		advanceTransitionFrames()
	}
}

func TestNoticeStackHoverRevealsControlsAndTracksTheGaps(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		calls := 0
		var handles []*NoticeHandle
		for index := range noticeVisibleLimit {
			handles = append(handles, host.show(Notice{ID: fmt.Sprint(index), Title: fmt.Sprintf("Result %d", index),
				Message: "A synthetic operation completed.", Duration: -1,
				Action: NewNoticeAction("Synthetic destination", func() { calls++ })}, time.Now()))
		}
		settleNoticeStack(host)
		oldest := host.cards[handles[0].id]
		front := host.cards[handles[len(handles)-1].id]
		if host.expanded || front.covered || !oldest.covered || oldest.frame.Size.Width >= front.frame.Size.Width ||
			oldest.frame.Origin.Y <= front.frame.Origin.Y {
			t.Fatal("multiple results did not collapse behind the newest card")
		}
		if !objc.Send[bool](oldest.actionButton, sel("isHidden")) || objc.Send[bool](oldest.closeButton, sel("canBecomeKeyView")) {
			t.Error("covered controls remain visible or in the keyboard loop")
		}
		noticeTarget.Send(sel("activateNotice:"), oldest.actionButton)
		noticeTarget.Send(sel("dismissNotice:"), oldest.closeButton)
		if calls != 0 || !handles[0].active {
			t.Error("a covered control accepted a delayed native action")
		}
		frontFrame := front.frame
		front.view.Send(sel("mouseEntered:"), objc.ID(0))
		settleNoticeStack(host)
		if !host.expanded || !host.paused() || front.frame != frontFrame {
			t.Error("hover did not expand in place and pause the stack")
		}
		previousTop := front.frame.Origin.Y + front.frame.Size.Height
		for index := len(handles) - 2; index >= 0; index-- {
			card := host.cards[handles[index].id]
			if card.covered || card.frame.Size.Width != front.frame.Size.Width || card.frame.Origin.Y < previousTop+noticeGap {
				t.Error("expanded cards overlap or retain their collapsed width")
			}
			gap := CGPoint{X: host.stackBounds.Origin.X + 4, Y: previousTop + noticeGap/2}
			trackingRect := objc.Send[CGRect](host.tracking, sel("rect"))
			if !pointInRect(gap, trackingRect) || host.stack.Send(sel("hitTest:"), gap) != host.stack {
				t.Error("a gap does not belong to the same interactive stack region")
			}
			previousTop = card.frame.Origin.Y + card.frame.Size.Height
		}
		if count := objc.Send[uint](host.stack.Send(sel("trackingAreas")), sel("count")); count != 1 {
			t.Errorf("stack has %d tracking areas, want one shared region", count)
		}
		oldest.actionButton.Send(sel("performClick:"), objc.ID(0))
		if calls != 1 {
			t.Error("expanding did not restore the older card's native action")
		}
		host.stack.Send(sel("mouseExited:"), objc.ID(0))
		settleNoticeStack(host)
		if host.expanded || host.paused() || !oldest.covered || front.frame != frontFrame {
			t.Error("leaving did not collapse around the same front card")
		}
	})
}

func TestNoticeStackHUDKeepsItsFrontCardAtTheScreenAnchor(t *testing.T) {
	withNoticeLiveTimerHost(t, func(host *noticeHost) {
		var handle *NoticeHandle
		for index := range noticeVisibleLimit {
			handle = host.show(Notice{ID: fmt.Sprint(index), Kind: NoticeLoading, Title: fmt.Sprintf("Operation %d", index)}, time.Now())
		}
		settleNoticeStack(host)
		card := host.cards[handle.id]
		screenFrame := func() CGRect {
			frame := objc.Send[CGRect](card.view, sel("frame"))
			window := objc.Send[CGRect](noticeHUD, sel("frame"))
			frame.Origin.X += window.Origin.X
			frame.Origin.Y += window.Origin.Y
			return frame
		}
		collapsed := screenFrame()
		for _, hovered := range []bool{true, false, true, false} {
			host.hoverStack(hovered, time.Now())
			settleNoticeStack(host)
			if frame := screenFrame(); frame != collapsed {
				t.Errorf("hover=%v moved the front HUD card: %+v -> %+v", hovered, collapsed, frame)
			}
		}
	})
}

func TestNoticeStackReducedMotionAndShortWindowStayWithinBounds(t *testing.T) {
	withNoticeMotionPreference(t, true, func() {
		withNoticeHost(t, 320, 200, 38, func(host *noticeHost) {
			for index := range noticeVisibleLimit + 1 {
				host.show(Notice{ID: fmt.Sprint(index), Title: fmt.Sprintf("Result %d", index), Duration: -1}, time.Now())
			}
			for _, hovered := range []bool{true, false} {
				host.hoverStack(hovered, time.Now())
				for _, card := range host.cards {
					if card.frame.Origin.Y < host.inset || card.frame.Origin.Y+card.frame.Size.Height > 200-host.topInset {
						t.Errorf("short window exposed a card outside its safe bounds: %+v", card.frame)
					}
					if card.positioning.value != 1 || card.reveal.value != card.reveal.target || card.positioning.held || card.reveal.held {
						t.Error("reduced motion retained an expansion animation")
					}
				}
			}
		})
	})
}

func TestNoticeStackStickyKeyboardFocusExpandsAndCollapsesWithoutAClock(t *testing.T) {
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	var instanceMethod func(objc.Class, objc.SEL) uintptr
	var replaceImplementation func(uintptr, objc.IMP) objc.IMP
	purego.RegisterLibFunc(&instanceMethod, lib, "class_getInstanceMethod")
	purego.RegisterLibFunc(&replaceImplementation, lib, "method_setImplementation")
	withNoticePanelTimerHost(t, func(host *noticeHost, window objc.ID) {
		method := instanceMethod(window.Class(), sel("isKeyWindow"))
		previous := replaceImplementation(method, objc.NewIMP(func(self objc.ID, _ objc.SEL) bool { return self == window }))
		defer replaceImplementation(method, previous)
		field := noticeKeyboardField(host.owner)
		host.show(Notice{Title: "First sticky result", Duration: -1}, time.Now())
		latest := host.show(Notice{Title: "Second sticky result", Duration: -1}, time.Now())
		button := host.cards[latest.id].closeButton
		if !objc.Send[bool](button, sel("acceptsFirstResponder")) {
			t.Log("AppKit excludes native buttons from focus under the current keyboard preference")
			return
		}
		if !waitNoticeRunLoop("", time.Second, func() bool { return noticeTimer == 0 }) {
			t.Fatal("sticky notices kept an idle lifecycle clock")
		}
		window.Send(sel("makeFirstResponder:"), button)
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.expanded }) {
			t.Fatal("native focus did not expand a sticky stack with no timer")
		}
		window.Send(sel("makeFirstResponder:"), field)
		if !waitNoticeRunLoop("", time.Second, func() bool { return !host.expanded }) {
			t.Fatal("moving focus to search left an idle stack expanded")
		}
		window.Send(sel("makeFirstResponder:"), button)
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.expanded }) {
			t.Fatal("native focus did not expand again")
		}
		latest.Dismiss()
		if !waitNoticeRunLoop("", time.Second, func() bool { return len(host.cards) == 1 && !host.expanded && noticeTimer == 0 }) {
			t.Error("removing a focused card left the surviving sticky stack expanded or polling")
		}
	})
}

func TestNoticeStackExitKeepsItsPositionWhileLiveCardsCloseUp(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		older := host.show(Notice{Title: "First result", Duration: -1}, time.Now())
		newer := host.show(Notice{Title: "Second result", Duration: -1}, time.Now())
		host.hoverStack(true, time.Now())
		settleNoticeStack(host)
		leaving := host.cards[newer.id]
		frame := leaving.frame
		newer.Dismiss()
		settleNoticeStack(host)
		if leaving.frame != frame || math.Abs(host.cards[older.id].frame.Origin.Y-host.inset) > 0.001 {
			t.Error("an exit moved its own card or left a gap in the live stack")
		}
	})
}
