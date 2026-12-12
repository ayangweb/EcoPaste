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

func TestNoticeActionRequiresAnAccessibleLabelAndCallback(t *testing.T) {
	for _, action := range []*NoticeAction{
		NewNoticeAction("", func() {}),
		NewNoticeAction(" \n\t", func() {}),
		NewNoticeAction("Open synthetic destination", nil),
	} {
		if action != nil {
			t.Error("an incomplete action remained available")
		}
	}
	action := NewNoticeAction("  Open synthetic destination \n", func() {})
	if action == nil || action.label != "Open synthetic destination" {
		t.Error("a valid action did not retain its trimmed accessible name")
	}
}

func TestNoticeActionIdentityControlsAnonymousMerging(t *testing.T) {
	withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
		now := time.Now()
		firstAction := NewNoticeAction("First destination", func() {})
		notice := Notice{Kind: NoticeWarning, Title: "Follow-up needed", Action: firstAction}
		first := host.show(notice, now)
		second := host.show(notice, now)
		if first.active || !second.active || first.id != second.id || host.manager.Len() != 1 {
			t.Error("identical anonymous feedback did not merge by action identity")
		}
		notice.Action = NewNoticeAction("Second destination", func() {})
		third := host.show(notice, now)
		if third.id == second.id || host.manager.Len() != 2 {
			t.Error("same text for distinct destinations merged into one action")
		}
	})
}

func TestNoticeActionSameIDAlwaysUsesTheLatestCallback(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		var oldCalls, newCalls int
		notice := Notice{ID: "action-update", Title: "Follow-up needed", Duration: -1,
			Action: NewNoticeAction("First destination", func() { oldCalls++ })}
		first := host.show(notice, time.Now())
		card := host.cards[first.id]
		notice.Action = NewNoticeAction("Second destination", func() { newCalls++ })
		second := host.show(notice, time.Now())
		first.Update(Notice{Kind: NoticeLoading, Title: "Obsolete operation"})
		first.Dismiss()
		card.actionButton.Send(sel("performClick:"), objc.ID(0))
		if oldCalls != 0 || newCalls != 1 || first.active || !second.active || host.cards[second.id] != card {
			t.Error("a replaced action or stale handle interfered with its replacement")
		}
		if label := goString(card.actionButton.Send(sel("accessibilityLabel"))); label != "Second destination" {
			t.Errorf("updated action accessibility label = %q", label)
		}
		if tooltip := goString(card.actionButton.Send(sel("toolTip"))); tooltip != "Second destination" {
			t.Errorf("updated action tooltip = %q", tooltip)
		}
	})
}

func TestNoticeActionIgnoresUnavailableAndEndingControls(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, window objc.ID) {
		calls := 0
		action := NewNoticeAction("Synthetic destination", func() { calls++ })
		notice := Notice{Title: "Follow-up needed", Duration: -1, Action: action}
		handle := host.show(notice, time.Now())
		card := host.cards[handle.id]
		button := card.actionButton
		button.Send(sel("performClick:"), objc.ID(0))
		if calls != 1 {
			t.Error("visible native action button did not invoke its callback")
			return
		}
		notice.Action = nil
		handle.Update(notice)
		noticeTarget.Send(sel("activateNotice:"), button)
		if calls != 1 || !objc.Send[bool](button, sel("isHidden")) || objc.Send[bool](button, sel("isEnabled")) {
			t.Error("removed action remained visible, enabled, or callable")
		}
		notice.Kind, notice.Action = NoticeLoading, action
		handle.Update(notice)
		noticeTarget.Send(sel("activateNotice:"), button)
		if calls != 1 || !objc.Send[bool](button, sel("isHidden")) || objc.Send[bool](button, sel("isEnabled")) {
			t.Error("loading feedback exposed or executed an action")
		}
		notice.Kind = NoticeSuccess
		handle.Update(notice)
		window.Send(sel("orderOut:"), objc.ID(0))
		noticeTarget.Send(sel("activateNotice:"), button)
		if calls != 1 {
			t.Error("hidden feedback still executed a queued action")
		}
		window.Send(sel("orderFront:"), objc.ID(0))
		handle.Dismiss()
		noticeTarget.Send(sel("activateNotice:"), button)
		if calls != 1 || objc.Send[bool](button, sel("isEnabled")) {
			t.Error("dismissed feedback still executed a queued action")
		}
		host.close(false)
		// Dispatch through the native target map, never a released button.
		noticeTarget.Send(sel("activateNotice:"), button)
		if calls != 1 || noticeCardsByAction[button] != nil || card.data.Action != nil {
			t.Error("closed feedback retained its action target or captured callback")
		}
	})
}

