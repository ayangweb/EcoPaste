//go:build darwin

package macos

import (
	"math"
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/core"
)

func TestPermissionSettingsButtonsForwardRequestsAndReleaseOwners(t *testing.T) {
	onMain(func() {
		before := PermissionStatuses()
		defer SetPermissionState(before)
		SetPermissionState(PermissionState{
			Accessibility: core.PermissionDenied, FullDiskAccess: core.PermissionDenied,
		})
		var requested []core.Permission
		view := newSettings(settingsEmitterFunc(func(name string, data any) {
			if name == "requestPermission" {
				requested = append(requested, data.(core.Permission))
			}
		}))
		defer view.Close()
		var buttons []objc.ID
		for _, test := range []struct {
			action     string
			permission core.Permission
		}{
			{"accessibilityPermissionPressed:", core.PermissionAccessibility},
			{"fullDiskAccessPermissionPressed:", core.PermissionFullDiskAccess},
		} {
			var button objc.ID
			for control, owner := range settingsViews {
				if owner == view && control.Send(sel("action")) == objc.ID(sel(test.action)) {
					button = control
					break
				}
			}
			if button == 0 {
				t.Fatalf("permission action %q has no owned button", test.action)
			}
			buttons = append(buttons, button)
			button.Send(sel("performClick:"), objc.ID(0))
			if !slices.Equal(requested, []core.Permission{test.permission}) {
				t.Fatalf("%s forwarded %v", test.action, requested)
			}
			requested = nil
		}
		view.Close()
		for _, button := range buttons {
			if settingsViews[button] != nil {
				t.Error("closed settings retained a permission button owner")
			}
		}
	})
}

func TestPermissionPillsAnchorToTrailingEdge(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		wantRight := settingsContentX + settingsContentWidth - settingsRowInset
		for index, control := range []objc.ID{view.accessibilityStatus, view.fullDiskStatus} {
			pill := permissionPills[control]
			if pill == nil {
				t.Fatal("permission pill is not registered")
			}
			frame := send[CGRect](pill.container, sel("frame"))
			if frame.Size.Width <= 0 {
				t.Errorf("pill %d width = %v", index, frame.Size.Width)
			}
			if right := frame.Origin.X + frame.Size.Width; math.Abs(right-wantRight) > 0.5 {
				t.Errorf("pill %d right edge = %v, want %v", index, right, wantRight)
			}
		}
	})
}

func TestGrantedPermissionPillIsReadOnly(t *testing.T) {
	onMain(func() {
		before := PermissionStatuses()
		defer SetPermissionState(before)
		SetPermissionState(PermissionState{
			Accessibility: core.PermissionDenied, FullDiskAccess: core.PermissionDenied,
		})
		var requested []core.Permission
		view := newSettings(settingsEmitterFunc(func(name string, data any) {
			if name == "requestPermission" {
				requested = append(requested, data.(core.Permission))
			}
		}))
		defer view.Close()
		pill := permissionPills[view.accessibilityStatus]

		view.setPermissionStatus(view.accessibilityStatus, core.PermissionGranted)
		if !pill.readOnly {
			t.Fatal("granted pill is still interactive")
		}
		if target := send[objc.ID](pill.button, sel("target")); target != 0 {
			t.Errorf("granted pill target = %v, want none", target)
		}
		if action := send[objc.ID](pill.button, sel("action")); action != 0 {
			t.Errorf("granted pill action = %v, want none", action)
		}
		pill.button.Send(sel("performClick:"), objc.ID(0))
		if len(requested) != 0 {
			t.Errorf("granted pill dispatched %v", requested)
		}

		// A hover that started before the grant must not leave the pressed or
		// hover fill behind.
		pill.hover.setTarget(1)
		pill.pressed = true
		view.setPermissionStatus(view.accessibilityStatus, core.PermissionGranted)
		if pill.hover.target != 0 || pill.hover.value != 0 || pill.pressed {
			t.Errorf("read-only pill kept hover=%v value=%v pressed=%v",
				pill.hover.target, pill.hover.value, pill.pressed)
		}

		view.setPermissionStatus(view.accessibilityStatus, core.PermissionDenied)
		if pill.readOnly {
			t.Fatal("denied pill stayed read-only")
		}
		if target := send[objc.ID](pill.button, sel("target")); target != settingsTarget {
			t.Errorf("denied pill target = %v, want settings target", target)
		}
		if action := send[objc.ID](pill.button, sel("action")); action != objc.ID(sel("accessibilityPermissionPressed:")) {
			t.Errorf("denied pill action = %v", action)
		}
	})
}

func TestPermissionStateUpdatesVisibleSettingsWithoutCollapsingUnknown(t *testing.T) {
	onMain(func() {
		before := PermissionStatuses()
		defer SetPermissionState(before)
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.selectTab("general")
		for _, status := range []core.PermissionStatus{
			core.PermissionUnknown, core.PermissionUnavailable, core.PermissionDenied,
			core.PermissionGranted, core.PermissionLimited,
		} {
			SetPermissionState(PermissionState{Accessibility: status, FullDiskAccess: status})
			want := i18n.T(i18n.SettingsAuthorize)
			if status == core.PermissionGranted {
				want = permissionText(status)
			}
			for _, pill := range []objc.ID{view.accessibilityStatus, view.fullDiskStatus} {
				if got := permissionPillTitleText(pill); got != want {
					t.Errorf("status %v rendered %q, want %q", status, got, want)
				}
			}
		}
	})
}
