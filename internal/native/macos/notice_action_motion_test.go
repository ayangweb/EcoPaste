//go:build darwin

package macos

import (
	"math"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

func noticeActionAnimation(card *noticeCard) objc.ID {
	return card.actionButton.Send(sel("layer")).Send(sel("animationForKey:"), nsString(noticeActionAnimationKey))
}

func TestNoticeActionMotionContinuesWithoutMovingHitTargetOrRestarting(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		notice := Notice{ID: "continuous-action", Title: "Next step", Duration: -1,
			Action: NewNoticeAction("Continue", func() {})}
		handle := host.show(notice, time.Now())
		card := host.cards[handle.id]
		button := card.actionButton
		// The fixture runs a queued main-thread job rather than NSApplication's
		// normal event dispatch, so submit its pending compositor transaction.
		objc.ID(class("CATransaction")).Send(sel("flush"))
		frame := objc.Send[CGRect](button, sel("frame"))
		layer := button.Send(sel("layer"))
		animation := noticeActionAnimation(card)
		if animation == 0 {
			t.Error("visible action has no native motion")
			return
		}
		if count := objc.Send[float32](animation, sel("repeatCount")); count < math.MaxFloat32 ||
			!objc.Send[bool](animation, sel("autoreverses")) {
			t.Error("action animation is not continuous and bidirectional")
		}
		minimum, maximum := 0.0, 0.0
		waitNoticeRunLoop("", 2500*time.Millisecond, func() bool {
			presented := layer.Send(sel("presentationLayer"))
			if presented != 0 {
				offset := objc.Send[float64](presented.Send(sel("valueForKeyPath:"), nsString("transform.translation.x")), sel("doubleValue"))
				minimum, maximum = min(minimum, offset), max(maximum, offset)
			}
			return false
		})
		if minimum > -2.5 || maximum < 2.5 {
			t.Errorf("arrow did not visibly travel left and right: %.2f..%.2f", minimum, maximum)
		}
		if noticeActionAnimation(card) != animation {
			t.Error("native action animation stopped before its toast disappeared")
		}
		for range 5 {
			host.sync(time.Now())
			handle = host.show(notice, time.Now())
			if noticeActionAnimation(card) != animation || objc.Send[CGRect](button, sel("frame")) != frame {
				t.Error("repeated feedback reset the animation phase or moved its hit target")
			}
		}
		if noticeTimer != 0 {
			t.Error("sticky action retained an idle lifecycle timer")
		}
		handle.Dismiss()
		if noticeActionAnimation(card) != 0 {
			t.Error("dismissed feedback retained its continuous animation")
		}
	})
}

func TestNoticeActionMotionStopsAndRestartsAcrossVisibilityAndMotionPreferences(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, window objc.ID) {
		handle := host.show(Notice{Title: "Next step", Duration: -1,
			Action: NewNoticeAction("Continue", func() {})}, time.Now())
		card := host.cards[handle.id]
		withNoticeMotionPreference(t, true, func() {
			host.visibilityChanged(time.Now())
			if noticeActionAnimation(card) != 0 {
				t.Error("reduced motion retained the arrow animation")
			}
			handle.Update(Notice{Title: "Another next step", Duration: -1,
				Action: NewNoticeAction("Continue", func() {})})
			if noticeActionAnimation(card) != 0 {
				t.Error("new action ignored reduced motion")
			}
		})
		host.sync(time.Now())
		if noticeActionAnimation(card) == 0 {
			t.Error("restoring motion left the visible arrow stopped")
		}
		for range 2 {
			window.Send(sel("orderOut:"), objc.ID(0))
			host.visibilityChanged(time.Now())
			if noticeActionAnimation(card) != 0 {
				t.Error("hidden owner retained its arrow animation")
			}
			window.Send(sel("orderFront:"), objc.ID(0))
			host.visibilityChanged(time.Now())
			if noticeActionAnimation(card) == 0 {
				t.Error("showing the owner did not restore arrow animation")
			}
		}
	})
}

func TestNoticeActionMotionFollowsLoadingAndCollapsedCoverage(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		action := NewNoticeAction("Continue", func() {})
		handle := host.show(Notice{ID: "motion-operation", Title: "Next step", Duration: -1, Action: action}, time.Now())
		card := host.cards[handle.id]
		button := card.actionButton
		for range 3 {
			handle.Update(Notice{Kind: NoticeLoading, Title: "Working", Action: action})
			if noticeActionAnimation(card) != 0 {
				t.Error("loading retained the suppressed arrow animation")
			}
			handle.Update(Notice{Kind: NoticeSuccess, Title: "Done", Duration: -1, Action: action})
			if card.actionButton != button || noticeActionAnimation(card) == 0 {
				t.Error("completion did not restore motion on the existing action button")
			}
		}
		front := host.show(Notice{ID: "motion-front", Title: "New message", Duration: -1}, time.Now())
		if !card.covered || noticeActionAnimation(card) != 0 {
			t.Error("collapsed background action retained its animation")
		}
		host.stack.Send(sel("mouseEntered:"), objc.ID(0))
		if card.covered || noticeActionAnimation(card) == 0 {
			t.Error("expanding the stack did not restore its revealed action animation")
		}
		host.stack.Send(sel("mouseExited:"), objc.ID(0))
		front.Dismiss()
		if !waitNoticeRunLoop("", time.Second, func() bool { return !card.covered }) || noticeActionAnimation(card) == 0 {
			t.Error("removing the covering toast did not restore the action animation")
		}
		button.Send(sel("retain"))
		defer button.Send(sel("release"))
		host.close(false)
		if noticeActionAnimation(card) != 0 {
			t.Error("destroyed host retained its continuous arrow animation")
		}
	})
}