func TestNoticeActionCallbacksMayChangeOrCloseTheirOwner(t *testing.T) {
	for _, operation := range []string{"update", "dismiss", "close host", "close all"} {
		t.Run(operation, func(t *testing.T) {
			withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
				var handle *NoticeHandle
				calls := 0
				action := NewNoticeAction("Synthetic follow-up", func() {
					calls++
					switch operation {
					case "update":
						handle.Update(Notice{Kind: NoticeSuccess, Title: "Action finished", Duration: -1})
					case "dismiss":
						handle.Dismiss()
					case "close host":
						host.close(false)
					case "close all":
						CloseNotices()
					}
				})
				handle = host.show(Notice{Title: "Follow-up needed", Duration: -1, Action: action}, time.Now())
				card := host.cards[handle.id]
				card.actionButton.Send(sel("performClick:"), objc.ID(0))
				if calls != 1 || card.actionRunning {
					t.Error("synchronous callback did not complete cleanly")
				}
				switch operation {
				case "update":
					if !handle.active || card.data.Kind != NoticeSuccess || card.hasAction() {
						t.Error("action could not synchronously replace its feedback")
					}
				case "dismiss":
					if handle.active || noticeEntry(t, host, handle.id).Status != toast.Ending {
						t.Error("action could not synchronously dismiss its feedback")
					}
				default:
					if !host.closed || noticeCardsByAction[card.actionButton] != nil || handle.active {
						t.Error("action could not synchronously close its owner")
					}
				}
			})
		})
	}
}

func TestNoticeActionRejectsNestedInvocation(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		var card *noticeCard
		calls := 0
		action := NewNoticeAction("Synthetic follow-up", func() {
			calls++
			noticeTarget.Send(sel("activateNotice:"), card.actionButton)
		})
		handle := host.show(Notice{Title: "Follow-up needed", Duration: -1, Action: action}, time.Now())
		card = host.cards[handle.id]
		card.actionButton.Send(sel("performClick:"), objc.ID(0))
		if calls != 1 || card.actionRunning || !handle.active {
			t.Error("nested callback recursion changed the feedback or remained locked")
		}
	})
}

func TestNoticeActionExpiryReleasesNativeTargetsAndMotion(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		handle := host.show(Notice{Kind: NoticeError, Title: "Synthetic permission failure", Duration: 80 * time.Millisecond,
			Action: NewNoticeAction("Synthetic destination", func() { t.Error("unselected action ran automatically") })}, time.Now())
		card := host.cards[handle.id]
		button := card.actionButton
		hover := iconButtonHovers[button]
		button.Send(sel("retain"))
		defer button.Send(sel("release"))
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("unselected action made terminal feedback sticky")
			return
		}
		assertNoticePanelTimerCleanup(t, host, handle, card)
		if noticeCardsByAction[button] != nil || iconButtonHovers[button] != nil || card.data.Action != nil {
			t.Error("expired feedback retained an action target, hover, or callback")
		}
		if _, moving := transitionFrames[hover]; moving || hover.held {
			t.Error("expired action retained its shared transition")
		}
		if button.Send(sel("layer")).Send(sel("animationForKey:"), nsString(noticeActionAnimationKey)) != 0 {
			t.Error("expired action retained its attention animation")
		}
		noticeTarget.Send(sel("activateNotice:"), button)
	})
}

