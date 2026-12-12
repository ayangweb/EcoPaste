//go:build darwin

package macos

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

func TestNoticeLoadingRejectsUserDismissalUntilComplete(t *testing.T) {
	withNoticeMotionPreferences(t, func(t *testing.T) {
		withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
			handle := host.show(Notice{Kind: NoticeLoading, Title: "Operation in progress"}, time.Now())
			card := host.cards[handle.id]
			if !objc.Send[bool](card.closeButton, sel("isHidden")) || objc.Send[bool](card.closeButton, sel("isEnabled")) {
				t.Error("loading feedback exposes an enabled close button")
			}
			if help := goString(card.view.Send(sel("accessibilityHelp"))); help != i18n.T(i18n.NoticeLoadingHelp) {
				t.Errorf("loading feedback has inappropriate accessibility help: %q", help)
			}
			card.closeButton.Send(sel("performClick:"), objc.ID(0))
			// A queued action must also be harmless if the toast became loading
			// after the user pressed its formerly visible close button.
			noticeTarget.Send(sel("dismissNotice:"), card.closeButton)
			if !handle.active || noticeEntry(t, host, handle.id).Status == toast.Ending {
				t.Error("a user action dismissed the still-running operation")
				return
			}
			handle.Update(Notice{Kind: NoticeSuccess, Title: "Operation complete"})
			if objc.Send[bool](card.closeButton, sel("isHidden")) || !objc.Send[bool](card.closeButton, sel("isEnabled")) {
				t.Error("completed feedback did not restore its close button")
			}
			if help := goString(card.view.Send(sel("accessibilityHelp"))); help != i18n.T(i18n.NoticeHelp) {
				t.Errorf("completed feedback did not restore its accessibility help: %q", help)
			}
			card.closeButton.Send(sel("performClick:"), objc.ID(0))
			assertNoticeDismissed(t, host, handle, NoticeSuccess, "Operation complete")
		})
	})
}

func TestNoticeLoadingStillAllowsProgrammaticCancellation(t *testing.T) {
	withNoticeMotionPreferences(t, func(t *testing.T) {
		withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
			handle := host.show(Notice{Kind: NoticeLoading, Title: "Operation in progress"}, time.Now())
			handle.Dismiss()
			handle.Update(Notice{Kind: NoticeSuccess, Title: "Late result"})
			assertNoticeDismissed(t, host, handle, NoticeLoading, "Operation in progress")
		})
	})
}

func TestNoticeLoadingHidesPreviouslyAvailableDismissal(t *testing.T) {
	withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
		handle := host.show(Notice{Kind: NoticeInfo, Title: "Ready to run"}, time.Now())
		card := host.cards[handle.id]
		if hover := iconButtonHovers[card.closeButton]; hover != nil {
			hover.setTarget(1)
		}
		handle.Update(Notice{Kind: NoticeLoading, Title: "Operation in progress"})
		noticeTarget.Send(sel("dismissNotice:"), card.closeButton)
		if !handle.active || noticeEntry(t, host, handle.id).Status == toast.Ending {
			t.Error("a stale close action dismissed feedback after it became loading")
		}
		if !objc.Send[bool](card.closeButton, sel("isHidden")) || objc.Send[bool](card.closeButton, sel("isEnabled")) {
			t.Error("entering loading left the previous close button available")
		}
		if hover := iconButtonHovers[card.closeButton]; hover != nil {
			if _, running := transitionFrames[hover]; running || hover.value != 0 || hover.target != 0 {
				t.Error("hidden loading close button retained its hover animation")
			}
		}
	})
}
