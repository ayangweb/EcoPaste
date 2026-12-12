//go:build darwin

package macos

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

// These fixtures keep the owner detached from a window. No real timer runs,
// and tests can advance the lifecycle clock without changing desktop focus.
func withNoticeHost(t *testing.T, width, height, inset float64, run func(*noticeHost)) {
	t.Helper()
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		owner := objc.ID(class("NSView")).Send(sel("new"))
		setFrame(owner, 0, 0, width, height)
		host := newNoticeHost(owner, inset)
		defer func() {
			host.close(false)
			owner.Send(sel("release"))
			pool.Send(sel("drain"))
		}()
		run(host)
	})
}

func noticeEntry(t *testing.T, host *noticeHost, id uint64) toast.Entry[uint64, *noticeRecord] {
	t.Helper()
	for _, entry := range host.manager.Entries() {
		if entry.ID == id {
			return entry
		}
	}
	t.Errorf("notice %d is missing", id)
	return toast.Entry[uint64, *noticeRecord]{}
}

func TestNoticeRepeatedFeedbackMergesAndKeepsLatestHandle(t *testing.T) {
	withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
		now := time.Now()
		first := host.show(Notice{Kind: NoticeError, Title: "Unable to save", Message: "Try again"}, now)
		card := host.cards[first.id]
		record := noticeEntry(t, host, first.id).Value
		second := host.show(Notice{Kind: NoticeError, Title: "Unable to save", Message: "Try again"}, now.Add(time.Second))
		if host.manager.Len() != 1 || first.id != second.id || host.cards[second.id] != card {
			t.Error("repeated feedback added another card instead of updating in place")
		}
		if first.active || !second.active || noticeEntry(t, host, second.id).Value != record {
			t.Error("repeat did not preserve its record and supersede its handle")
		}
		first.Update(Notice{Kind: NoticeSuccess, Title: "Stale completion"})
		first.Dismiss()
		entry := noticeEntry(t, host, second.id)
		if entry.Status == toast.Ending || entry.Value.content.Title != "Unable to save" || !second.active {
			t.Error("superseded handle changed or dismissed the latest notice")
		}
	})
}

func TestNoticeExplicitIDPreventsStaleOperationCompletion(t *testing.T) {
	withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
		now := time.Now()
		first := host.show(Notice{ID: "export", Kind: NoticeLoading, Title: "First export"}, now)
		second := host.show(Notice{ID: "export", Kind: NoticeLoading, Title: "Second export"}, now.Add(time.Second))
		first.Update(Notice{Kind: NoticeError, Title: "First failed"})
		first.Dismiss()
		entry := noticeEntry(t, host, second.id)
		if entry.Value.content.Title != "Second export" || entry.Status == toast.Ending || !second.active {
			t.Error("an old same-ID operation replaced or dismissed the newer operation")
		}
	})
}

func TestNoticeLoadingUpdatesInPlaceAndDismissalStaysFinal(t *testing.T) {
	withNoticeMotionPreferences(t, func(t *testing.T) {
		withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
			now := time.Now()
			handle := host.show(Notice{Kind: NoticeLoading, Title: "Exporting", Duration: time.Millisecond}, now)
			card := host.cards[handle.id]
			host.manager.Advance(now.Add(time.Hour), false)
			host.manager.Advance(now.Add(2*time.Hour), false)
			if entry := noticeEntry(t, host, handle.id); entry.Status != toast.Present {
				t.Error("loading notice expired despite its sticky policy")
			}
			host.update(handle, Notice{Kind: NoticeSuccess, Title: "Exported"}, now.Add(2*time.Hour))
			if host.manager.Len() != 1 || host.cards[handle.id] != card || card.data.Kind != NoticeSuccess || card.icon == nil {
				t.Error("loading completion did not reuse the card and replace the spinner with an icon")
			}
			handle.Dismiss()
			handle.Update(Notice{Kind: NoticeError, Title: "Late result"})
			assertNoticeDismissed(t, host, handle, NoticeSuccess, "Exported")
		})
	})
}

func TestNoticeNativeCloseButtonDismissesWithoutRevival(t *testing.T) {
	withNoticeMotionPreferences(t, func(t *testing.T) {
		withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
			handle := host.show(Notice{Kind: NoticeInfo, Title: "Operation complete"}, time.Now())
			card := host.cards[handle.id]
			card.closeButton.Send(sel("performClick:"), objc.ID(0))
			handle.Update(Notice{Kind: NoticeSuccess, Title: "Finished after close"})
			assertNoticeDismissed(t, host, handle, NoticeInfo, "Operation complete")
		})
	})
}

