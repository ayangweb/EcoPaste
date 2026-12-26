package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func startAdminSettings(t *testing.T, settingsModel *fakeSettings) *nsgotest.App {
	t.Helper()
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(480, 900), nsgotest.PendingAlerts())
	app.WaitFor("id:settings-tab-general", 2*time.Second)
	return app
}

func TestGeneralSettingsHidesAdminOptionWhenUnsupported(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US", Sort: "updatedAtDesc",
		AdminLaunchSupported: false,
	}}
	app := startAdminSettings(t, settingsModel)
	app.WaitFor("text:"+i18n.T(i18n.SettingsAutoStart), 2*time.Second)
	if app.Exists("id:settings-general-runAsAdmin") || app.Exists("text:"+i18n.T(i18n.SettingsRunAsAdmin)) {
		t.Fatal("administrator launch option should be hidden on platforms that do not support it")
	}
}

func TestGeneralSettingsAdminHelpShowsPurposeOnly(t *testing.T) {
	for _, initial := range []presentation.SettingsValues{
		{Theme: "auto", Language: "en-US", Sort: "updatedAtDesc", AdminLaunchSupported: true},
		{Theme: "auto", Language: "en-US", Sort: "updatedAtDesc", AdminLaunchSupported: true, RunAsAdmin: true, RunningAsAdmin: true, AutoStart: true},
	} {
		settingsModel := &fakeSettings{values: initial}
		app := startAdminSettings(t, settingsModel)
		app.WaitFor("text:"+i18n.T(i18n.SettingsRunAsAdmin), 2*time.Second)
		hint := i18n.T(i18n.SettingsRunAsAdminDetail)
		if app.Exists("text:" + hint) {
			t.Fatal("run as administrator hint should stay hidden until the ? button is hovered")
		}
		openSettingsInfo(t, app, "settings-info-run-as-admin", hint)
		text := app.Find("text:" + hint)
		if text.Parent == nil || len(text.Parent.Children) != 1 {
			t.Fatalf("administrator help card should contain only the purpose description: %s", app.Dump())
		}
	}
}

func TestRunAsAdminEnableConfirmsAndApplies(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US", Sort: "updatedAtDesc",
		AdminLaunchSupported: true,
		RunAsAdmin:           false,
		RunningAsAdmin:       true,
		AutoStart:            true,
		AdminTaskReady:       false,
	}}
	applied := make(chan struct{}, 2)
	settingsModel.applyFn = func(path string, value any) {
		if path != "general.runAsAdmin" || value != true {
			return
		}
		settingsModel.values.RunAsAdmin = true
		settingsModel.values.AdminTaskReady = true
		applied <- struct{}{}
	}
	app := startAdminSettings(t, settingsModel)
	app.WaitFor("id:settings-general-runAsAdmin", 2*time.Second)
	app.Press("id:settings-general-runAsAdmin")
	requireAlert(t, app, i18n.T(i18n.SettingsAdminRestartTitle), i18n.T(i18n.SettingsAdminRestartBody),
		i18n.T(i18n.SettingsAdminRestartConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(1) // Cancel
	if len(settingsModel.applied) != 0 {
		t.Fatalf("cancel should not apply %v", settingsModel.applied)
	}
	app.Press("id:settings-general-runAsAdmin")
	requireAlert(t, app, i18n.T(i18n.SettingsAdminRestartTitle), i18n.T(i18n.SettingsAdminRestartBody),
		i18n.T(i18n.SettingsAdminRestartConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(0) // Restart
	select {
	case <-applied:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for runAsAdmin apply")
	}
	app.Settle()
	if len(settingsModel.applied) != 1 || settingsModel.applied[0] != "general.runAsAdmin" {
		t.Fatalf("applied = %v, want [general.runAsAdmin]", settingsModel.applied)
	}
}

func TestRunAsAdminDisableAppliesWithoutConfirmation(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US", Sort: "updatedAtDesc",
		AdminLaunchSupported: true,
		RunAsAdmin:           true,
		RunningAsAdmin:       false,
		AutoStart:            true,
		AdminTaskReady:       true,
	}}
	applied := make(chan any, 1)
	settingsModel.applyFn = func(path string, value any) {
		if path == "general.runAsAdmin" {
			settingsModel.values.RunAsAdmin = value == true
			applied <- value
		}
	}
	app := startAdminSettings(t, settingsModel)
	app.WaitFor("id:settings-general-runAsAdmin", 2*time.Second)
	app.Press("id:settings-general-runAsAdmin")
	select {
	case value := <-applied:
		if value != false {
			t.Fatalf("applied value = %v, want false", value)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for runAsAdmin disable apply")
	}
	if alerts := app.Alerts(); len(alerts) != 0 {
		t.Fatalf("disabling should not show a confirmation dialog: %+v", alerts)
	}
}

func TestRunAsAdminApplyFailureRollsBackAndShowsError(t *testing.T) {
	settingsModel := &fakeSettings{
		values: presentation.SettingsValues{
			Theme: "auto", Language: "en-US", Sort: "updatedAtDesc",
			AdminLaunchSupported: true,
			RunAsAdmin:           false,
			RunningAsAdmin:       true,
		},
		applyErr: errors.New("access denied"),
	}
	app := startAdminSettings(t, settingsModel)
	app.Press("id:settings-general-runAsAdmin")
	requireAlert(t, app, i18n.T(i18n.SettingsAdminRestartTitle), i18n.T(i18n.SettingsAdminRestartBody),
		i18n.T(i18n.SettingsAdminRestartConfirm), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	app.WaitFor("text:"+i18n.T(i18n.NoticeSettingsFailed), 2*time.Second)
	app.WaitFor("text:access denied", 2*time.Second)
	if len(settingsModel.applied) != 1 {
		t.Fatalf("applied = %v, want one failed apply", settingsModel.applied)
	}
	// The rollback reloads the original off value and allows retrying.
	app.Press("id:settings-general-runAsAdmin")
	requireAlert(t, app, i18n.T(i18n.SettingsAdminRestartTitle), i18n.T(i18n.SettingsAdminRestartBody),
		i18n.T(i18n.SettingsAdminRestartConfirm), i18n.T(i18n.CommonCancel))
}