func TestNoticeActionClickPreservesStatusAndRemainingLifetime(t *testing.T) {
	withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
		calls := 0
		handle := host.show(Notice{Kind: NoticeWarning, Title: "Synthetic follow-up", Duration: time.Second,
			Action: NewNoticeAction("Synthetic destination", func() { calls++ })}, time.Now())
		card := host.cards[handle.id]
		if !waitNoticeRunLoop("", time.Second, func() bool { return noticeEntry(t, host, handle.id).Status == toast.Present }) {
			t.Error("feedback never became present")
			return
		}
		waitNoticeRunLoop("", 600*time.Millisecond, func() bool { return !handle.active })
		before := noticeEntry(t, host, handle.id)
		timer := noticeTimer
		card.actionButton.Send(sel("performClick:"), objc.ID(0))
		after := noticeEntry(t, host, handle.id)
		if calls != 1 || !handle.active || before.Value != after.Value || after.Status != toast.Present || noticeTimer != timer {
			t.Error("click implicitly changed feedback, its lifecycle clock, or its state")
			return
		}
		// Its original lifetime has less than 400ms left. A renewed 1s timeout
		// could not enter Ending within this budget.
		if !waitNoticeRunLoop("", 600*time.Millisecond, func() bool { return noticeEntry(t, host, handle.id).Status == toast.Ending }) {
			t.Error("click renewed the original display lifetime")
			return
		}
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("clicked feedback did not complete automatic removal")
			return
		}
		assertNoticePanelTimerCleanup(t, host, handle, card)
	})
}

func TestNoticeActionLoadingStartsItsTimeoutOnlyAtCompletion(t *testing.T) {
	for _, kind := range []NoticeKind{NoticeSuccess, NoticeError} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			withNoticePanelTimerHost(t, func(host *noticeHost, _ objc.ID) {
				calls := 0
				action := NewNoticeAction("Synthetic destination", func() { calls++ })
				handle := host.show(Notice{Kind: NoticeLoading, Title: "Synthetic operation", Duration: time.Millisecond, Action: action}, time.Now())
				card := host.cards[handle.id]
				if !waitNoticeRunLoop("", time.Second, func() bool { return noticeEntry(t, host, handle.id).Status == toast.Present }) {
					t.Error("loading never became present")
					return
				}
				waitNoticeRunLoop("", 150*time.Millisecond, func() bool { return !handle.active })
				if !handle.active || noticeTimer != 0 || card.actionButton != 0 {
					t.Error("loading with a future action became timed or allocated its action")
					return
				}
				handle.Update(Notice{Kind: kind, Title: "Synthetic result", Duration: 300 * time.Millisecond, Action: action})
				card.actionButton.Send(sel("performClick:"), objc.ID(0))
				if calls != 1 || !handle.active || objc.Send[bool](card.actionButton, sel("isHidden")) {
					t.Error("completed operation did not expose its current action")
					return
				}
				if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
					t.Error("loading completion with an action never automatically expired")
					return
				}
				assertNoticePanelTimerCleanup(t, host, handle, card)
			})
		})
	}
}