func TestNoticeQueueIsBoundedAndWaitingMessagesKeepTheirLifetime(t *testing.T) {
	withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
		now := time.Now()
		var visible []*NoticeHandle
		for index := range noticeVisibleLimit {
			visible = append(visible, host.show(Notice{ID: fmt.Sprintf("visible-%d", index),
				Title: fmt.Sprintf("Visible %d", index), Duration: time.Second}, now))
		}
		waiting := host.show(Notice{ID: "waiting", Title: "Waiting", Duration: time.Second}, now)
		if len(host.cards) != noticeVisibleLimit || host.manager.Waiting() != 1 || host.cards[waiting.id] != nil {
			t.Error("queue did not preserve its visible-card limit and waiting entry")
		}
		host.advancePaused(now.Add(10*time.Second), true)
		host.advancePaused(now.Add(20*time.Second), true)
		for _, handle := range visible {
			host.manager.Dismiss(handle.id, now.Add(20*time.Second))
		}
		host.advancePaused(now.Add(20*time.Second+noticeMotionTime), false)
		entry := noticeEntry(t, host, waiting.id)
		if entry.Status == toast.Ending || host.cards[waiting.id] == nil {
			t.Error("message expired while it was waiting or paused")
		}
		for index := range 80 {
			host.show(Notice{ID: fmt.Sprintf("queued-%d", index), Title: fmt.Sprintf("Queued %d", index)}, now)
			if host.manager.Len() > noticeQueueLimit {
				t.Errorf("queue grew to %d, above cap %d", host.manager.Len(), noticeQueueLimit)
				break
			}
		}
		if len(host.cards) > noticeVisibleLimit {
			t.Errorf("visible cards = %d, want at most %d after exits settle", len(host.cards), noticeVisibleLimit)
		}
	})
}

func TestNoticeLongContentFitsOwnerAndPreservesFooterInset(t *testing.T) {
	for _, width := range []float64{320, 400, 480} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			withNoticeHost(t, width, 440, 38, func(host *noticeHost) {
				handle := host.show(Notice{Kind: NoticeWarning, Title: strings.Repeat("较长的操作标题", 12),
					Message: strings.Repeat("This is a longer explanation with wrapping. ", 24)}, time.Now())
				card := host.cards[handle.id]
				frame := card.frame
				if frame.Origin.Y != 38 || frame.Origin.X < noticeMargin || frame.Origin.X+frame.Size.Width > width-noticeMargin {
					t.Errorf("notice frame %+v does not preserve margins and footer inset", frame)
				}
				if frame.Size.Height > 112 || frame.Size.Height < 48 {
					t.Errorf("long notice height = %v, want bounded content", frame.Size.Height)
				}
				for name, label := range map[string]objc.ID{"title": card.title, "message": card.message} {
					labelFrame := objc.Send[CGRect](label, sel("frame"))
					if labelFrame.Origin.X < 0 || labelFrame.Origin.Y < 0 || labelFrame.Origin.X+labelFrame.Size.Width > frame.Size.Width ||
						labelFrame.Origin.Y+labelFrame.Size.Height > frame.Size.Height {
						t.Errorf("%s frame %+v escapes card %+v", name, labelFrame, frame)
					}
				}
				if tooltip := goString(card.view.Send(sel("toolTip"))); !strings.Contains(tooltip, card.data.Message) {
					t.Error("bounded notice lost the full explanation from its native tooltip")
				}
			})
		})
	}
}

func TestNoticeSettingsHostUsesTheNativeRootBottom(t *testing.T) {
	onMain(func() {
		settings := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer settings.Close()
		setFrame(settings.view, 0, 0, settingsWidth, 340)
		settings.Command("notice", Notice{Kind: NoticeError, Title: "Settings could not be saved"})
		if objc.Send[bool](settings.view, sel("isFlipped")) {
			t.Error("settings notice host unexpectedly uses its flipped document's coordinates")
		}
		for _, card := range settings.notices.cards {
			if card.frame.Origin.Y != noticeMargin {
				t.Errorf("settings card is %v from the bottom, want %v", card.frame.Origin.Y, noticeMargin)
			}
			if card.view.Send(sel("superview")) != settings.notices.stack ||
				settings.notices.stack.Send(sel("superview")) != settings.view {
				t.Error("settings stack is not attached to the stationary native root")
			}
		}
	})
}

func TestNoticeShortHostQueuesCardsThatWouldCoverItsTop(t *testing.T) {
	withNoticeHost(t, 320, 200, 38, func(host *noticeHost) {
		for index := range noticeVisibleLimit + 1 {
			host.show(Notice{ID: fmt.Sprintf("tall-%d", index), Kind: NoticeWarning,
				Title: strings.Repeat("Long title ", 15), Message: strings.Repeat("Long explanation. ", 40)}, time.Now())
		}
		for _, card := range host.cards {
			if card.frame.Origin.Y+card.frame.Size.Height > 200-noticeMargin {
				t.Errorf("short host shows a card above its safe top: %+v", card.frame)
			}
		}
		if host.manager.Waiting() == 0 {
			t.Error("short host did not queue overflowing cards")
		}
	})
}

