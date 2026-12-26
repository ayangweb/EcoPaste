//go:build darwin

package macos

import (
	"sync"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

var (
	dialogTimerOnce   sync.Once
	dialogTimerTarget objc.ID
	dialogTimerFire   func()
)

// registerDialogTimerTarget builds a target that forwards an NSTimer firing
// on the modal run loop to the current test callback, so the modal alert loop
// can be driven and dismissed without a user.
func registerDialogTimerTarget() objc.ID {
	dialogTimerOnce.Do(func() {
		cls, err := objc.RegisterClass("EcoPasteDialogTestTimer", class("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: sel("fire:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) {
				if dialogTimerFire != nil {
					dialogTimerFire()
				}
			}},
		})
		if err != nil {
			panic(err)
		}
		dialogTimerTarget = objc.ID(cls).Send(sel("new"))
	})
	return dialogTimerTarget
}

func scheduleDialogTimer(after float64, fire func()) {
	dialogTimerFire = fire
	timer := objc.ID(class("NSTimer")).Send(sel("timerWithTimeInterval:target:selector:userInfo:repeats:"),
		after, registerDialogTimerTarget(), sel("fire:"), objc.ID(0), false)
	objc.ID(class("NSRunLoop")).Send(sel("mainRunLoop")).
		Send(sel("addTimer:forMode:"), timer, nsString("NSModalPanelRunLoopMode"))
}

// newTestDialogWindow builds a borderless window at frame so dialog
// placement can be checked without chrome.
func newTestDialogWindow(t *testing.T, frame CGRect) objc.ID {
	t.Helper()
	window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		frame, uint64(0), uint64(2), false)
	window.Send(sel("setReleasedWhenClosed:"), false)
	return window
}

func TestCenterDialogOverWindowCentersOnAnchor(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		anchor := newTestDialogWindow(t, CGRect{Origin: CGPoint{X: 200, Y: 200}, Size: CGSize{Width: 480, Height: 420}})
		defer anchor.Send(sel("release"))
		dialog := newTestDialogWindow(t, CGRect{Origin: CGPoint{X: 10, Y: 10}, Size: CGSize{Width: 300, Height: 150}})
		defer dialog.Send(sel("release"))

		centerDialogOverWindow(dialog, anchor)

		got := send[CGRect](dialog, sel("frame"))
		want := CGRect{Origin: CGPoint{X: 290, Y: 335}, Size: CGSize{Width: 300, Height: 150}}
		if got != want {
			t.Fatalf("dialog frame = %+v, want %+v", got, want)
		}
	})
}

func TestPresentPanelAlertCentersOnPanelWindow(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		panel := NewPanel(nil).(*Panel)
		panel.cx = previewTestEmitter(func(string, any) {})
		defer panel.Close()
		window := newPanelFixtureWindow(t, panel, CGRect{Origin: CGPoint{X: 300, Y: 200}, Size: CGSize{Width: 420, Height: 560}})
		defer func() {
			window.Send(sel("orderOut:"), objc.ID(0))
			window.Send(sel("close"))
			window.Send(sel("release"))
		}()
		showPanelFixtureWindow(window)
		panelFrame := send[CGRect](window, sel("frame"))

		alert := newAlert("Title", "Text", i18n.T(i18n.CommonDelete), i18n.T(i18n.CommonCancel))
		defer alert.Send(sel("release"))
		alertWindow, _ := presentPanelAlert(alert)
		defer alertWindow.Send(sel("orderOut:"), objc.ID(0))

		check := func(stage string) {
			t.Helper()
			if level := send[int64](alertWindow, sel("level")); level != alertWindowLevel {
				t.Errorf("%s: alert level = %d, want %d", stage, level, alertWindowLevel)
			}
			frame := send[CGRect](alertWindow, sel("frame"))
			want := cgPoint(presentation.DialogOrigin(panelSize(frame.Size), panelRect(panelFrame), screensBounds()))
			if frame.Origin != want {
				t.Errorf("%s: alert origin = %+v, want %+v", stage, frame.Origin, want)
			}
		}
		check("presented")
		waitNoticeRunLoop("NSModalPanelRunLoopMode", 120*time.Millisecond, func() bool { return false })
		check("steady")
	})
}

func TestPresentSettingsAlertCentersOnSettingsWindow(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		view, _ := newTestSettingsView(t)
		anchor := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Origin: CGPoint{X: 100, Y: 100}, Size: CGSize{Width: 480, Height: 420}}, uint64(1), uint64(2), false)
		anchor.Send(sel("setReleasedWhenClosed:"), false)
		defer func() {
			anchor.Send(sel("orderOut:"), objc.ID(0))
			anchor.Send(sel("close"))
			anchor.Send(sel("release"))
		}()
		anchor.Send(sel("setContentView:"), view.view)
		anchor.Send(sel("orderFront:"), objc.ID(0))
		if got := visibleSettingsWindow(); got != anchor {
			t.Fatal("visible settings window was not found")
		}
		anchorFrame := send[CGRect](anchor, sel("frame"))

		alert := newAlert("Title", "Text", i18n.T(i18n.CommonConfirm), i18n.T(i18n.CommonCancel))
		defer alert.Send(sel("release"))
		alertWindow, _ := presentSettingsAlert(alert, anchor)
		if alertWindow == 0 {
			t.Fatal("settings alert has no window")
		}
		defer alertWindow.Send(sel("orderOut:"), objc.ID(0))

		check := func(stage string) {
			t.Helper()
			if level := send[int64](alertWindow, sel("level")); level != alertWindowLevel {
				t.Errorf("%s: alert level = %d, want %d", stage, level, alertWindowLevel)
			}
			frame := send[CGRect](alertWindow, sel("frame"))
			want := cgPoint(presentation.DialogOrigin(panelSize(frame.Size), panelRect(anchorFrame), screensBounds()))
			if frame.Origin != want {
				t.Errorf("%s: alert origin = %+v, want %+v", stage, frame.Origin, want)
			}
		}
		check("presented")
		waitNoticeRunLoop("NSModalPanelRunLoopMode", 120*time.Millisecond, func() bool { return false })
		check("steady")
		if !send[bool](alertWindow, sel("isVisible")) {
			t.Error("settings alert is not visible")
		}
	})
}

