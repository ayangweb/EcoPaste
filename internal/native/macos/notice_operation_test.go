//go:build darwin

package macos

import (
	"fmt"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

func withNoticeOperationHosts(t *testing.T, run func(*noticeHost, *noticeHost, func(*noticeHost))) {
	t.Helper()
	withNoticePanelTimerHost(t, func(first *noticeHost, _ objc.ID) {
		window := objc.ID(class("NSPanel")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: 400, Height: 440}}, uint64(128|1), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		window.Send(sel("setHidesOnDeactivate:"), false)
		window.Send(sel("setIgnoresMouseEvents:"), true)
		owner := objc.ID(class("NSView")).Send(sel("new"))
		window.Send(sel("setContentView:"), owner)
		second := newNoticeHost(owner, 38)
		defer func() {
			second.close(false)
			window.Send(sel("close"))
			window.Send(sel("release"))
			owner.Send(sel("release"))
		}()
		window.Send(sel("orderFront:"), objc.ID(0))
		lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			t.Error(err)
			return
		}
		defer purego.Dlclose(lib)
		var instanceMethod func(objc.Class, objc.SEL) uintptr
		var replaceImplementation func(uintptr, objc.IMP) objc.IMP
		purego.RegisterLibFunc(&instanceMethod, lib, "class_getInstanceMethod")
		purego.RegisterLibFunc(&replaceImplementation, lib, "method_setImplementation")
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		keyMethod, activeMethod := instanceMethod(app.Class(), sel("keyWindow")), instanceMethod(app.Class(), sel("isActive"))
		if keyMethod == 0 || activeMethod == 0 {
			t.Error("application window-selection getters are unavailable")
			return
		}
		// Select the test's foreground host without activating either panel or
		// changing the user's real application focus.
		selected := first.window()
		previousKey := replaceImplementation(keyMethod, objc.NewIMP(func(objc.ID, objc.SEL) objc.ID { return selected }))
		defer replaceImplementation(keyMethod, previousKey)
		previousActive := replaceImplementation(activeMethod, objc.NewIMP(func(objc.ID, objc.SEL) bool { return false }))
		defer replaceImplementation(activeMethod, previousActive)
		run(first, second, func(host *noticeHost) {
			selected = 0
			if host != nil {
				selected = host.window()
			}
		})
	})
}

func TestNoticePublicOperationKeepsItsVisibleOwnerAcrossWindows(t *testing.T) {
	withNoticeOperationHosts(t, func(first, second *noticeHost, selectHost func(*noticeHost)) {
		notice := Notice{ID: "public-update-check", Kind: NoticeSuccess, Title: "Previous result", Duration: -1}
		original := ShowNotice(notice)
		card := first.cards[original.id]
		record := noticeEntry(t, first, original.id).Value
		selectHost(second)
		notice.Kind, notice.Title = NoticeLoading, "Checking again"
		latest := ShowNotice(notice)
		if original.active || !latest.active || latest.host != first || latest.id != original.id || first.cards[latest.id] != card ||
			noticeEntry(t, first, latest.id).Value != record || second.manager.Len() != 0 || noticeOperationHandles[notice.ID] != latest {
			t.Error("another entry point duplicated the operation or changed its visible owner")
			return
		}
		original.Update(Notice{Kind: NoticeError, Title: "Obsolete result"})
		original.Dismiss()
		forgetNoticeOperation(original)
		latest.Update(Notice{Kind: NoticeSuccess, Title: "Current result", Duration: -1})
		if card.data.Title != "Current result" || noticeOperationHandles[notice.ID] != latest || first.cards[latest.id] != card {
			t.Error("a previous invocation changed or unregistered its replacement")
			return
		}
		other := ShowNotice(Notice{ID: "other-public-operation", Kind: NoticeError, Title: "Current result", Duration: -1})
		if other.host != second || first.manager.Len() != 1 || second.manager.Len() != 1 || !latest.active || !other.active {
			t.Error("a different operation did not use its own current window and instance")
			return
		}
		latest.Dismiss()
		first.advancePaused(time.Now().Add(noticeMotionTime), true)
		if noticeOperationHandles[notice.ID] != nil || noticeOperationHandles[other.logicalID] != other || !other.active {
			t.Error("final removal retained its registry entry or unregistered another operation")
		}
	})
}

