//go:build darwin

package macos

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func TestNoticeGlobalCloseReleasesObserversHUDAndDetachedOperations(t *testing.T) {
	onMain(func() {
		defer CloseNotices()
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		owner := objc.ID(class("NSView")).Send(sel("new"))
		defer owner.Send(sel("release"))
		setFrame(owner, 0, 0, 400, 440)
		host := newNoticeHost(owner, 38)
		handle := host.show(Notice{Kind: NoticeLoading, Title: "Detached operation"}, time.Now())
		host.close(true)
		if handle.host != nil || !handle.active {
			t.Error("closing the owner did not leave a result-capable detached loading handle")
		}
		ShowNotice(Notice{Kind: NoticeLoading, Title: "Windowless operation"})
		target, hud := noticeTarget, noticeHUD
		if target == 0 || hud == 0 {
			t.Error("fixture did not create its observer target and HUD")
			return
		}
		target.Send(sel("retain"))
		hud.Send(sel("retain"))
		defer target.Send(sel("release"))
		defer hud.Send(sel("release"))
		CloseNotices()
		if noticeTarget != 0 || noticeHUD != 0 || noticeHUDHost != nil || noticeTimer != 0 || len(noticeHosts) != 0 {
			t.Error("global close left observers, surfaces, timer or hosts alive")
		}
		if count := objc.Send[uint](target, sel("retainCount")); count != 1 {
			t.Errorf("observer target has %d retains after close, want only the test reference", count)
		}
		if objc.Send[bool](hud, sel("isVisible")) {
			t.Error("global close left the HUD visible")
		}
		handle.Update(Notice{Kind: NoticeSuccess, Title: "Late completion after shutdown"})
		handle.Dismiss()
		if noticeHUD != 0 || noticeTarget != 0 || len(noticeHosts) != 0 {
			t.Error("a detached operation from the previous epoch recreated feedback after shutdown")
		}
		resumed := newNoticeHost(owner, 38)
		resumedHandle := resumed.show(Notice{Kind: NoticeSuccess, Title: "New session"}, time.Now())
		if noticeTarget == 0 || resumedHandle.epoch != noticeEpoch || resumed.cards[resumedHandle.id] == nil {
			t.Error("a new session did not recreate its observer target and normal notice surface")
		}
		handle.Update(Notice{Kind: NoticeError, Title: "Old completion in new session"})
		if resumed.manager.Len() != 1 || noticeEntry(t, resumed, resumedHandle.id).Value.content.Title != "New session" || noticeHUD != 0 {
			t.Error("an obsolete operation crossed the shutdown epoch into the new session")
		}
	})
}

func TestNoticeRapidDismissAndShowNeverOverflowsTheHost(t *testing.T) {
	withNoticeMotionPreference(t, false, func() {
		withNoticeHost(t, 320, 280, 38, func(host *noticeHost) {
			now := time.Now()
			for index := range 24 {
				handle := host.show(Notice{ID: fmt.Sprintf("rapid-%d", index), Kind: NoticeInfo,
					Title: fmt.Sprintf("Operation %d", index), Message: strings.Repeat("A longer result explanation. ", 8)}, now)
				host.dismiss(handle.id, now)
				if host.manager.Len() > noticeQueueLimit {
					t.Errorf("rapid exits grew manager to %d entries, cap is %d", host.manager.Len(), noticeQueueLimit)
					break
				}
				for _, card := range host.cards {
					if card.frame.Origin.Y+card.frame.Size.Height > 280-host.topInset {
						t.Errorf("rapid exit %d renders a card beyond the safe top: %+v (%d physical cards)", index,
							card.frame, len(host.cards))
						return
					}
				}
			}
		})
	})
}

func TestNoticeReduceTransparencyUsesOpaqueBackgroundAndUpdatesLive(t *testing.T) {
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
		method := instanceMethod(workspace.Class(), sel("accessibilityDisplayShouldReduceTransparency"))
		if method == 0 {
			t.Error("NSWorkspace reduced-transparency getter is unavailable")
			return
		}
		reduced := true
		previous := replaceImplementation(method, objc.NewIMP(func(objc.ID, objc.SEL) bool { return reduced }))
		defer replaceImplementation(method, previous)
		withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
			handle := host.show(Notice{Kind: NoticeInfo, Title: "Accessibility feedback"}, time.Now())
			card := host.cards[handle.id]
			for _, value := range []bool{true, false, true} {
				reduced = value
				workspace.Send(sel("notificationCenter")).Send(sel("postNotificationName:object:"),
					nsString("NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification"), workspace)
				if hidden := objc.Send[bool](card.material, sel("isHidden")); hidden != reduced {
					t.Errorf("reduced transparency=%v: material hidden=%v", reduced, hidden)
				}
				color := objc.ID(classNSColor).Send(sel("colorWithCGColor:"), card.view.Send(sel("layer")).Send(sel("backgroundColor")))
				alpha := objc.Send[float64](color, sel("alphaComponent"))
				if (reduced && alpha < 0.99) || (!reduced && alpha > 0.01) {
					t.Errorf("reduced transparency=%v: backing alpha=%v", reduced, alpha)
				}
				if host.cards[handle.id] != card || host.manager.Len() != 1 {
					t.Error("changing display preferences recreated or lost the current notice")
				}
			}
		})
	})
}
