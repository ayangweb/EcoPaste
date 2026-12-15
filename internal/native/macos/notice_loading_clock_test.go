//go:build darwin

package macos

import (
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/toast"
)

func TestNoticeLoadingCompletionKeepsItsVisibleSlot(t *testing.T) {
	withNoticeLiveTimerHost(t, func(host *noticeHost) {
		first := host.show(Notice{ID: "first", Kind: NoticeLoading, Title: "First operation"}, time.Now())
		var others []*NoticeHandle
		for index := range noticeVisibleLimit - 1 {
			others = append(others, host.show(Notice{ID: fmt.Sprintf("other-%d", index), Kind: NoticeLoading,
				Title: fmt.Sprintf("Other operation %d", index)}, time.Now()))
		}
		waiting := host.show(Notice{ID: "waiting", Kind: NoticeLoading, Title: "Waiting operation"}, time.Now())
		if !waitNoticeRunLoop("", time.Second, func() bool {
			if noticeEntry(t, host, first.id).Status != toast.Present {
				return false
			}
			for _, handle := range others {
				if noticeEntry(t, host, handle.id).Status != toast.Present {
					return false
				}
			}
			return true
		}) {
			t.Error("native timer did not present the active loading cards")
			return
		}
		card := host.cards[first.id]
		for range 2 {
			first.Update(Notice{Kind: NoticeSuccess, Title: "First operation complete", Duration: 60 * time.Millisecond})
			if host.cards[first.id] != card || card.data.Kind != NoticeSuccess || host.cards[waiting.id] != nil {
				t.Error("terminal update moved the visible result back into the queue")
				return
			}
		}
		if !waitNoticeRunLoop("", time.Second, func() bool {
			return !first.active && host.cards[waiting.id] != nil && noticeTimer == 0
		}) {
			t.Error("completion did not release its slot or retire its expiry timer")
			return
		}
		if !waiting.active || host.manager.Len() != noticeVisibleLimit {
			t.Error("automatic completion affected another running operation")
		}
		for _, handle := range others {
			if !handle.active {
				t.Error("automatic completion dismissed another running operation")
			}
		}
	})
}

func TestNoticeSameIDLoadingCompletionKeepsItsVisibleSlot(t *testing.T) {
	withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
		now := time.Now()
		first := host.show(Notice{ID: "first", Kind: NoticeLoading, Title: "First operation"}, now)
		for index := range noticeVisibleLimit - 1 {
			host.show(Notice{ID: fmt.Sprintf("other-%d", index), Kind: NoticeLoading,
				Title: fmt.Sprintf("Other operation %d", index)}, now)
		}
		waiting := host.show(Notice{ID: "waiting", Kind: NoticeLoading, Title: "Waiting operation"}, now)
		card := host.cards[first.id]
		for range 2 {
			first = host.show(Notice{ID: "first", Kind: NoticeSuccess, Title: "First operation complete"}, now)
			if host.cards[first.id] != card || card.data.Kind != NoticeSuccess || host.cards[waiting.id] != nil {
				t.Error("same-ID completion or repetition preempted its own visible result")
				return
			}
		}
	})
}

func TestNoticeLoadingReplacementCancelsOldExpiryAndRepeatedUpdatesStayIdle(t *testing.T) {
	withNoticeLiveTimerHost(t, func(host *noticeHost) {
		handle := host.show(Notice{ID: "operation", Kind: NoticeInfo, Title: "Initial result", Duration: 80 * time.Millisecond}, time.Now())
		if !waitNoticeRunLoop("", time.Second, func() bool {
			return noticeEntry(t, host, handle.id).Status == toast.Present
		}) {
			t.Error("native timer did not present the initial result")
			return
		}
		card := host.cards[handle.id]
		handle.Update(Notice{Kind: NoticeLoading, Title: "Operation started", Duration: time.Millisecond})
		waitNoticeRunLoop("", 150*time.Millisecond, func() bool { return !handle.active })
		if !handle.active || noticeEntry(t, host, handle.id).Status != toast.Present {
			t.Error("loading inherited the previous result's expiry")
			return
		}
		for range 2 {
			handle.Update(Notice{Kind: NoticeLoading, Title: "Still running", Duration: time.Millisecond})
			if host.cards[handle.id] != card || noticeTimer != 0 {
				t.Error("repeated loading recreated its card or restarted an idle timer")
				return
			}
		}
		previous := handle
		handle = host.show(Notice{ID: "operation", Kind: NoticeLoading, Title: "Still running"}, time.Now())
		previous.Update(Notice{Kind: NoticeError, Title: "Stale result"})
		previous.Dismiss()
		if !handle.active || host.cards[handle.id] != card || card.data.Kind != NoticeLoading || noticeTimer != 0 {
			t.Error("same-ID loading or an obsolete handle disturbed the running operation")
			return
		}
		handle.Update(Notice{Kind: NoticeSuccess, Title: "Operation complete", Duration: 60 * time.Millisecond})
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("terminal result did not restart expiry")
			return
		}
		assertNoticeTimerCleanup(t, host, handle)
	})
}

func TestNoticeEachLoadingTerminalStateReceivesItsFullDuration(t *testing.T) {
	for _, kind := range []NoticeKind{NoticeSuccess, NoticeError, NoticeWarning, NoticeInfo} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			withNoticeMotionPreference(t, false, func() {
				withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
					now := time.Now()
					handle := host.show(Notice{Kind: NoticeLoading, Title: "Long running operation", Duration: time.Millisecond}, now)
					host.advancePaused(now.Add(noticeMotionTime), false)
					completed := now.Add(10 * time.Minute)
					host.advancePaused(completed, false)
					if !handle.active || noticeEntry(t, host, handle.id).Status != toast.Present {
						t.Error("loading consumed a display timeout")
						return
					}
					host.update(handle, Notice{Kind: kind, Title: "Terminal result", Duration: time.Second}, completed)
					host.advancePaused(completed.Add(time.Second-time.Millisecond), false)
					if noticeEntry(t, host, handle.id).Status != toast.Present {
						t.Error("terminal state did not receive its full new timeout")
						return
					}
					ended := completed.Add(time.Second + time.Millisecond)
					host.advancePaused(ended, false)
					if noticeEntry(t, host, handle.id).Status != toast.Ending {
						t.Error("terminal state did not end after its new timeout")
						return
					}
					host.advancePaused(ended.Add(noticeMotionTime), false)
					if host.manager.Len() != 0 || len(host.cards) != 0 || handle.active || handle.host != nil {
						t.Error("terminal expiry did not release its entry, card and handle")
					}
				})
			})
		})
	}
}
