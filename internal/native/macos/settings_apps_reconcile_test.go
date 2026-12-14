//go:build darwin

package macos

import (
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ebitengine/purego/objc"
)

func TestSettingsSourceAppsKeepUnchangedRows(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		apps := settingsAppsReconcileFixture()
		view.applyApps(presentation.SettingsValues{Apps: apps})
		stored := &view.apps[0]
		rows := slices.Clone(view.appsRowViews)
		for _, clear := range []bool{true, false, true} {
			view.SetProp("values", presentation.SettingsValues{Apps: slices.Clone(apps), AutoStart: clear})
			if &view.apps[0] != stored {
				t.Error("unchanged apps replaced their backing storage")
			}
			assertSettingsAppsRows(t, view, apps, rows)
		}
	})
}

func TestSettingsSourceAppsKeepOwnedCopy(t *testing.T) {
	onMain(func() {
		for _, withHost := range []bool{false, true} {
			view := &SettingsView{}
			if withHost {
				view = newSettings(settingsEmitterFunc(func(string, any) {}))
			}
			apps := settingsAppsReconcileFixture()
			view.applyApps(presentation.SettingsValues{Apps: apps})
			apps[0].Name = "Changed caller input"
			if view.apps[0].Name != "Alpha" {
				t.Errorf("host=%v: caller mutation changed stored app", withHost)
			}
			if !withHost {
				view.applyApps(presentation.SettingsValues{Apps: apps})
				if view.apps[0].Name != "Changed caller input" {
					t.Error("hostless view did not accept a new snapshot")
				}
				apps[0].Name = "Changed caller again"
				if view.apps[0].Name != "Changed caller input" {
					t.Error("hostless update retained caller storage")
				}
				continue
			}
			view.toggleSourceAppRulePopover(1)
			captureRule := view.appRules.checks[sourceapp.ModeBlockCapture]
			captureRule.Send(sel("setState:"), int64(1))
			settingsAppRuleChanged(captureRule)
			if view.apps[1].Mode != sourceapp.ModeBlockCaptureAndWake {
				t.Error("native callback did not update stored mode")
			}
			if apps[1].Mode != sourceapp.ModeBlockWake {
				t.Error("native callback changed caller storage")
			}
			view.Close()
		}
	})
}

func TestSettingsSourceAppModeChangeKeepsRows(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.applyApps(presentation.SettingsValues{Apps: settingsAppsReconcileFixture()})
		rows := slices.Clone(view.appsRowViews)
		apps := settingsAppsReconcileFixture()
		apps[1].Mode = sourceapp.ModeBlockCapture
		view.applyApps(presentation.SettingsValues{Apps: apps})
		assertSettingsAppsRows(t, view, apps, rows)
		apps[1].Mode = sourceapp.ModeAllowed
		if view.apps[1].Mode != sourceapp.ModeBlockCapture {
			t.Error("mode-only update retained caller storage")
		}
		view.toggleSourceAppRulePopover(1)
		view.appRules.checks[sourceapp.ModeBlockWake].Send(sel("performClick:"), objc.ID(0))
		if apps[1].Mode != sourceapp.ModeAllowed {
			t.Error("mode callback changed caller after mode-only update")
		}
	})
}

func TestSettingsSourceAppStructureChangesRebuildRows(t *testing.T) {
	for _, test := range []struct {
		name string
		next func([]presentation.SettingsApp) []presentation.SettingsApp
	}{
		{"add", func(apps []presentation.SettingsApp) []presentation.SettingsApp {
			return append(apps, presentation.SettingsApp{ID: "com.example.c", Name: "Gamma", Mode: sourceapp.ModeAllowed})
		}},
		{"remove", func(apps []presentation.SettingsApp) []presentation.SettingsApp { return apps[:1] }},
		{"reorder", func(apps []presentation.SettingsApp) []presentation.SettingsApp {
			apps[0], apps[1] = apps[1], apps[0]
			return apps
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			onMain(func() {
				view := newSettings(settingsEmitterFunc(func(string, any) {}))
				defer view.Close()
				view.applyApps(presentation.SettingsValues{Apps: settingsAppsReconcileFixture()})
				previous := slices.Clone(view.appsRowViews)
				for _, row := range previous {
					row.view.Send(sel("retain"))
					defer row.view.Send(sel("release"))
				}
				next := test.next(settingsAppsReconcileFixture())
				view.applyApps(presentation.SettingsValues{Apps: next})
				assertSettingsAppsRows(t, view, next, nil)
				for _, old := range previous {
					for _, row := range view.appsRowViews {
						if row.view == old.view || row.control == old.control {
							t.Error("structural update kept an old row or popup")
						}
					}
					if settingsViews[old.control] != nil || settingsButtons[old.control] != nil {
						t.Error("structural update kept old rule-button callback mapping")
					}
				}
				if got := objc.Send[CGRect](view.appsHost, sel("frame")).Size.Height; got != float64(len(next))*settingsAppRowHeight {
					t.Errorf("apps host height = %v", got)
				}
			})
		})
	}
}

func settingsAppsReconcileFixture() []presentation.SettingsApp {
	return []presentation.SettingsApp{
		{ID: "com.example.a", Name: "Alpha", Mode: sourceapp.ModeAllowed},
		{ID: "com.example.b", Name: "Beta", Mode: sourceapp.ModeBlockWake},
	}
}

func assertSettingsAppsRows(t *testing.T, view *SettingsView, apps []presentation.SettingsApp, previous []settingsAppRowView) {
	t.Helper()
	if !settingsAppsEqual(view.apps, apps) {
		t.Error("stored apps differ from applied values")
	}
	if len(view.appsRowViews) != len(apps) {
		t.Errorf("row count = %d, want %d", len(view.appsRowViews), len(apps))
		return
	}
	for index, row := range view.appsRowViews {
		if previous != nil && row != previous[index] {
			t.Errorf("row %d changed identity", index)
		}
		name := row.view.Send(sel("viewWithTag:"), int64(settingsAppNameTag))
		if got := goString(name.Send(sel("stringValue"))); got != apps[index].Name {
			t.Errorf("row %d name = %q, want %q", index, got, apps[index].Name)
		}
		summary, _ := settingsAppModeText(apps[index].Mode)
		if got := goString(row.control.Send(sel("title"))); got != summary {
			t.Errorf("row %d summary = %q", index, got)
		}
		if settingsViews[row.control] != view || int(send[int64](row.control, sel("tag"))) != index {
			t.Errorf("row %d rule-button callback mapping is incorrect", index)
		}
	}
}