func TestNoticePublicRetryRetiresItsHiddenSourceBeforeShowingElsewhere(t *testing.T) {
	withNoticeOperationHosts(t, func(first, second *noticeHost, selectHost func(*noticeHost)) {
		notice := Notice{ID: "public-hidden-retry", Kind: NoticeLoading, Title: "First attempt"}
		original := ShowNotice(notice)
		sourceID, sourceCard := original.id, first.cards[original.id]
		window := first.window()
		window.Send(sel("orderOut:"), objc.ID(0))
		selectHost(second)
		notice.Title = "Current attempt"
		latest := ShowNotice(notice)
		if original.active || !latest.active || latest.host != second || first.cards[sourceID] != nil || second.cards[latest.id] == nil ||
			noticeCardsByView[sourceCard.view] != nil || noticeEntry(t, first, sourceID).Value.handle != nil {
			t.Error("hidden retry left an old presentation or retained its obsolete invocation")
			return
		}
		window.Send(sel("orderFront:"), objc.ID(0))
		first.visibilityChanged(time.Now())
		original.Update(Notice{Kind: NoticeSuccess, Title: "Obsolete result"})
		original.Dismiss()
		if len(first.cards) != 0 || len(second.cards) != 1 || second.cards[latest.id].data.Title != "Current attempt" || !latest.active {
			t.Error("reopening the source rendered a duplicate or let an old completion affect the retry")
			return
		}
		if !waitNoticeRunLoop("", time.Second, func() bool { return first.manager.Len() == 0 }) {
			t.Error("retired source did not finish its lifecycle while the destination was loading")
			return
		}
		if noticeOperationHandles[notice.ID] != latest || !latest.active {
			t.Error("retiring the source unregistered the destination")
			return
		}
		latest.Update(Notice{Kind: NoticeSuccess, Title: "Finished", Duration: 80 * time.Millisecond})
		if !waitNoticeRunLoop("", time.Second, func() bool { return second.manager.Len() == 0 }) || noticeOperationHandles[notice.ID] != nil {
			t.Error("the final result retained a card or public operation identity")
		}
	})
}

func TestNoticePublicCompletionRetiresItsHiddenSource(t *testing.T) {
	withNoticeOperationHosts(t, func(first, _ *noticeHost, _ func(*noticeHost)) {
		handle := ShowNotice(Notice{ID: "public-hidden-completion", Kind: NoticeLoading, Title: "Working"})
		sourceID := handle.id
		window := first.window()
		window.Send(sel("orderOut:"), objc.ID(0))
		handle.Update(Notice{Kind: NoticeSuccess, Title: "Complete", Duration: -1})
		target := noticeHUDHost
		if target == nil || handle.host != target || first.cards[sourceID] != nil || target.cards[handle.id] == nil ||
			noticeOperationHandles[handle.logicalID] != handle {
			t.Error("hidden completion lost its public identity or retained the old presentation")
			return
		}
		window.Send(sel("orderFront:"), objc.ID(0))
		first.visibilityChanged(time.Now())
		if len(first.cards) != 0 || len(target.cards) != 1 {
			t.Error("reopening the source exposed both phases of one public operation")
		}
	})
}

func TestNoticePublicRetryReplacesDetachedLoadingInvocations(t *testing.T) {
	for _, detach := range []string{"closed", "evicted"} {
		t.Run(detach, func(t *testing.T) {
			withNoticeOperationHosts(t, func(first, second *noticeHost, selectHost func(*noticeHost)) {
				if detach == "evicted" {
					for index := range noticeVisibleLimit {
						first.show(Notice{ID: fmt.Sprintf("visible-%d", index), Kind: NoticeLoading, Title: "Other operation"}, time.Now())
					}
				}
				notice := Notice{ID: "public-detached-operation", Kind: NoticeLoading, Title: "Working"}
				original := ShowNotice(notice)
				if detach == "closed" {
					first.close(true)
				} else {
					for index := range noticeQueueLimit - noticeVisibleLimit {
						first.show(Notice{ID: fmt.Sprintf("waiting-%d", index), Kind: NoticeLoading, Title: "Other queued operation"}, time.Now())
					}
				}
				if original.host != nil || !original.active || noticeOperationHandles[notice.ID] != original {
					t.Error("detaching the owner lost the running public operation")
					return
				}
				selectHost(second)
				latest := ShowNotice(notice)
				original.Update(Notice{Kind: NoticeError, Title: "Obsolete result"})
				original.Dismiss()
				if original.active || !latest.active || latest.host != second || second.manager.Len() != 1 ||
					noticeOperationHandles[notice.ID] != latest || second.cards[latest.id].data.Kind != NoticeLoading {
					t.Error("detached retry duplicated the operation or accepted an obsolete completion")
					return
				}
				second.close(true)
				latest.Dismiss()
				if noticeOperationHandles[notice.ID] != nil || latest.active {
					t.Error("canceling a detached operation retained its public ownership")
				}
			})
		})
	}
}

