//go:build darwin

package macos

import (
	"fmt"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

func TestNoticeTransferHiddenOwnerPreservesIdentity(t *testing.T) {
	for _, updateID := range []string{"", "different-update-id"} {
		t.Run(fmt.Sprintf("update-id=%q", updateID), func(t *testing.T) {
			withNoticePanelTimerHost(t, func(source *noticeHost, window objc.ID) {
				handle := source.show(Notice{ID: "hidden-operation", Kind: NoticeLoading, Title: "Working"}, time.Now())
				window.Send(sel("orderOut:"), objc.ID(0))
				handle.Update(Notice{ID: updateID, Kind: NoticeError, Title: "Recovery needed", Duration: -1,
					Action: NewNoticeAction("Continue", func() {})})
				target := noticeHUDHost
				if target == nil || handle.host != target || !handle.active {
					t.Error("hidden operation did not move to the HUD")
					return
				}
				if record, ok := target.manager.Get(handle.id); !ok || record.content.ID != "hidden-operation" {
					t.Error("hidden operation did not preserve its original ID")
				}
				card := target.cards[handle.id]
				calls := 0
				replacement := target.show(Notice{ID: "hidden-operation", Kind: NoticeError, Title: "Updated recovery", Duration: -1,
					Action: NewNoticeAction("Latest destination", func() { calls++ })}, time.Now())
				if target.manager.Len() != 1 || handle.active || !replacement.active || target.cards[replacement.id] != card {
					t.Error("same-ID recovery duplicated the migrated operation or left its old handle active")
					return
				}
				handle.Update(Notice{Title: "Obsolete completion"})
				handle.Dismiss()
				card.actionButton.Send(sel("performClick:"), objc.ID(0))
				if calls != 1 || card.data.Title != "Updated recovery" {
					t.Error("the migrated operation interfered with its newer recovery action")
				}
			})
		})
	}
}

func TestNoticeTransferClosedOwnerPreservesIdentity(t *testing.T) {
	withNoticePanelTimerHost(t, func(source *noticeHost, _ objc.ID) {
		handle := source.show(Notice{ID: "closed-operation", Kind: NoticeLoading, Title: "Working"}, time.Now())
		source.close(true)
		if handle.host != nil || !handle.active {
			t.Error("closing the owner did not leave a transferable operation")
			return
		}
		handle.Update(Notice{ID: "different-update-id", Kind: NoticeSuccess, Title: "Finished", Duration: -1})
		target := noticeHUDHost
		if target == nil || handle.host != target || !handle.active {
			t.Error("closed operation did not move to the HUD")
			return
		}
		if record, ok := target.manager.Get(handle.id); !ok || record.content.ID != "closed-operation" {
			t.Error("closed operation lost its original ID")
		}
		handle.Update(Notice{ID: "another-update-id", Kind: NoticeWarning, Title: "Finished with a warning", Duration: -1})
		if record, ok := target.manager.Get(handle.id); !ok || record.content.ID != "closed-operation" {
			t.Error("a subsequent update changed the transferred operation's ID")
		}
	})
}

func TestNoticeTransferEvictedOperationPreservesIdentity(t *testing.T) {
	withNoticeHost(t, 400, 440, 38, func(source *noticeHost) {
		defer CloseNotices()
		for index := range noticeVisibleLimit {
			source.show(Notice{ID: fmt.Sprintf("visible-%d", index), Kind: NoticeLoading, Title: "Working"}, time.Now())
		}
		handle := source.show(Notice{ID: "evicted-operation", Kind: NoticeLoading, Title: "Waiting operation"}, time.Now())
		for index := range noticeQueueLimit - noticeVisibleLimit {
			source.show(Notice{ID: fmt.Sprintf("queued-%d", index), Kind: NoticeLoading, Title: "Waiting"}, time.Now())
		}
		if handle.host != nil || !handle.active {
			t.Error("fixture did not evict the oldest waiting operation")
			return
		}
		handle.Update(Notice{Kind: NoticeError, Title: "Operation failed", Duration: -1})
		target := noticeHUDHost
		if target == nil || handle.host != target || !handle.active {
			t.Error("evicted operation did not publish its completion")
			return
		}
		if record, ok := target.manager.Get(handle.id); !ok || record.content.ID != "evicted-operation" {
			t.Error("evicted operation lost its original ID")
		}
	})
}

func TestNoticeTransferRejectsOlderInvocationAtDestination(t *testing.T) {
	for _, destination := range []string{"live", "ending", "detached ending"} {
		t.Run(destination, func(t *testing.T) {
			withNoticePanelTimerHost(t, func(source *noticeHost, window objc.ID) {
				target := fallbackNoticeHost()
				target.show(Notice{ID: "shared-operation", Kind: NoticeLoading, Title: "Initial destination"}, time.Now())
				older := source.show(Notice{ID: "shared-operation", Kind: NoticeLoading, Title: "Older operation"}, time.Now())
				calls := 0
				latest := target.show(Notice{ID: "shared-operation", Kind: NoticeError, Title: "Latest recovery", Duration: -1,
					Action: NewNoticeAction("Latest destination", func() { calls++ })}, time.Now())
				card := target.cards[latest.id]
				latest.Update(Notice{Kind: NoticeError, Title: "Latest recovery", Duration: -1, Action: card.data.Action})
				switch destination {
				case "ending":
					latest.Dismiss()
				case "detached ending":
					target.detach(latest, time.Now())
					if record, ok := target.manager.Get(latest.id); !ok || record.handle != nil {
						t.Error("fixture did not leave a detached ending record")
						return
					}
				}
				window.Send(sel("orderOut:"), objc.ID(0))
				older.Update(Notice{ID: "shared-operation", Kind: NoticeError, Title: "Obsolete recovery", Duration: -1,
					Action: NewNoticeAction("Obsolete destination", func() { t.Error("obsolete action executed") })})
				if older.active || older.host != nil || target.manager.Len() != 1 || target.cards[latest.id] != card {
					t.Error("an older completion added or replaced destination feedback")
					return
				}
				entry := noticeEntry(t, target, latest.id)
				if entry.Value.content.Title != "Latest recovery" || (destination != "live" && entry.Status != toast.Ending) {
					t.Error("an older completion changed the latest content or revived its exit")
				}
				if destination == "live" {
					card.actionButton.Send(sel("performClick:"), objc.ID(0))
					if !latest.active || latest.host != target || calls != 1 {
						t.Error("discarding an older result disabled the current action")
					}
				}
			})
		})
	}
}

func TestNoticeTransferReusesDestinationWithoutEvictingOtherOperations(t *testing.T) {
	t.Run("newer identified operation", func(t *testing.T) {
		withNoticePanelTimerHost(t, func(source *noticeHost, window objc.ID) {
			target := fallbackNoticeHost()
			older := target.show(Notice{ID: "shared-operation", Kind: NoticeError, Title: "Old recovery", Duration: -1,
				Action: NewNoticeAction("Old destination", func() { t.Error("obsolete action executed") })}, time.Now())
			card := target.cards[older.id]
			newer := source.show(Notice{ID: "shared-operation", Kind: NoticeLoading, Title: "New operation"}, time.Now())
			sourceID := newer.id
			var unaffected []*NoticeHandle
			for index := range noticeQueueLimit - 1 {
				unaffected = append(unaffected, target.show(Notice{ID: fmt.Sprintf("unrelated-%d", index), Kind: NoticeLoading,
					Title: "Other operation"}, time.Now()))
			}
			window.Send(sel("orderOut:"), objc.ID(0))
			calls := 0
			action := NewNoticeAction("Current destination", func() { calls++ })
			newer.Update(Notice{Kind: NoticeSuccess, Title: "Current result", Duration: -1, Action: action})
			if target.manager.Len() != noticeQueueLimit || older.active || !newer.active || newer.host != target ||
				newer.id != older.id || target.cards[newer.id] != card {
				t.Error("a newer completion did not replace the existing destination card")
				return
			}
			for _, handle := range unaffected {
				if record, ok := target.manager.Get(handle.id); !ok || record.handle != handle || handle.host != target || !handle.active {
					t.Error("replacing a destination entry evicted an unrelated operation")
				}
			}
			if record, ok := source.manager.Get(sourceID); !ok || record.handle != nil {
				t.Error("source exit still owns the transferred handle")
			}
			source.advancePaused(time.Now().Add(time.Second), true)
			if source.manager.Len() != 0 || !newer.active || newer.host != target {
				t.Error("cleaning the source exit invalidated the transferred operation")
			}
			older.Update(Notice{Title: "Obsolete update"})
			older.Dismiss()
			newer.Update(Notice{ID: "different-update-id", Kind: NoticeError, Title: "Current recovery", Duration: -1, Action: action})
			target.hoverStack(true, time.Now())
			card.actionButton.Send(sel("performClick:"), objc.ID(0))
			if calls != 1 || card.data.Title != "Current recovery" || card.data.ID != "shared-operation" {
				t.Error("the transferred handle could not update or execute its current action")
			}
		})
	})
	t.Run("anonymous operations remain independent", func(t *testing.T) {
		withNoticePanelTimerHost(t, func(source *noticeHost, window objc.ID) {
			action := NewNoticeAction("Continue", func() {})
			result := Notice{Kind: NoticeError, Title: "Same result", Duration: -1, Action: action}
			target := fallbackNoticeHost()
			first := target.show(result, time.Now())
			second := source.show(Notice{Kind: NoticeLoading, Title: "Anonymous operation"}, time.Now())
			window.Send(sel("orderOut:"), objc.ID(0))
			result.ID = "different-update-id"
			second.Update(result)
			if target.manager.Len() != 2 || !first.active || !second.active || first.id == second.id || second.host != target {
				t.Error("independent anonymous operations merged during transfer")
				return
			}
			if record, ok := target.manager.Get(second.id); !ok || record.content.ID != "" {
				t.Error("an anonymous operation acquired a new ID during transfer")
			}
		})
	})
}

func TestNoticeTransferLoadingCompletionRestartsAutomaticExpiry(t *testing.T) {
	for _, kind := range []NoticeKind{NoticeSuccess, NoticeError} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			withNoticePanelTimerHost(t, func(source *noticeHost, window objc.ID) {
				target := fallbackNoticeHost()
				noticeHUD.Send(sel("setIgnoresMouseEvents:"), true)
				oldCalls, newCalls := 0, 0
				older := target.show(Notice{ID: "transferred-result", Kind: NoticeError, Title: "Previous recovery", Duration: -1,
					Action: NewNoticeAction("Previous destination", func() { oldCalls++ })}, time.Now())
				newer := source.show(Notice{ID: "transferred-result", Kind: NoticeLoading, Title: "New operation"}, time.Now())
				sourceID := newer.id
				sourceCard, targetCard := source.cards[sourceID], target.cards[older.id]
				if !waitNoticeRunLoop("", time.Second, func() bool {
					return noticeEntry(t, source, sourceID).Status == toast.Present &&
						noticeEntry(t, target, older.id).Status == toast.Present && noticeTimer == 0
				}) {
					t.Error("sticky destination and loading source did not retire their idle lifecycle clock")
					return
				}
				button := targetCard.actionButton
				hover := iconButtonHovers[button]
				button.Send(sel("retain"))
				defer button.Send(sel("release"))
				window.Send(sel("orderOut:"), objc.ID(0))
				newer.Update(Notice{Kind: kind, Title: "Current result", Duration: 300 * time.Millisecond,
					Action: NewNoticeAction("Current destination", func() { newCalls++ })})
				if noticeTimer == 0 || newer.host != target || !newer.active || older.active ||
					target.manager.Len() != 1 || target.cards[newer.id] != targetCard {
					t.Error("transferred completion did not reuse the destination and restart automatic expiry")
					return
				}
				timer := noticeTimer
				older.Update(Notice{Title: "Obsolete completion"})
				older.Dismiss()
				button.Send(sel("performClick:"), objc.ID(0))
				if oldCalls != 0 || newCalls != 1 || noticeTimer != timer || targetCard.data.Kind != kind {
					t.Error("the current action executed an old callback or changed the shared expiry clock")
				}
				if !waitNoticeRunLoop("", 2*time.Second, func() bool {
					return source.manager.Len() == 0 && target.manager.Len() == 0
				}) {
					t.Error("native timer did not remove the source exit and transferred terminal feedback")
					return
				}
				assertNoticeTimerCleanup(t, target, newer)
				if len(source.cards) != 0 || noticeCardsByView[sourceCard.view] != nil ||
					noticeCardsByClose[sourceCard.closeButton] != nil || noticeCardsByView[targetCard.view] != nil ||
					noticeCardsByAction[button] != nil || iconButtonHovers[button] != nil || targetCard.data.Action != nil {
					t.Error("transferred expiry retained source cards, action callbacks, or native event targets")
				}
				if _, moving := transitionFrames[hover]; moving || hover.held ||
					button.Send(sel("layer")).Send(sel("animationForKey:"), nsString(noticeActionAnimationKey)) != 0 {
					t.Error("transferred expiry retained its hover or attention animation")
				}
			})
		})
	}
}
