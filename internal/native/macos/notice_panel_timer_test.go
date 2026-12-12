//go:build darwin

package macos

import (
	"fmt"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

func withNoticePanelTimerHost(t *testing.T, run func(*noticeHost, objc.ID)) {
	t.Helper()
	withNoticeMotionPreference(t, false, func() {
		CloseNotices()
		defer CloseNotices()
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		window := objc.ID(class("NSPanel")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: 400, Height: 440}}, uint64(128|1), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		window.Send(sel("setHidesOnDeactivate:"), false)
		// Exercise a visible panel behind another app without taking keyboard
		// focus or allowing the user's stationary pointer to pause the fixture.
		window.Send(sel("setIgnoresMouseEvents:"), true)
		owner := objc.ID(class("NSView")).Send(sel("new"))
		window.Send(sel("setContentView:"), owner)
		host := newNoticeHost(owner, 38)
		defer func() {
			host.close(false)
			window.Send(sel("close"))
			window.Send(sel("release"))
			owner.Send(sel("release"))
		}()
		window.Send(sel("orderFront:"), objc.ID(0))
		if !host.visible() || objc.Send[bool](window, sel("isKeyWindow")) {
			t.Error("fixture must be visible without becoming the key window")
			return
		}
		run(host, window)
	})
}

func assertNoticePanelTimerCleanup(t *testing.T, host *noticeHost, handle *NoticeHandle, card *noticeCard) {
	t.Helper()
	assertNoticeTimerCleanup(t, host, handle)
	if noticeCardsByView[card.view] != nil || noticeCardsByClose[card.closeButton] != nil {
		t.Error("automatic expiry retained native card or close-button targets")
	}
	if !host.visible() {
		t.Error("automatic expiry hid its owner instead of removing the toast")
	}
}

func TestNoticePanelTimerClosesTerminalKindsWithoutKeyFocus(t *testing.T) {
	for _, kind := range []NoticeKind{NoticeSuccess, NoticeError, NoticeWarning, NoticeInfo} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
				handle := host.show(Notice{Kind: kind, Title: "Synthetic panel result", Duration: 60 * time.Millisecond}, time.Now())
				card := host.cards[handle.id]
				if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
					t.Errorf("visible non-key panel kept terminal feedback: status=%v paused=%v timer=%v",
						noticeEntry(t, host, handle.id).Status, host.paused(), noticeTimer != 0)
					return
				}
				assertNoticePanelTimerCleanup(t, host, handle, card)
			})
		})
	}
}

func TestNoticePanelTimerClosesDefaultErrorWithoutKeyFocus(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		handle := host.show(Notice{Kind: NoticeError, Title: "Synthetic permission error", Message: "Synthetic operation requires permission"}, time.Now())
		card := host.cards[handle.id]
		if !waitNoticeRunLoop("", 10*time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Errorf("default-duration error never expired on the non-key panel: paused=%v timer=%v", host.paused(), noticeTimer != 0)
			return
		}
		assertNoticePanelTimerCleanup(t, host, handle, card)
	})
}

func TestNoticePanelTimerStartsOnlyAfterLoadingCompletes(t *testing.T) {
	for _, kind := range []NoticeKind{NoticeSuccess, NoticeError} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
				handle := host.show(Notice{Kind: NoticeLoading, Title: "Synthetic panel operation", Duration: time.Millisecond}, time.Now())
				card := host.cards[handle.id]
				if !waitNoticeRunLoop("", time.Second, func() bool { return noticeEntry(t, host, handle.id).Status == toast.Present }) {
					t.Error("loading never finished its entry transition")
					return
				}
				waitNoticeRunLoop("", 150*time.Millisecond, func() bool { return !handle.active })
				if !handle.active || noticeTimer != 0 {
					t.Error("loading expired or retained an idle lifecycle timer")
					return
				}
				handle.Update(Notice{Kind: kind, Title: "Synthetic panel operation finished", Duration: 60 * time.Millisecond})
				if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
					t.Errorf("loading completion did not expire on the non-key panel: paused=%v timer=%v", host.paused(), noticeTimer != 0)
					return
				}
				assertNoticePanelTimerCleanup(t, host, handle, card)
			})
		})
	}
}

func TestNoticePanelTimerRenewsUpdatesAndIgnoresSupersededHandles(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		notice := Notice{ID: "panel-operation", Kind: NoticeInfo, Title: "First result", Duration: 600 * time.Millisecond}
		handle := host.show(notice, time.Now())
		card := host.cards[handle.id]
		if !waitNoticeRunLoop("", time.Second, func() bool { return noticeEntry(t, host, handle.id).Status == toast.Present }) {
			t.Error("initial result never became present")
			return
		}
		timer := noticeTimer
		if timer == 0 {
			t.Error("visible terminal feedback lost its lifecycle timer")
			return
		}
		waitNoticeRunLoop("", 150*time.Millisecond, func() bool { return !handle.active })
		notice.Title = "Updated result"
		handle.Update(notice)
		waitNoticeRunLoop("", 200*time.Millisecond, func() bool { return !handle.active })
		previous := handle
		handle = host.show(notice, time.Now())
		previous.Update(Notice{Kind: NoticeLoading, Title: "Obsolete operation"})
		previous.Dismiss()
		waitNoticeRunLoop("", 300*time.Millisecond, func() bool { return !handle.active })
		if !handle.active || host.cards[handle.id] != card || card.data.Kind != NoticeInfo || noticeTimer != timer {
			t.Error("same-ID repetition lost the card, timer, or renewed display lifetime")
			return
		}
		notice.Title, notice.Duration = "Final result", 400*time.Millisecond
		handle.Update(notice)
		waitNoticeRunLoop("", 250*time.Millisecond, func() bool { return !handle.active })
		if !handle.active || noticeEntry(t, host, handle.id).Status != toast.Present || noticeTimer != timer {
			t.Error("an older deadline interfered with the updated result")
			return
		}
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("renewed result never automatically expired")
			return
		}
		assertNoticePanelTimerCleanup(t, host, handle, card)
	})
}

func TestNoticePanelTimerPausesWhenHiddenAndResumesWhenShown(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, window objc.ID) {
		handle := host.show(Notice{Kind: NoticeInfo, Title: "Synthetic hidden-panel result", Duration: 400 * time.Millisecond}, time.Now())
		card := host.cards[handle.id]
		if !waitNoticeRunLoop("", time.Second, func() bool { return noticeEntry(t, host, handle.id).Status == toast.Present }) {
			t.Error("initial result never became present")
			return
		}
		window.Send(sel("orderOut:"), objc.ID(0))
		if !waitNoticeRunLoop("", time.Second, func() bool { return !host.visible() && noticeTimer == 0 }) {
			t.Error("hidden panel did not stop its lifecycle timer")
			return
		}
		waitNoticeRunLoop("", 700*time.Millisecond, func() bool { return !handle.active })
		if !handle.active || noticeEntry(t, host, handle.id).Status != toast.Present {
			t.Error("time hidden consumed the toast's remaining lifetime")
			return
		}
		window.Send(sel("orderFront:"), objc.ID(0))
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.visible() && noticeTimer != 0 }) {
			t.Error("showing the non-key panel did not resume its lifecycle timer")
			return
		}
		waitNoticeRunLoop("", 150*time.Millisecond, func() bool { return !handle.active })
		if !handle.active || noticeEntry(t, host, handle.id).Status != toast.Present {
			t.Error("showing the panel charged its hidden interval against the timeout")
			return
		}
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("restored result never automatically expired")
			return
		}
		assertNoticePanelTimerCleanup(t, host, handle, card)
	})
}