func TestNoticeOwnerCloseReleasesNativeChildrenAndTransitions(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		owner := objc.ID(class("NSView")).Send(sel("new"))
		setFrame(owner, 0, 0, 400, 440)
		host := newNoticeHost(owner, 38)
		handle := host.show(Notice{Kind: NoticeLoading, Title: "Working"}, time.Now())
		card := host.cards[handle.id]
		spinner, closeButton, view, stack := card.spinner, card.closeButton, card.view, host.stack
		spinner.Send(sel("retain"))
		closeButton.Send(sel("retain"))
		stack.Send(sel("retain"))
		card.appearance.setTarget(0.2)
		card.contentFade.setTarget(0.4)
		card.positioning.setTarget(0.6)
		card.reveal.setTarget(0.3)
		host.close(false)
		owner.Send(sel("release"))
		pool.Send(sel("drain"))
		if host.manager.Len() != 0 || len(host.cards) != 0 || handle.active || handle.host != nil {
			t.Error("closed host retained messages or an active operation handle")
		}
		if noticeCardsByView[view] != nil || noticeCardsByClose[closeButton] != nil || iconButtonHovers[closeButton] != nil {
			t.Error("closed host left native targets or hover state registered")
		}
		for _, transition := range []*transition{card.appearance, card.contentFade, card.positioning, card.reveal} {
			if _, exists := transitionFrames[transition]; exists || transition.held {
				t.Error("closed host left a transition retaining its native view")
			}
		}
		if stack.Send(sel("superview")) != 0 {
			t.Error("closed host left its stack attached to the owner")
		}
		for name, child := range map[string]objc.ID{"spinner": spinner, "close": closeButton, "stack": stack} {
			if count := objc.Send[uint](child, sel("retainCount")); count != 1 {
				t.Errorf("%s has %d retains after owner close, want only test reference", name, count)
			}
			child.Send(sel("release"))
		}
	})
}

func TestNoticeClosedOwnerCompletionUsesNonactivatingHUD(t *testing.T) {
	withNoticeMotionPreferences(t, func(t *testing.T) {
		onMain(func() {
			defer CloseNotices()
			owner := objc.ID(class("NSView")).Send(sel("new"))
			setFrame(owner, 0, 0, 400, 440)
			host := newNoticeHost(owner, 38)
			handle := host.show(Notice{Kind: NoticeLoading, Title: "Working"}, time.Now())
			host.close(true)
			owner.Send(sel("release"))
			app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
			keyBefore := app.Send(sel("keyWindow"))
			handle.Update(Notice{Kind: NoticeSuccess, Title: "Finished"})
			if handle.host != noticeHUDHost || noticeHUDHost == nil || noticeHUD == 0 || !noticeHUDHost.visible() {
				t.Error("completion after owner close did not appear in the HUD")
				return
			}
			if objc.Send[bool](noticeHUD, sel("canBecomeKeyWindow")) || objc.Send[bool](noticeHUD, sel("canBecomeMainWindow")) ||
				app.Send(sel("keyWindow")) != keyBefore {
				t.Error("HUD can steal focus or changed the key window")
			}
			if noticeHUDHost.paused() {
				t.Error("non-key HUD incorrectly pauses its timer because it cannot become key")
			}
			noticeHUDHost.stack.Send(sel("mouseEntered:"), objc.ID(0))
			if !noticeHUDHost.paused() {
				t.Error("hover does not pause the HUD notice")
			}
			noticeHUDHost.stack.Send(sel("mouseExited:"), objc.ID(0))
			handle.Dismiss()
			handle.Update(Notice{Kind: NoticeError, Title: "Late result"})
			assertNoticeDismissed(t, noticeHUDHost, handle, NoticeSuccess, "Finished")
		})
	})
}

func TestNoticeHiddenOwnerCompletionMovesOnlyItsOwnHandleToHUD(t *testing.T) {
	onMain(func() {
		defer CloseNotices()
		owner := objc.ID(class("NSView")).Send(sel("new"))
		setFrame(owner, 0, 0, 400, 440)
		host := newNoticeHost(owner, 38)
		first := host.show(Notice{Kind: NoticeLoading, Title: "First task"}, time.Now())
		second := host.show(Notice{Kind: NoticeLoading, Title: "Second task"}, time.Now())
		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: 400, Height: 440}}, uint64(1), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		window.Send(sel("setContentView:"), owner)
		defer func() {
			host.close(false)
			window.Send(sel("close"))
			window.Send(sel("release"))
			owner.Send(sel("release"))
		}()
		if host.visible() || !host.paused() {
			t.Error("hidden owner's notice clock is not paused")
		}
		first.Update(Notice{Kind: NoticeSuccess, Title: "First finished"})
		if first.host != noticeHUDHost || second.host != host || !second.active {
			t.Error("completion moved an unrelated task or lost its own fallback route")
		}
		if record, ok := host.manager.Get(second.id); !ok || record.content.Title != "Second task" {
			t.Error("moving one task's completion changed another task in the hidden window")
		}
		if entry := noticeEntry(t, noticeHUDHost, first.id); entry.Value.content.Title != "First finished" {
			t.Error("HUD did not receive the completed task")
		}
	})
}

