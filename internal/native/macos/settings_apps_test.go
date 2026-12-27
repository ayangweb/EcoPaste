//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ebitengine/purego/objc"
)

func TestSettingsClipboardTabDrawsSourceAppButtons(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		view, _ := newTestSettingsView(t)
		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Origin: CGPoint{X: 100, Y: 100}, Size: CGSize{Width: settingsWidth, Height: 650}},
			uint64(1), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		defer window.Send(sel("release"))
		defer window.Send(sel("close"))
		window.Send(sel("setContentView:"), view.view)
		view.SetProp("values", presentation.SettingsValues{Apps: settingsAppsReconcileFixture()})
		view.selectTabNotify("clipboard")
		for _, row := range view.appsRowViews {
			button := row.control
			button.Send(sel("scrollRectToVisible:"), bounds(button))
			bitmap := button.Send(sel("bitmapImageRepForCachingDisplayInRect:"), bounds(button))
			button.Send(sel("cacheDisplayInRect:toBitmapImageRep:"), bounds(button), bitmap)
		}
	})
}

func TestSettingsSourceAppRulesCombineAndEnforceCapturePriority(t *testing.T) {
	onMain(func() {
		view, changes := newTestSettingsView(t)
		apps := settingsAppsReconcileFixture()
		view.SetProp("values", presentation.SettingsValues{Apps: apps})
		row := view.appsRowViews[1]
		row.control.Send(sel("performClick:"), objc.ID(0))
		editor := view.appRules
		if editor == nil || len(editor.checks) != 5 {
			t.Error("the source app button did not open all five rules")
			return
		}
		for rule, check := range editor.checks {
			if got := send[int64](check, sel("focusRingType")); got != 0 {
				t.Errorf("%s checkbox focus ring = %d, want NSFocusRingTypeDefault", rule, got)
			}
		}
		if got := goString(row.control.Send(sel("title"))); got != i18n.T(i18n.SettingsAppModeBlockWake) {
			t.Errorf("single rule summary = %q", got)
		}
		click := func(rule sourceapp.Mode) {
			editor.checks[rule].Send(sel("performClick:"), objc.ID(0))
		}
		checkState := func(rule sourceapp.Mode, checked, enabled bool) {
			t.Helper()
			check := editor.checks[rule]
			if check == 0 || send[int64](check, sel("state")) != boolInt(checked) || send[bool](check, sel("isEnabled")) != enabled {
				t.Errorf("expected %s checked=%v enabled=%v", rule, checked, enabled)
			}
		}
		checkState(sourceapp.ModeBlockWake, true, true)
		click(sourceapp.ModeCopyPlain)
		click(sourceapp.ModePastePlain)
		click(sourceapp.ModeSkipSensitive)
		if view.apps[1].Mode != sourceapp.ModeBlockWake|sourceapp.ModeCopyPlain|sourceapp.ModePastePlain|sourceapp.ModeSkipSensitive {
			t.Errorf("combined mode = %v", view.apps[1].Mode)
		}
		if got := goString(row.control.Send(sel("title"))); got != i18n.Tf(i18n.SettingsAppRuleCount, 4) {
			t.Errorf("four-rule summary = %q", got)
		}
		click(sourceapp.ModeBlockCapture)
		checkState(sourceapp.ModeCopyPlain, false, false)
		checkState(sourceapp.ModeSkipSensitive, false, false)
		checkState(sourceapp.ModePastePlain, true, true)
		checkState(sourceapp.ModeBlockWake, true, true)
		if got := goString(editor.detail.Send(sel("stringValue"))); got != i18n.T(i18n.SettingsAppRuleCaptureConflict) {
			t.Errorf("disabled-rule explanation = %q", got)
		}
		// A delayed native action must not turn recording back on.
		copyCheck := editor.checks[sourceapp.ModeCopyPlain]
		copyCheck.Send(sel("setState:"), int64(1))
		settingsAppRuleChanged(copyCheck)
		checkState(sourceapp.ModeCopyPlain, false, false)
		if len(*changes) != 4 {
			t.Errorf("received %d changes, want 4", len(*changes))
			return
		}
		change := (*changes)[3]
		selection, ok := change.Value.(presentation.SettingsAppSelection)
		if !ok || change.Path != presentation.SourceAppModePath || selection.ID != apps[1].ID || selection.Name != apps[1].Name ||
			selection.Mode != sourceapp.ModeBlockCaptureAndWake|sourceapp.ModePastePlain {
			t.Errorf("combined selection = %+v", change)
		}
		click(sourceapp.ModeBlockCapture)
		checkState(sourceapp.ModeCopyPlain, false, true)
		checkState(sourceapp.ModeSkipSensitive, false, true)
		click(sourceapp.ModePastePlain)
		click(sourceapp.ModeBlockWake)
		if view.apps[1].Mode != sourceapp.ModeAllowed || goString(row.control.Send(sel("title"))) != i18n.T(i18n.SettingsAppModeAllowed) {
			t.Error("clearing all rules did not restore unrestricted mode")
		}
		view.Command("settingsRejected", nil)
		checkState(sourceapp.ModeBlockWake, true, true)
		view.SetProp("values", presentation.SettingsValues{Apps: apps, SecretHandling: "skip"})
		if got := goString(editor.detail.Send(sel("stringValue"))); got != i18n.T(i18n.SettingsAppRuleGlobalSkip) {
			t.Errorf("global skip explanation = %q", got)
		}
		if view.appsRowViews[1] != row || view.appRules != editor {
			t.Error("updating rules replaced the active row or popover")
		}
	})
}

func TestSettingsSourceAppRulesDiscardStaleActions(t *testing.T) {
	onMain(func() {
		view, changes := newTestSettingsView(t)
		pageButtons := len(view.buttons)
		apps := settingsAppsReconcileFixture()
		view.applyApps(presentation.SettingsValues{Apps: apps})
		view.toggleSourceAppRulePopover(0)
		first := view.appRules.checks[sourceapp.ModeBlockCapture]
		first.Send(sel("retain"))
		defer first.Send(sel("release"))
		view.toggleSourceAppRulePopover(1)
		settingsAppRuleChanged(first)
		second := view.appRules.checks[sourceapp.ModePastePlain]
		second.Send(sel("retain"))
		defer second.Send(sel("release"))
		view.applyApps(presentation.SettingsValues{Apps: apps[1:]})
		settingsAppRuleChanged(second)
		if view.appRules != nil || len(*changes) != 0 || settingsViews[first] != nil || settingsViews[second] != nil {
			t.Error("changing apps or rebuilding rows kept stale rule actions")
		}
		if len(view.buttons) != pageButtons || view.apps[0].Mode != sourceapp.ModeBlockWake {
			t.Error("rebuilding the list left stale buttons or changed the remaining app")
		}
	})
}