func TestNoticeActionKeyboardFocusEligibilityControlsAutomaticExpiry(t *testing.T) {
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	var instanceMethod func(objc.Class, objc.SEL) uintptr
	var replaceImplementation func(uintptr, objc.IMP) objc.IMP
	purego.RegisterLibFunc(&instanceMethod, lib, "class_getInstanceMethod")
	purego.RegisterLibFunc(&replaceImplementation, lib, "method_setImplementation")
	withNoticePanelTimerHost(t, func(host *noticeHost, window objc.ID) {
		method := instanceMethod(window.Class(), sel("isKeyWindow"))
		if method == 0 {
			t.Error("window key-focus getter is unavailable")
			return
		}
		// Pretend only this synthetic panel is key. Native responder navigation
		// and timer delivery remain real without stealing the user's app focus.
		previous := replaceImplementation(method, objc.NewIMP(func(self objc.ID, _ objc.SEL) bool {
			return self == window
		}))
		defer replaceImplementation(method, previous)
		field := objc.ID(class("NSSearchField")).Send(sel("new"))
		setFrame(field, 20, 380, 200, 24)
		host.owner.Send(sel("addSubview:"), field)
		field.Send(sel("release"))
		handle := host.show(Notice{Title: "Synthetic keyboard follow-up", Duration: 200 * time.Millisecond,
			Action: NewNoticeAction("Synthetic destination", func() {})}, time.Now())
		card := host.cards[handle.id]
		if objc.Send[bool](card.actionButton, sel("isHidden")) || !objc.Send[bool](card.actionButton, sel("isEnabled")) {
			t.Error("available action is hidden or disabled")
			return
		}
		// AppKit requires querying eligibility before requesting explicit focus.
		// Tab inclusion is a separate native policy, covered by the key-loop tests.
		if objc.Send[bool](card.actionButton, sel("acceptsFirstResponder")) {
			if !objc.Send[bool](window, sel("makeFirstResponder:"), card.actionButton) ||
				window.Send(sel("firstResponder")) != card.actionButton || !host.controlFocused() {
				t.Error("eligible action did not receive explicit native focus")
				return
			}
			if !waitNoticeRunLoop("", time.Second, func() bool { return noticeEntry(t, host, handle.id).Status == toast.Present }) {
				t.Error("focused feedback never completed entry")
				return
			}
			waitNoticeRunLoop("", 400*time.Millisecond, func() bool { return !handle.active })
			if !handle.active || !host.paused() || noticeEntry(t, host, handle.id).Status != toast.Present || noticeTimer == 0 {
				t.Error("active arrow focus consumed its timeout or stopped polling for focus changes")
				return
			}
			if !objc.Send[bool](window, sel("makeFirstResponder:"), field) || host.controlFocused() || host.paused() {
				t.Error("native focus did not leave the action control or resume its lifetime")
				return
			}
		} else {
			if objc.Send[bool](card.actionButton, sel("canBecomeKeyView")) {
				t.Error("action refusing first-responder status remained a key view")
				return
			}
			for _, view := range noticeKeyViewsAfter(field) {
				if view == card.actionButton {
					t.Error("native key loop included an action refusing first-responder status")
					return
				}
			}
			window.Send(sel("selectKeyViewFollowingView:"), field)
			if window.Send(sel("firstResponder")) == card.actionButton {
				t.Error("native Tab navigation entered an action refusing focus")
				return
			}
			// Tab may legitimately reach the close button. Move back to search
			// before asserting that no notice control owns the timeout pause.
			if !objc.Send[bool](window, sel("makeFirstResponder:"), field) || host.controlFocused() || host.paused() {
				t.Error("unfocused feedback unexpectedly paused its lifetime")
				return
			}
			if !waitNoticeRunLoop("", time.Second, func() bool { return noticeEntry(t, host, handle.id).Status == toast.Present }) {
				t.Error("unfocused feedback never completed entry")
				return
			}
			if !handle.active || noticeTimer == 0 || host.controlFocused() || host.paused() {
				t.Error("unfocused feedback did not keep its automatic expiry clock running")
				return
			}
		}
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("unfocused feedback did not automatically expire")
			return
		}
		assertNoticePanelTimerCleanup(t, host, handle, card)
	})
}

func TestNoticeActionHUDDoesNotActivateOrRenewItsLifetime(t *testing.T) {
	withNoticeLiveTimerHost(t, func(host *noticeHost) {
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		keyBefore := app.Send(sel("keyWindow"))
		calls := 0
		handle := host.show(Notice{Title: "Synthetic windowless recovery", Duration: 80 * time.Millisecond,
			Action: NewNoticeAction("Synthetic destination", func() { calls++ })}, time.Now())
		card := host.cards[handle.id]
		card.actionButton.Send(sel("performClick:"), objc.ID(0))
		if calls != 1 || app.Send(sel("keyWindow")) != keyBefore {
			t.Error("HUD action failed or took keyboard focus")
		}
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("HUD action prevented automatic expiry")
			return
		}
		assertNoticeTimerCleanup(t, host, handle)
	})
}

func TestNoticeActionSettingsCommandUsesItsOwnHost(t *testing.T) {
	withNoticePanelTimerHost(t, func(_ *noticeHost, window objc.ID) {
		settings := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer settings.Close()
		window.Send(sel("setContentView:"), settings.view)
		calls := 0
		settings.Command("notice", Notice{Title: "Synthetic settings recovery", Duration: 80 * time.Millisecond,
			Action: NewNoticeAction("Synthetic destination", func() { calls++ })})
		host := settings.notices
		entries := host.manager.Entries()
		if len(entries) != 1 {
			t.Error("settings command did not publish its action to the owning host")
			return
		}
		card := host.cards[entries[0].ID]
		if card == nil || card.view.Send(sel("superview")) != host.stack || host.stack.Send(sel("superview")) != settings.view {
			t.Error("settings action card is attached to a different window")
			return
		}
		card.actionButton.Send(sel("performClick:"), objc.ID(0))
		if calls != 1 {
			t.Error("settings action did not run its callback")
		}
		if !waitNoticeRunLoop("", time.Second, func() bool { return host.manager.Len() == 0 }) {
			t.Error("settings action prevented automatic expiry")
			return
		}
		assertNoticePanelTimerCleanup(t, host, entries[0].Value.handle, card)
	})
}