// Set ECOPASTE_NOTICE_SNAPSHOTS to a temporary directory to render synthetic
// feedback without reading the clipboard, user settings or production data.
// AppKit's bitmap redraw can omit compositor-only material effects.
func TestNoticeSnapshots(t *testing.T) {
	directory := os.Getenv("ECOPASTE_NOTICE_SNAPSHOTS")
	if directory == "" {
		t.Skip("set ECOPASTE_NOTICE_SNAPSHOTS to inspect native feedback snapshots")
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		owner := objc.ID(class("NSView")).Send(sel("new"))
		setFrame(owner, 0, 0, 400, 280)
		owner.Send(sel("setWantsLayer:"), true)
		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Origin: CGPoint{X: 80, Y: 100}, Size: CGSize{Width: 400, Height: 280}}, uint64(1), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		window.Send(sel("setContentView:"), owner)
		defer func() {
			window.Send(sel("close"))
			window.Send(sel("release"))
			owner.Send(sel("release"))
		}()
		for _, theme := range []struct{ name, appearance string }{{"light", "NSAppearanceNameAqua"}, {"dark", "NSAppearanceNameDarkAqua"}} {
			window.Send(sel("setAppearance:"), namedAppearance(theme.appearance))
			owner.Send(sel("layer")).Send(sel("setBackgroundColor:"),
				objc.ID(classNSColor).Send(sel("windowBackgroundColor")).Send(sel("CGColor")))
			for index, pair := range [][2]Notice{
				{{Kind: NoticeSuccess, Title: "Copied to clipboard", Message: "Ready to paste into another application."},
					{Kind: NoticeError, Title: "Unable to save settings", Message: "Your previous settings are still in use. Try again."}},
				{{Kind: NoticeWarning, Title: "Backup merged, settings not applied", Message: "The clipboard history was restored successfully."},
					{Kind: NoticeInfo, Title: "Storage usage", Message: "History 12.8 MB · Resources 46.2 MB\nTotal 59 MB"}},
				{{Kind: NoticeLoading, Title: "Exporting backup…", Message: "Keep EcoPaste open until the export finishes."},
					{Kind: NoticeSuccess, Title: "备注已保存", Message: "成功、错误、警告、信息和加载状态保持统一的原生视觉。"}},
				{{Kind: NoticeError, Title: "操作未完成", Message: "需要开启辅助功能权限才能自动粘贴",
					Action: NewNoticeAction("打开辅助功能设置", func() {})},
					{Kind: NoticeInfo, Title: "Review the completed export", Message: "Open its folder to continue.",
						Action: NewNoticeAction("Show in Finder", func() {})}},
			} {
				host := newNoticeHost(owner, 38)
				window.Send(sel("orderFront:"), objc.ID(0))
				for _, message := range pair {
					host.show(message, time.Now())
				}
				for _, expanded := range []bool{false, true} {
					host.hoverStack(expanded, time.Now())
					for _, card := range host.cards {
						card.appearance.snap(1)
						card.positioning.snap(1)
						card.contentFade.snap(1)
						card.reveal.snap(card.reveal.target)
					}
					until := objc.ID(class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.15)
					objc.ID(class("NSRunLoop")).Send(sel("currentRunLoop")).Send(sel("runUntilDate:"), until)
					owner.Send(sel("displayIfNeeded"))
					rect := bounds(owner)
					bitmap := owner.Send(sel("bitmapImageRepForCachingDisplayInRect:"), rect)
					owner.Send(sel("cacheDisplayInRect:toBitmapImageRep:"), rect, bitmap)
					data := bitmap.Send(sel("representationUsingType:properties:"), uint64(4),
						objc.ID(class("NSDictionary")).Send(sel("dictionary")))
					path := filepath.Join(directory, fmt.Sprintf("notice-%s-%d-expanded-%v.png", theme.name, index+1, expanded))
					if data == 0 || !objc.Send[bool](data, sel("writeToFile:atomically:"), nsString(path), true) {
						t.Errorf("could not write native notice snapshot %s", path)
					}
				}
				host.close(false)
			}
		}
	})
}