func TestNoticeWindowLocalIdentitiesStayIndependentOfPublicOwnership(t *testing.T) {
	withNoticeOperationHosts(t, func(first, second *noticeHost, _ func(*noticeHost)) {
		notice := Notice{ID: "window-local-error", Kind: NoticeError, Title: "Same feedback", Duration: -1}
		one, two := first.show(notice, time.Now()), second.show(notice, time.Now())
		if one.id == two.id || !one.active || !two.active || noticeOperationHandles[notice.ID] != nil {
			t.Error("window-local commands unexpectedly acquired shared public ownership")
		}
		public := ShowNotice(Notice{ID: "public-shutdown", Kind: NoticeLoading, Title: "Working"})
		CloseNotices()
		public.Update(Notice{Kind: NoticeSuccess, Title: "Late result"})
		if len(noticeOperationHandles) != 0 || len(noticeHosts) != 0 || noticeHUD != 0 || public.active {
			t.Error("shutdown retained public identities or let an old invocation recreate feedback")
		}
	})
}

func TestNoticePublicRetriggerDuringExitKeepsItsOriginalOwner(t *testing.T) {
	withNoticeOperationHosts(t, func(first, second *noticeHost, selectHost func(*noticeHost)) {
		notice := Notice{ID: "public-ending-retry", Kind: NoticeSuccess, Title: "Finished", Duration: -1}
		original := ShowNotice(notice)
		card := first.cards[original.id]
		original.Dismiss()
		selectHost(second)
		latest := ShowNotice(notice)
		if !latest.active || latest.host != first || latest.id != original.id || first.cards[latest.id] != card || second.manager.Len() != 0 ||
			noticeEntry(t, first, latest.id).Status == toast.Ending || noticeOperationHandles[notice.ID] != latest {
			t.Error("retriggering an exit from another window overlapped a departing public operation")
		}
	})
}

func TestNoticePublicWaitingCancellationReleasesOwnershipImmediately(t *testing.T) {
	withNoticeOperationHosts(t, func(first, _ *noticeHost, _ func(*noticeHost)) {
		for index := range noticeVisibleLimit {
			first.show(Notice{ID: fmt.Sprintf("running-%d", index), Kind: NoticeLoading, Title: "Other operation"}, time.Now())
		}
		handle := ShowNotice(Notice{ID: "public-waiting-cancellation", Kind: NoticeLoading, Title: "Waiting operation"})
		if !waitNoticeRunLoop("", time.Second, func() bool { return noticeTimer == 0 }) || first.manager.Waiting() != 1 || first.cards[handle.id] != nil {
			t.Error("fixture did not leave a waiting operation behind idle loading cards")
			return
		}
		handle.Dismiss()
		handle.Update(Notice{Kind: NoticeSuccess, Title: "Late canceled result"})
		if handle.active || handle.host != nil || noticeOperationHandles[handle.logicalID] != nil || first.manager.Waiting() != 0 ||
			first.manager.Len() != noticeVisibleLimit || noticeTimer != 0 || noticeHUD != 0 {
			t.Error("canceling a waiting operation retained ownership or recreated its feedback")
		}
	})
}

func TestNoticePublicTerminalFloodDoesNotRetainEvictedOwnership(t *testing.T) {
	withNoticeOperationHosts(t, func(first, _ *noticeHost, _ func(*noticeHost)) {
		var running, results []*NoticeHandle
		for index := range noticeVisibleLimit {
			running = append(running, ShowNotice(Notice{ID: fmt.Sprintf("public-running-%d", index), Kind: NoticeLoading, Title: "Other operation"}))
		}
		for index := range 64 {
			results = append(results, ShowNotice(Notice{ID: fmt.Sprintf("public-result-%d", index), Kind: NoticeError, Title: "Completed result", Duration: -1}))
			if first.manager.Len() > noticeQueueLimit || len(noticeOperationHandles) > noticeQueueLimit {
				t.Error("terminal feedback flooded the bounded queue or public ownership registry")
				return
			}
		}
		retained := noticeQueueLimit - noticeVisibleLimit
		for index, handle := range results {
			if index >= len(results)-retained {
				if !handle.active || handle.host != first || noticeOperationHandles[handle.logicalID] != handle {
					t.Error("a retained terminal result lost its waiting entry or ownership")
					return
				}
				continue
			}
			handle.Update(Notice{Kind: NoticeLoading, Title: "Obsolete retry"})
			handle.Dismiss()
			if handle.active || handle.host != nil || noticeOperationHandles[handle.logicalID] != nil || noticeHUD != 0 {
				t.Error("an evicted terminal result retained ownership or revived its presentation")
				return
			}
		}
		for _, handle := range results[len(results)-retained:] {
			handle.Dismiss()
		}
		if len(noticeOperationHandles) != len(running) || first.manager.Len() != len(running) {
			t.Error("canceling the remaining waiting results left terminal ownership behind")
			return
		}
		for _, handle := range running {
			if !handle.active || noticeOperationHandles[handle.logicalID] != handle {
				t.Error("terminal eviction invalidated another running operation")
			}
		}
	})
}

