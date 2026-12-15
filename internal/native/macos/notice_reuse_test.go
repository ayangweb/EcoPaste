//go:build darwin

package macos

import (
	"fmt"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

func TestNoticeRepeatedIdentityRenewsWithoutChangingItsPresentation(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		oldCalls, latestCalls := 0, 0
		notice := Notice{ID: "permission-recovery", Kind: NoticeError, Title: "Permission needed", Message: "Review access settings",
			Duration: 320 * time.Millisecond, Action: NewNoticeAction("Open settings", func() { oldCalls++ })}
		first := host.show(notice, time.Now())
		card := host.cards[first.id]
		record := noticeEntry(t, host, first.id).Value
		if !waitNoticeRunLoop("", time.Second, func() bool { return noticeEntry(t, host, first.id).Status == toast.Present }) {
			t.Error("initial feedback never completed entry")
			return
		}
		waitNoticeRunLoop("", 170*time.Millisecond, func() bool { return !first.active })
		icon, frame, tracking := card.icon, card.frame, host.tracking
		fade, target, announcement := card.contentFade.value, card.contentFade.target, card.announced
		timer := noticeTimer
		notice.Action = NewNoticeAction("Open settings", func() { latestCalls++ })
		second := host.show(notice, time.Now())
		second.Update(notice)
		if first.active || !second.active || first.id != second.id || host.manager.Len() != 1 || host.cards[second.id] != card ||
			noticeEntry(t, host, second.id).Value != record {
			t.Error("repeat replaced its instance or retained the obsolete invocation")
			return
		}
		if card.icon != icon || card.frame != frame || host.tracking != tracking || card.contentFade.value != fade ||
			card.contentFade.target != target || card.announced != announcement || noticeTimer != timer {
			t.Error("repeat refreshed content, animation, geometry, announcement, or its shared clock")
			return
		}
		first.Update(Notice{Kind: NoticeLoading, Title: "Obsolete attempt"})
		first.Dismiss()
		card.actionButton.Send(sel("performClick:"), objc.ID(0))
		if oldCalls != 0 || latestCalls != 1 || card.data.Action != notice.Action || record.content.Action != notice.Action {
			t.Error("renewal retained an obsolete action callback or lost the current binding")
		}
		// The original deadline has passed, while the renewed lifetime still has
		// more than 100ms left. A stale scheduled expiry must not close this card.
		waitNoticeRunLoop("", 180*time.Millisecond, func() bool { return !second.active })
		if !second.active || noticeEntry(t, host, second.id).Status != toast.Present || card.icon != icon {
			t.Error("repetition did not renew the full display lifetime")
			return
		}
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("renewed feedback never completed automatic dismissal")
			return
		}
		assertNoticePanelTimerCleanup(t, host, second, card)
	})
}

func TestNoticeDurationChangesDoNotRebuildThePresentation(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		notice := Notice{ID: "duration-policy", Kind: NoticeSuccess, Title: "Completed", Duration: 100 * time.Millisecond}
		handle := host.show(notice, time.Now())
		card := host.cards[handle.id]
		record := noticeEntry(t, host, handle.id).Value
		if !waitNoticeRunLoop("", time.Second, func() bool { return noticeEntry(t, host, handle.id).Status == toast.Present }) {
			t.Error("feedback never completed entry")
			return
		}
		icon := card.icon
		notice.Duration = -1
		handle.Update(notice)
		if card.icon != icon || noticeEntry(t, host, handle.id).Value != record || noticeTimer != 0 {
			t.Error("sticky duration update rebuilt content or retained automatic expiry")
			return
		}
		waitNoticeRunLoop("", 180*time.Millisecond, func() bool { return !handle.active })
		if !handle.active || noticeEntry(t, host, handle.id).Status != toast.Present {
			t.Error("the previous timed policy survived a sticky renewal")
			return
		}
		notice.Duration = 80 * time.Millisecond
		handle = host.show(notice, time.Now())
		if card.icon != icon || noticeEntry(t, host, handle.id).Value != record || noticeTimer == 0 {
			t.Error("timed renewal rebuilt content or failed to restart expiry")
			return
		}
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("renewed timed policy failed to expire")
			return
		}
		assertNoticePanelTimerCleanup(t, host, handle, card)
	})
}

func TestNoticeOperationReusesItsInstanceAcrossRepeatedLoadingCycles(t *testing.T) {
	for _, initialKind := range []NoticeKind{NoticeSuccess, NoticeError} {
		t.Run(fmt.Sprint(initialKind), func(t *testing.T) {
			withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
				handle := host.show(Notice{ID: "update-check", Kind: initialKind, Title: "Previous result", Duration: 100 * time.Millisecond}, time.Now())
				card := host.cards[handle.id]
				record := noticeEntry(t, host, handle.id).Value
				spinner := card.spinner
				if !waitNoticeRunLoop("", time.Second, func() bool { return noticeEntry(t, host, handle.id).Status == toast.Present }) {
					t.Error("initial result never completed entry")
					return
				}
				for _, terminalKind := range []NoticeKind{NoticeError, NoticeSuccess} {
					previous := handle
					loading := Notice{ID: "update-check", Kind: NoticeLoading, Title: "Checking for updates", Duration: time.Millisecond}
					handle = host.show(loading, time.Now())
					if previous.active || !handle.active || host.manager.Len() != 1 || host.cards[handle.id] != card ||
						noticeEntry(t, host, handle.id).Value != record || noticeTimer != 0 || card.spinner != spinner || card.icon != nil {
						t.Error("retry did not reuse the result instance or clear its prior expiry")
						return
					}
					waitNoticeRunLoop("", 160*time.Millisecond, func() bool { return !handle.active })
					if !handle.active || noticeEntry(t, host, handle.id).Status != toast.Present || noticeTimer != 0 {
						t.Error("loading inherited its previous result's display deadline")
						return
					}
					previous = handle
					handle = host.show(loading, time.Now())
					previous.Update(Notice{Kind: NoticeError, Title: "Late result from the previous attempt"})
					previous.Dismiss()
					if !handle.active || noticeTimer != 0 || card.data.Kind != NoticeLoading || noticeEntry(t, host, handle.id).Value != record {
						t.Error("repeated loading or a stale invocation disturbed the running attempt")
						return
					}
					handle.Update(Notice{Kind: terminalKind, Title: "Current result", Duration: 80 * time.Millisecond})
					if host.manager.Len() != 1 || host.cards[handle.id] != card || noticeEntry(t, host, handle.id).Value != record ||
						card.data.Kind != terminalKind || card.icon == nil || noticeTimer == 0 {
						t.Error("completion replaced the operation instance or failed to restart automatic expiry")
						return
					}
				}
				if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
					t.Error("the final result did not automatically expire")
					return
				}
				assertNoticePanelTimerCleanup(t, host, handle, card)
			})
		})
	}
}

