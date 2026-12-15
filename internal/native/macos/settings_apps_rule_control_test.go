//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ebitengine/purego/objc"
)

func TestSettingsSourceAppRuleControlUsesPopupSurface(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		view, _ := newTestSettingsView(t)
		apps := settingsAppsReconcileFixture()
		view.applyApps(presentation.SettingsValues{Apps: apps})
		rightEdge := settingsContentWidth - settingsRowInset
		for index, row := range view.appsRowViews {
			if class := row.control.Send(sel("class")); class != objc.ID(settingsAppRuleControlClass) {
				t.Errorf("row %d control is not the select-style rule control", index)
			}
			if settingsButtons[row.control] != nil {
				t.Errorf("row %d control still uses the capsule button style", index)
			}
			if settingsPopupHovers[row.control] == nil {
				t.Errorf("row %d control has no shared hover transition", index)
			}
			summary, _ := settingsAppModeText(apps[index].Mode)
			frame := send[CGRect](row.control, sel("frame"))
			if frame.Size.Height != settingsPopupHeight {
				t.Errorf("row %d height = %v, want %v", index, frame.Size.Height, settingsPopupHeight)
			}
			if width := settingsPopupWidth(summary); frame.Size.Width != width {
				t.Errorf("row %d width = %v, want %v", index, frame.Size.Width, width)
			}
			if frame.Origin.X+frame.Size.Width != rightEdge {
				t.Errorf("row %d right edge = %v, want %v", index, frame.Origin.X+frame.Size.Width, rightEdge)
			}
		}
	})
}

func TestSettingsSourceAppRuleControlTracksSummaryWidth(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		view, _ := newTestSettingsView(t)
		apps := settingsAppsReconcileFixture()
		view.applyApps(presentation.SettingsValues{Apps: apps})
		row := view.appsRowViews[1]
		apps[1].Mode = sourceapp.ModeCopyPlain | sourceapp.ModeSkipSensitive | sourceapp.ModePastePlain
		view.applyApps(presentation.SettingsValues{Apps: apps})
		summary, _ := settingsAppModeText(apps[1].Mode)
		frame := send[CGRect](row.control, sel("frame"))
		if width := settingsPopupWidth(summary); frame.Size.Width != width {
			t.Errorf("updated width = %v, want %v", frame.Size.Width, width)
		}
		if rightEdge := settingsContentWidth - settingsRowInset; frame.Origin.X+frame.Size.Width != rightEdge {
			t.Errorf("updated right edge = %v, want %v", frame.Origin.X+frame.Size.Width, rightEdge)
		}
	})
}

func TestSettingsSourceAppRuleControlKeepsHoverAndPressedFeedback(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		view, _ := newTestSettingsView(t)
		view.applyApps(presentation.SettingsValues{Apps: settingsAppsReconcileFixture()})
		control := view.appsRowViews[0].control
		hover := settingsPopupHovers[control]
		control.Send(sel("mouseEntered:"), objc.ID(0))
		if hover.target != 1 {
			t.Errorf("hover target = %v, want 1", hover.target)
		}
		control.Send(sel("mouseExited:"), objc.ID(0))
		if hover.target != 0 {
			t.Errorf("hover target = %v, want 0", hover.target)
		}
		control.Send(sel("highlight:"), true)
		if !settingsButtonPressed(control) {
			t.Error("pressed state did not reach the shared select surface")
		}
		control.Send(sel("highlight:"), false)
		if settingsButtonPressed(control) {
			t.Error("pressed state did not clear")
		}
	})
}
