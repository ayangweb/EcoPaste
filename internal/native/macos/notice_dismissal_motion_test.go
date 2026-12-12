//go:build darwin

package macos

import (
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

func withNoticeMotionPreferences(t *testing.T, run func(*testing.T)) {
	t.Helper()
	for _, motion := range []struct {
		name    string
		reduced bool
	}{{"animated", false}, {"reduced", true}} {
		t.Run(motion.name, func(t *testing.T) {
			withNoticeMotionPreference(t, motion.reduced, func() { run(t) })
		})
	}
}

func assertNoticeDismissed(t *testing.T, host *noticeHost, handle *NoticeHandle, kind NoticeKind, title string) {
	t.Helper()
	if handle.active {
		t.Error("dismissal left its operation handle active")
	}
	_, exists := host.manager.Get(handle.id)
	if reduceMotionEnabled() {
		if exists || host.cards[handle.id] != nil || handle.host != nil {
			t.Error("reduced-motion dismissal retained an entry, card, or host")
		}
		return
	}
	if !exists {
		t.Error("animated dismissal skipped its exit transition")
		return
	}
	entry := noticeEntry(t, host, handle.id)
	if entry.Status != toast.Ending || entry.Value.content.Kind != kind || entry.Value.content.Title != title {
		t.Error("a late result revived or changed dismissed feedback")
	}
}

func TestNoticeDismissalRespectsMotionPreferenceWithoutRevival(t *testing.T) {
	for _, motion := range []struct {
		name    string
		reduced bool
	}{{"animated", false}, {"reduced", true}} {
		t.Run(motion.name, func(t *testing.T) {
			for _, dismissal := range []string{"cancel loading", "dismiss completion", "native close"} {
				t.Run(dismissal, func(t *testing.T) {
					withNoticeMotionPreference(t, motion.reduced, func() {
						withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
							calls := 0
							action := NewNoticeAction("Continue", func() { calls++ })
							handle := host.show(Notice{Kind: NoticeLoading, Title: "Working", Action: action}, time.Now())
							card := host.cards[handle.id]
							kind, title := NoticeLoading, "Working"
							if dismissal != "cancel loading" {
								kind, title = NoticeSuccess, "Finished"
								handle.Update(Notice{Kind: kind, Title: title, Duration: -1, Action: action})
							}
							if dismissal == "native close" {
								card.closeButton.Send(sel("performClick:"), objc.ID(0))
							} else {
								handle.Dismiss()
							}
							handle.Update(Notice{Kind: NoticeError, Title: "Late result", Action: action})
							assertNoticeDismissed(t, host, handle, kind, title)
							if !motion.reduced {
								if host.cards[handle.id] != nil && card.actionButton != 0 && objc.Send[bool](card.actionButton, sel("isEnabled")) {
									t.Error("an exiting action remained enabled")
								}
								host.advancePaused(time.Now().Add(noticeMotionTime), true)
							}
							if _, exists := host.manager.Get(handle.id); exists || len(host.cards) != 0 || handle.host != nil {
								t.Error("dismissal retained feedback past its configured exit")
							}
							if noticeCardsByView[card.view] != nil || noticeCardsByClose[card.closeButton] != nil ||
								noticeCardsByAction[card.actionButton] != nil || card.data.Action != nil {
								t.Error("dismissal retained native targets or an action closure")
							}
							// The target lookup must reject an already queued action without
							// messaging a button whose native reference has been released.
							noticeTarget.Send(sel("activateNotice:"), card.actionButton)
							if calls != 0 {
								t.Error("a dismissed action still executed")
							}
						})
					})
				})
			}
		})
	}
}
