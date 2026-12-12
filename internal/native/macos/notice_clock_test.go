//go:build darwin

package macos

import (
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

// Override only this process's getter while the main thread runs the fixture;
// testing reduced motion must never change the user's accessibility settings.
func withNoticeMotionPreference(t *testing.T, reduced bool, run func()) {
	t.Helper()
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	var instanceMethod func(objc.Class, objc.SEL) uintptr
	var replaceImplementation func(uintptr, objc.IMP) objc.IMP
	purego.RegisterLibFunc(&instanceMethod, lib, "class_getInstanceMethod")
	purego.RegisterLibFunc(&replaceImplementation, lib, "method_setImplementation")
	onMain(func() {
		workspace := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace"))
		method := instanceMethod(workspace.Class(), sel("accessibilityDisplayShouldReduceMotion"))
		if method == 0 {
			t.Error("NSWorkspace reduced-motion getter is unavailable")
			return
		}
		previous := replaceImplementation(method, objc.NewIMP(func(objc.ID, objc.SEL) bool { return reduced }))
		defer replaceImplementation(method, previous)
		run()
	})
}

func TestNoticeInteractionBoundariesReleaseCompletedExits(t *testing.T) {
	for _, boundary := range []string{"mouseEntered:", "mouseExited:", "visibility"} {
		t.Run(boundary, func(t *testing.T) {
			withNoticeMotionPreference(t, false, func() {
				withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
					now := time.Now().Add(-time.Second)
					handle := host.show(Notice{Kind: NoticeInfo, Title: "Finished reading"}, now)
					card := host.cards[handle.id]
					view, closeButton := card.view, card.closeButton
					view.Send(sel("retain"))
					defer view.Send(sel("release"))
					host.manager.Dismiss(handle.id, now)
					if boundary == "visibility" {
						host.visibilityChanged(time.Now())
					} else {
						host.stack.Send(sel(boundary), objc.ID(0))
					}
					if host.manager.Len() != 0 || len(host.cards) != 0 || handle.active || handle.host != nil {
						t.Error("interaction removed the manager entry without retiring its card and handle")
					}
					if noticeCardsByView[view] != nil || noticeCardsByClose[closeButton] != nil {
						t.Error("completed exit left native event targets registered")
					}
				})
			})
		})
	}
}

func TestNoticeHoverStopsClockAndExitResumesRemainingLifetime(t *testing.T) {
	withNoticeMotionPreference(t, false, func() {
		defer CloseNotices()
		host := fallbackNoticeHost()
		now := time.Now()
		handle := host.show(Notice{Kind: NoticeInfo, Title: "Read at your own pace", Duration: time.Minute}, now)
		host.advancePaused(now.Add(noticeMotionTime), false)
		if !host.needsClock() || noticeTimer == 0 {
			t.Error("visible timed feedback has no lifecycle clock")
		}
		host.stack.Send(sel("mouseEntered:"), objc.ID(0))
		if !host.paused() || host.needsClock() || noticeTimer != 0 {
			t.Error("hover did not pause the timeout and stop the idle lifecycle clock")
		}
		host.advancePaused(now.Add(time.Hour), true)
		if noticeEntry(t, host, handle.id).Status != toast.Present {
			t.Error("time spent hovering consumed the remaining message lifetime")
		}
		host.stack.Send(sel("mouseExited:"), objc.ID(0))
		if host.paused() || !host.needsClock() || noticeTimer == 0 {
			t.Error("leaving the card did not restart the lifecycle clock")
		}
		resumed := time.Now()
		host.advancePaused(resumed.Add(30*time.Second), false)
		if noticeEntry(t, host, handle.id).Status != toast.Present {
			t.Error("resuming charged the paused interval against the timeout")
		}
		host.advancePaused(resumed.Add(2*time.Minute), false)
		if noticeEntry(t, host, handle.id).Status != toast.Ending {
			t.Error("resumed feedback did not expire after its remaining lifetime")
		}
	})
}

func TestNoticeReducedMotionCompletesEntryAndExitImmediately(t *testing.T) {
	withNoticeMotionPreference(t, true, func() {
		withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
			now := time.Now()
			handle := host.show(Notice{Kind: NoticeLoading, Title: "Working"}, now)
			entry := noticeEntry(t, host, handle.id)
			if entry.Status != toast.Present || host.cards[handle.id].appearance.value != 1 {
				t.Error("reduced-motion feedback still waits for an entry transition")
			}
			host.dismiss(handle.id, now)
			if host.manager.Len() != 0 || len(host.cards) != 0 || handle.active || handle.host != nil {
				t.Error("reduced-motion dismissal retained an invisible exit transition")
			}
		})
	})
}