func withNoticeHiddenOperationOwner(t *testing.T, host *noticeHost, minimized bool, run func()) {
	t.Helper()
	window := host.window()
	if minimized {
		lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			t.Error(err)
			return
		}
		defer purego.Dlclose(lib)
		var instanceMethod func(objc.Class, objc.SEL) uintptr
		var replaceImplementation func(uintptr, objc.IMP) objc.IMP
		purego.RegisterLibFunc(&instanceMethod, lib, "class_getInstanceMethod")
		purego.RegisterLibFunc(&replaceImplementation, lib, "method_setImplementation")
		method := instanceMethod(window.Class(), sel("isMiniaturized"))
		if method == 0 {
			t.Error("window minimization getter is unavailable")
			return
		}
		// Exercise the minimized visibility branch without moving a synthetic
		// test panel into the user's Dock or changing their frontmost app.
		previous := replaceImplementation(method, objc.NewIMP(func(self objc.ID, _ objc.SEL) bool { return self == window }))
		defer replaceImplementation(method, previous)
	} else {
		window.Send(sel("orderOut:"), objc.ID(0))
	}
	host.visibilityChanged(time.Now())
	run()
}

func TestNoticeHiddenCancellationFinishesExitWithoutRestoringItsOwner(t *testing.T) {
	for _, visibility := range []string{"hidden", "minimized"} {
		for _, identity := range []string{"public", "window-local", "anonymous"} {
			t.Run(visibility+"/"+identity, func(t *testing.T) {
				withNoticeOperationHosts(t, func(first, _ *noticeHost, _ func(*noticeHost)) {
					notice := Notice{Kind: NoticeLoading, Title: "Working", Action: NewNoticeAction("Future action", func() { t.Error("canceled action ran") })}
					if identity != "anonymous" {
						notice.ID = "hidden-cancellation-" + identity
					}
					var handle *NoticeHandle
					if identity == "window-local" {
						handle = first.show(notice, time.Now())
					} else {
						handle = ShowNotice(notice)
					}
					card := first.cards[handle.id]
					if !waitNoticeRunLoop("", time.Second, func() bool {
						return noticeEntry(t, first, handle.id).Status == toast.Present && noticeTimer == 0
					}) {
						t.Error("loading did not reach its idle stable presentation")
						return
					}
					withNoticeHiddenOperationOwner(t, first, visibility == "minimized", func() {
						if first.visible() || noticeTimer != 0 {
							t.Error("hidden loading did not retain its paused idle presentation")
							return
						}
						handle.Dismiss()
						if noticeTimer == 0 {
							t.Error("canceling hidden loading did not schedule its remaining exit")
							return
						}
						if !waitNoticeRunLoop("", time.Second, func() bool { return first.manager.Len() == 0 }) {
							t.Error("hidden cancellation never completed its exit")
							return
						}
						assertNoticeTimerCleanup(t, first, handle)
						if first.visible() || noticeOperationHandles[notice.ID] != nil || noticeCardsByView[card.view] != nil ||
							noticeCardsByClose[card.closeButton] != nil || card.data.Action != nil {
							t.Error("hidden cancellation restored its owner or retained presentation, ownership, or callback resources")
						}
						handle.Update(Notice{Kind: NoticeSuccess, Title: "Late canceled result"})
						handle.Dismiss()
						if noticeHUD != 0 || len(noticeOperationHandles) != 0 || first.manager.Len() != 0 || noticeTimer != 0 {
							t.Error("a canceled hidden operation recreated feedback after final removal")
						}
					})
				})
			})
		}
	}
}
