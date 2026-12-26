//go:build darwin

package macos

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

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
		alertWindow := presentPanelAlert(alert)
		defer alertWindow.Send(sel("orderOut:"), objc.ID(0))

		check := func(stage string) {
			t.Helper()
			if level := send[int64](alertWindow, sel("level")); level != 1000 {
				t.Errorf("%s: alert level = %d, want 1000", stage, level)
			}
			frame := send[CGRect](alertWindow, sel("frame"))
			want := cgPoint(presentation.DialogOrigin(panelSize(frame.Size), panelRect(panelFrame), screensBounds()))
			if frame.Origin != want {
				t.Errorf("%s: alert origin = %+v, want %+v", stage, frame.Origin, want)
			}
		}
		check("presented")
		waitNoticeRunLoop("NSModalPanelRunLoopMode", 150*time.Millisecond, func() bool { return false })
		check("elevated")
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
		alertWindow := presentSettingsAlert(alert, anchor)
		if alertWindow == 0 {
			t.Fatal("settings alert has no window")
		}
		defer alertWindow.Send(sel("orderOut:"), objc.ID(0))

		check := func(stage string) {
			t.Helper()
			if level := send[int64](alertWindow, sel("level")); level != 1000 {
				t.Errorf("%s: alert level = %d, want 1000", stage, level)
			}
			frame := send[CGRect](alertWindow, sel("frame"))
			want := cgPoint(presentation.DialogOrigin(panelSize(frame.Size), panelRect(anchorFrame), screensBounds()))
			if frame.Origin != want {
				t.Errorf("%s: alert origin = %+v, want %+v", stage, frame.Origin, want)
			}
		}
		check("presented")

		// The elevation timer re-raises and re-centers the alert once the
		// modal session starts; pumping the modal run loop lets it fire here.
		waitNoticeRunLoop("NSModalPanelRunLoopMode", 150*time.Millisecond, func() bool { return false })
		check("elevated")
		if !send[bool](alertWindow, sel("isVisible")) {
			t.Error("settings alert is not visible")
		}
	})
}
