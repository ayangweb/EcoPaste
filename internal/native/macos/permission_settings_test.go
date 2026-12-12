//go:build darwin

package macos

import (
	"slices"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/core"
)

func TestPermissionSettingsButtonsForwardRequestsAndReleaseOwners(t *testing.T) {
	onMain(func() {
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

func TestPermissionStateUpdatesVisibleSettingsWithoutCollapsingUnknown(t *testing.T) {
	onMain(func() {
		before := PermissionStatuses()
		defer SetPermissionState(before)
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.selectTab("system")
		for _, status := range []core.PermissionStatus{
			core.PermissionUnknown, core.PermissionUnavailable, core.PermissionDenied,
			core.PermissionGranted, core.PermissionLimited,
		} {
			SetPermissionState(PermissionState{Accessibility: status, FullDiskAccess: status})
			for _, label := range []objc.ID{view.accessibilityStatus, view.fullDiskStatus} {
				if got, want := goString(label.Send(sel("stringValue"))), permissionText(status); got != want {
					t.Errorf("status %v rendered %q, want %q", status, got, want)
				}
			}
		}
	})
}
