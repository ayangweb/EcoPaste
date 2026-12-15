//go:build darwin

package macos

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

func TestNoticeActionDefersUnusedNativeControls(t *testing.T) {
	action := NewNoticeAction("Synthetic next step", func() {})
	for _, test := range []struct {
		name   string
		kind   NoticeKind
		action *NoticeAction
	}{
		{"success", NoticeSuccess, nil},
		{"error", NoticeError, nil},
		{"warning", NoticeWarning, nil},
		{"info", NoticeInfo, nil},
		{"loading", NoticeLoading, nil},
		{"loading with future action", NoticeLoading, action},
	} {
		t.Run(test.name, func(t *testing.T) {
			withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
				actions, hovers := len(noticeCardsByAction), len(iconButtonHovers)
				notice := Notice{Kind: test.kind, Title: "Synthetic feedback", Duration: -1, Action: test.action}
				handle := host.show(notice, time.Now())
				card := host.cards[handle.id]
				for range 2 {
					host.sync(time.Now())
					notice.Title = "Updated synthetic feedback"
					handle.Update(notice)
					if card.actionButton != 0 || len(noticeCardsByAction) != actions || len(iconButtonHovers) != hovers+1 {
						t.Error("unavailable action allocated a native control, target, or hover state")
						return
					}
				}
				host.close(false)
				if len(noticeCardsByAction) != actions || len(iconButtonHovers) != hovers || card.data.Action != nil {
					t.Error("closing feedback without an action button retained resources")
				}
			})
		})
	}
}

func TestNoticeActionCreatesControlsAtCompletionAndReusesThem(t *testing.T) {
	withNoticeMotionPreferences(t, func(t *testing.T) {
		withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
			actions, hovers := len(noticeCardsByAction), len(iconButtonHovers)
			action := NewNoticeAction("Synthetic next step", func() {})
			handle := host.show(Notice{Kind: NoticeLoading, Title: "Synthetic operation", Action: action}, time.Now())
			card := host.cards[handle.id]
			if card.actionButton != 0 {
				t.Error("loading allocated its future action button")
				return
			}
			handle.Update(Notice{Kind: NoticeSuccess, Title: "Synthetic completion", Duration: -1, Action: action})
			button := card.actionButton
			hover := iconButtonHovers[button]
			if button == 0 || hover == nil || noticeCardsByAction[button] != card {
				t.Error("completion did not create its native action control")
				return
			}
			for _, notice := range []Notice{
				{Kind: NoticeInfo, Title: "Action removed", Duration: -1},
				{Kind: NoticeInfo, Title: "Action restored", Duration: -1, Action: action},
				{Kind: NoticeLoading, Title: "Another operation", Action: action},
				{Kind: NoticeError, Title: "Another completion", Duration: -1, Action: action},
			} {
				handle.Update(notice)
				available := noticeHasAction(notice)
				if card.actionButton != button || iconButtonHovers[button] != hover || noticeCardsByAction[button] != card ||
					len(noticeCardsByAction) != actions+1 || len(iconButtonHovers) != hovers+2 {
					t.Error("updating the action recreated its native control or resource mappings")
				}
				if objc.Send[bool](button, sel("isHidden")) == available || objc.Send[bool](button, sel("isEnabled")) != available {
					t.Error("reusing the action control lost its visibility or availability")
				}
			}
			handle.Dismiss()
			assertNoticeDismissed(t, host, handle, NoticeError, "Another completion")
			if !reduceMotionEnabled() && objc.Send[bool](button, sel("isEnabled")) {
				t.Error("ending feedback left its reused action enabled")
			}
			host.close(false)
			if len(noticeCardsByAction) != actions || len(iconButtonHovers) != hovers || card.data.Action != nil {
				t.Error("closing feedback retained its lazily allocated action resources")
			}
		})
	})
}

func TestNoticeActionLayoutReservesSpaceAndKeepsPlainLayout(t *testing.T) {
	action := NewNoticeAction("Open the next step", func() {})
	for _, width := range []float64{320, 400, 480} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			withNoticeHost(t, width, 440, 38, func(host *noticeHost) {
				notice := Notice{ID: "layout", Kind: NoticeError, Title: strings.Repeat("操作未完成", 12),
					Message: strings.Repeat("Review the permissions and retry. ", 24)}
				handle := host.show(notice, time.Now())
				card := host.cards[handle.id]
				plainTitle := objc.Send[CGRect](card.title, sel("frame"))
				if card.actionButton != 0 {
					t.Error("ordinary notice allocated an action button")
				}
				notice.Action = action
				host.show(notice, time.Now())
				handle = host.show(notice, time.Now())
				record := noticeEntry(t, host, handle.id).Value
				if height := measuredNoticeHeight(record, card.frame.Size.Width); height != card.frame.Size.Height {
					t.Errorf("measured and rendered action heights differ: %v != %v", height, card.frame.Size.Height)
				}
				button := objc.Send[CGRect](card.actionButton, sel("frame"))
				close := objc.Send[CGRect](card.closeButton, sel("frame"))
				for _, label := range []objc.ID{card.title, card.message} {
					frame := objc.Send[CGRect](label, sel("frame"))
					if frame.Origin.X+frame.Size.Width > button.Origin.X || frame.Origin.Y < 0 {
						t.Errorf("action text overlaps its trailing controls: %+v / %+v", frame, button)
					}
				}
				if button.Origin.X+button.Size.Width > close.Origin.X ||
					button.Origin.Y < 0 || button.Origin.Y+button.Size.Height > card.frame.Size.Height {
					t.Errorf("action controls overlap or escape the card: action=%+v close=%+v", button, close)
				}
				if label := goString(card.actionButton.Send(sel("accessibilityLabel"))); label != action.label {
					t.Errorf("arrow lost its accessible name: %q", label)
				}
				if goString(card.actionButton.Send(sel("toolTip"))) != action.label {
					t.Error("arrow lost its descriptive tooltip")
				}
				notice.Action = nil
				handle.Update(notice)
				if got := objc.Send[CGRect](card.title, sel("frame")); got != plainTitle {
					t.Errorf("removing action changed ordinary layout: %+v != %+v", got, plainTitle)
				}
			})
		})
	}
}

func TestNoticeActionRemovalClearsStoredFocusAndHover(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, window objc.ID) {
		handle := host.show(Notice{Title: "Next step", Duration: -1,
			Action: NewNoticeAction("Continue", func() {})}, time.Now())
		card := host.cards[handle.id]
		if !objc.Send[bool](window, sel("makeFirstResponder:"), card.actionButton) {
			t.Error("native action cannot receive keyboard focus")
			return
		}
		if host.controlFocused() {
			t.Error("inactive action responder pauses a non-key panel")
		}
		hover := iconButtonHovers[card.actionButton]
		hover.setTarget(1)
		handle.Update(Notice{Title: "No further step", Duration: time.Second})
		if window.Send(sel("firstResponder")) == card.actionButton || hover.held || hover.value != 0 {
			t.Error("removed action retained keyboard focus or hover animation")
		}
		if !waitNoticeRunLoop("", 2*time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("removing the action left its terminal notice alive")
		}
	})
}