// TestObserveAlertLevelRestoresAnchorSynchronously pins the fix for AppKit
// resetting the alert window level during modal startup: the observer must
// restore the anchored level and origin synchronously inside the level change,
// before a frame can be displayed at the lower modal panel level.
func TestObserveAlertLevelRestoresAnchorSynchronously(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		panel := NewPanel(nil).(*Panel)
		panel.cx = previewTestEmitter(func(string, any) {})
		defer panel.Close()
		window := newPanelFixtureWindow(t, panel, CGRect{Origin: CGPoint{X: 300, Y: 200}, Size: CGSize{Width: 420, Height: 560}})
		defer func() {
			window.Send(sel("orderOut:"), objc.ID(0))
			window.Send(sel("close"))
			window.Send(sel("release"))
		}()
		showPanelFixtureWindow(window)
		panelFrame := send[CGRect](window, sel("frame"))

		alert := newAlert("Title", "Text", i18n.T(i18n.CommonDelete), i18n.T(i18n.CommonCancel))
		defer alert.Send(sel("release"))
		alertWindow, reapply := presentPanelAlert(alert)
		defer alertWindow.Send(sel("orderOut:"), objc.ID(0))

		stop := observeAlertLevel(alertWindow, reapply)
		defer stop()

		// NSModalPanelWindowLevel, as AppKit sets when the modal session starts.
		alertWindow.Send(sel("setLevel:"), int64(8))
		if level := send[int64](alertWindow, sel("level")); level != alertWindowLevel {
			t.Errorf("alert level after AppKit reset = %d, want %d", level, alertWindowLevel)
		}
		frame := send[CGRect](alertWindow, sel("frame"))
		want := cgPoint(presentation.DialogOrigin(panelSize(frame.Size), panelRect(panelFrame), screensBounds()))
		if frame.Origin != want {
			t.Errorf("alert origin after AppKit reset = %+v, want %+v", frame.Origin, want)
		}
	})
}

// TestRunPanelAlertPresentsAnchoredAcrossRepeatedOpens checks that every
// open, starting with the first, already holds the anchored level and position
// at 20ms into the modal session; waiting for a delayed elevate timer would
// still read the lower AppKit modal level here.
func TestRunPanelAlertPresentsAnchoredAcrossRepeatedOpens(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		defer func() { dialogTimerFire = nil }()

		panel := NewPanel(nil).(*Panel)
		panel.cx = previewTestEmitter(func(string, any) {})
		defer panel.Close()
		window := newPanelFixtureWindow(t, panel, CGRect{Origin: CGPoint{X: 300, Y: 200}, Size: CGSize{Width: 420, Height: 560}})
		defer func() {
			window.Send(sel("orderOut:"), objc.ID(0))
			window.Send(sel("close"))
			window.Send(sel("release"))
		}()
		showPanelFixtureWindow(window)
		panelFrame := send[CGRect](window, sel("frame"))

		for round := 1; round <= 3; round++ {
			alert := newAlert("Title", "Text", i18n.T(i18n.CommonDelete), i18n.T(i18n.CommonCancel))
			alertWindow := send[objc.ID](alert, sel("window"))
			var level int64
			var origin CGPoint
			scheduleDialogTimer(0.02, func() {
				level = send[int64](alertWindow, sel("level"))
				origin = send[CGRect](alertWindow, sel("frame")).Origin
				buttons := send[objc.ID](alert, sel("buttons"))
				cancel := send[objc.ID](buttons, sel("objectAtIndex:"), uint64(1))
				cancel.Send(sel("performClick:"), objc.ID(0))
			})
			response := runPanelAlert(alert)
			frame := send[CGRect](alertWindow, sel("frame"))
			alert.Send(sel("release"))
			if response != 1001 {
				t.Fatalf("round %d: response = %d, want 1001", round, response)
			}
			if level != alertWindowLevel {
				t.Errorf("round %d: alert level 20ms into modal session = %d, want %d", round, level, alertWindowLevel)
			}
			want := cgPoint(presentation.DialogOrigin(panelSize(frame.Size), panelRect(panelFrame), screensBounds()))
			if origin != want {
				t.Errorf("round %d: alert origin 20ms into modal session = %+v, want %+v", round, origin, want)
			}
			if round == 1 {
				// Hide and show the anchor again, then reopen on the same panel.
				window.Send(sel("orderOut:"), objc.ID(0))
				showPanelFixtureWindow(window)
			}
		}
	})
}
