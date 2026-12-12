//go:build darwin

package macos

import (
	"fmt"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

func withNoticeLiveTimerHost(t *testing.T, run func(*noticeHost)) {
	t.Helper()
	withNoticeMotionPreference(t, false, func() {
		CloseNotices()
		defer CloseNotices()
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		host := fallbackNoticeHost()
		// The fixture must not intercept user input or pause if the user's
		// stationary pointer happens to coincide with the synthetic HUD.
		noticeHUD.Send(sel("setIgnoresMouseEvents:"), true)
		run(host)
	})
}

// Drive native events only. Calling advance or firing the timer directly here
// would hide mistakes in the run-loop mode used to register the real timer.
func waitNoticeRunLoop(mode string, timeout time.Duration, done func() bool) bool {
	deadline := time.Now().Add(timeout)
	loop := objc.ID(class("NSRunLoop")).Send(sel("mainRunLoop"))
	for !done() && time.Now().Before(deadline) {
		until := objc.ID(class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.01)
		if mode == "" {
			loop.Send(sel("runUntilDate:"), until)
		} else {
			loop.Send(sel("runMode:beforeDate:"), nsString(mode), until)
		}
	}
	return done()
}

func assertNoticeTimerCleanup(t *testing.T, host *noticeHost, handles ...*NoticeHandle) {
	t.Helper()
	if host.manager.Len() != 0 || len(host.cards) != 0 {
		t.Errorf("automatic expiry left %d manager entries and %d native cards", host.manager.Len(), len(host.cards))
	}
	if noticeTimer != 0 {
		t.Error("automatic expiry left the lifecycle timer running")
	}
	if noticeHUD != 0 && objc.Send[bool](noticeHUD, sel("isVisible")) {
		t.Error("automatic expiry left the HUD visible")
	}
	for _, handle := range handles {
		if handle.active || handle.host != nil {
			t.Errorf("automatic expiry left handle %d active=%v with owner=%p", handle.id, handle.active, handle.host)
		}
	}
}

func TestNoticeTimerAutomaticallyClosesAllTimedKinds(t *testing.T) {
	withNoticeLiveTimerHost(t, func(host *noticeHost) {
		var handles []*NoticeHandle
		for _, kind := range []NoticeKind{NoticeSuccess, NoticeError, NoticeWarning, NoticeInfo} {
			handles = append(handles, host.show(Notice{ID: fmt.Sprintf("timer-kind-%d", kind), Kind: kind,
				Title: "Synthetic timed feedback", Duration: 50 * time.Millisecond}, time.Now()))
		}
		if !waitNoticeRunLoop("", 2*time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Errorf("native run loop did not expire timed feedback: entries=%v paused=%v timer=%v",
				host.manager.Entries(), host.paused(), noticeTimer != 0)
			return
		}
		assertNoticeTimerCleanup(t, host, handles...)
	})
}

func TestNoticeTimerKeepsLoadingUntilCompletion(t *testing.T) {
	withNoticeLiveTimerHost(t, func(host *noticeHost) {
		handle := host.show(Notice{Kind: NoticeLoading, Title: "Synthetic background operation", Duration: time.Millisecond}, time.Now())
		if !waitNoticeRunLoop("", time.Second, func() bool {
			entries := host.manager.Entries()
			return len(entries) == 1 && entries[0].Status == toast.Present
		}) {
			t.Error("native lifecycle timer did not finish the loading entry transition")
			return
		}
		waitNoticeRunLoop("", 100*time.Millisecond, func() bool { return host.manager.Len() == 0 })
		if host.manager.Len() != 1 || !handle.active || noticeTimer != 0 {
			t.Error("loading feedback did not remain visible with its idle lifecycle clock stopped")
			return
		}
		handle.Update(Notice{Kind: NoticeSuccess, Title: "Synthetic operation complete", Duration: 50 * time.Millisecond})
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("loading completion did not restart the native timer and automatically expire")
			return
		}
		assertNoticeTimerCleanup(t, host, handle)
	})
}

func TestNoticeTimerRunsInEventTrackingMode(t *testing.T) {
	withNoticeLiveTimerHost(t, func(host *noticeHost) {
		handle := host.show(Notice{Kind: NoticeInfo, Title: "Synthetic tracking feedback", Duration: 50 * time.Millisecond}, time.Now())
		if !waitNoticeRunLoop("NSEventTrackingRunLoopMode", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("native lifecycle timer did not run in the AppKit event-tracking mode")
			return
		}
		assertNoticeTimerCleanup(t, host, handle)
	})
}

func TestNoticeDefaultDurations(t *testing.T) {
	for _, test := range []struct {
		name string
		n    Notice
		want time.Duration
	}{
		{"success", Notice{Kind: NoticeSuccess}, 4 * time.Second},
		{"error", Notice{Kind: NoticeError}, 8 * time.Second},
		{"warning", Notice{Kind: NoticeWarning}, 8 * time.Second},
		{"information", Notice{Kind: NoticeInfo}, 4 * time.Second},
		{"loading", Notice{Kind: NoticeLoading}, 0},
		{"loading ignores duration", Notice{Kind: NoticeLoading, Duration: time.Millisecond}, 0},
		{"custom duration", Notice{Kind: NoticeInfo, Duration: time.Second}, time.Second},
		{"explicit sticky", Notice{Kind: NoticeWarning, Duration: -time.Second}, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := noticeDuration(test.n); got != test.want {
				t.Errorf("noticeDuration(%+v) = %v, want %v", test.n, got, test.want)
			}
		})
	}
}