func TestNoticeRapidStateCyclesKeepOtherIdentitiesIndependent(t *testing.T) {
	withNoticeMotionPreference(t, false, func() {
		withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
			now := time.Now()
			var handles []*NoticeHandle
			var records []*noticeRecord
			for index := range noticeVisibleLimit + 1 {
				handle := host.show(Notice{ID: fmt.Sprintf("operation-%d", index), Kind: NoticeError, Title: "Same result", Duration: -1}, now)
				handles = append(handles, handle)
				records = append(records, noticeEntry(t, host, handle.id).Value)
			}
			card := host.cards[handles[0].id]
			for index := range 64 {
				previous := handles[0]
				kind := NoticeLoading
				if index%2 != 0 {
					kind = NoticeError
				}
				notice := Notice{ID: "operation-0", Kind: kind, Title: "Same result", Duration: -1}
				handles[0] = host.show(notice, now.Add(time.Duration(index)*time.Millisecond))
				previous.Update(Notice{Kind: NoticeSuccess, Title: "Obsolete result"})
				previous.Dismiss()
				handles[0].Update(notice)
				if previous.active || !handles[0].active || host.manager.Len() != len(handles) || host.cards[handles[0].id] != card ||
					card.data.Kind != kind || noticeEntry(t, host, handles[0].id).Value != records[0] {
					t.Error("rapid state changes replaced or duplicated the operation, or accepted a stale completion")
					return
				}
				for other := 1; other < len(handles); other++ {
					handle := handles[other]
					if !handle.active || noticeEntry(t, host, handle.id).Value != records[other] || records[other].content.Kind != NoticeError {
						t.Error("an unrelated operation with the same display content was changed")
						return
					}
				}
			}
			if host.manager.Waiting() != 1 || len(host.cards) != noticeVisibleLimit || host.cards[handles[len(handles)-1].id] != nil {
				t.Error("repeated operations disturbed the independent waiting entry")
			}
		})
	})
}

func TestNoticeDismissingAnotherOperationPreservesItsDeadline(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		now := time.Now()
		result := host.show(Notice{ID: "independent-deadline", Kind: NoticeInfo, Title: "Completed", Duration: time.Second}, now)
		other := host.show(Notice{ID: "canceled-operation", Kind: NoticeLoading, Title: "Working"}, now)
		presented := now.Add(noticeMotionTime)
		host.advancePaused(presented, false)
		host.dismiss(other.id, presented.Add(600*time.Millisecond))
		host.advancePaused(presented.Add(time.Second+time.Millisecond), false)
		if other.active || noticeEntry(t, host, result.id).Status != toast.Ending {
			t.Error("canceling another operation discarded elapsed time from the existing result's deadline")
		}
	})
}

func TestNoticeRetriggerDuringExitReusesTheDepartingCard(t *testing.T) {
	withNoticeMotionPreference(t, false, func() {
		withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
			now := time.Now()
			notice := Notice{ID: "retry-during-exit", Kind: NoticeSuccess, Title: "Completed", Duration: time.Second}
			first := host.show(notice, now)
			card := host.cards[first.id]
			record := noticeEntry(t, host, first.id).Value
			host.advancePaused(now.Add(noticeMotionTime), false)
			expired := now.Add(noticeMotionTime + time.Second)
			host.advancePaused(expired, false)
			if noticeEntry(t, host, first.id).Status != toast.Ending {
				t.Error("fixture did not reach the automatic exit boundary")
				return
			}
			second := host.show(notice, expired.Add(time.Millisecond))
			if first.active || !second.active || first.id != second.id || host.cards[second.id] != card || host.manager.Len() != 1 ||
				noticeEntry(t, host, second.id).Value != record || noticeEntry(t, host, second.id).Status == toast.Ending {
				t.Error("retrigger during exit created another instance or failed to revive its existing slot")
				return
			}
			host.dismiss(second.id, expired.Add(2*time.Millisecond))
			third := host.show(Notice{ID: notice.ID, Kind: NoticeLoading, Title: "Retrying"}, expired.Add(3*time.Millisecond))
			second.Update(Notice{Kind: NoticeError, Title: "Late result after close"})
			second.Dismiss()
			if second.active || !third.active || third.id != first.id || host.cards[third.id] != card || host.manager.Len() != 1 ||
				noticeEntry(t, host, third.id).Value != record || card.data.Kind != NoticeLoading {
				t.Error("a new attempt during a manual exit overlapped or inherited the obsolete attempt")
			}
		})
	})
}
