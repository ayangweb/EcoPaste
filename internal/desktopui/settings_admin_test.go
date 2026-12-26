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

func TestGeneralSettingsShowsAdminStatusStates(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US", Sort: "updatedAtDesc",
		AdminLaunchSupported: true,
		RunAsAdmin:           false,
		RunningAsAdmin:       false,
	}}
	app := startAdminSettings(t, settingsModel)
	app.WaitFor("text:"+i18n.T(i18n.SettingsRunAsAdmin), 2*time.Second)
	for _, key := range []i18n.Key{
		i18n.SettingsRunAsAdminDetail,
		i18n.SettingsAdminStatusStandard,
		i18n.SettingsAdminStatusElevated,
	} {
		if app.Exists("text:" + i18n.T(key)) {
			t.Fatalf("%s should stay hidden in the ? help card instead of being stacked on the page", i18n.T(key))
		}
	}
	openSettingsInfo(t, app, "settings-info-run-as-admin", i18n.T(i18n.SettingsRunAsAdminDetail))
	app.WaitFor("text:"+i18n.T(i18n.SettingsAdminStatusStandard), 2*time.Second)
	for _, key := range []i18n.Key{
		i18n.SettingsAdminStatusReady,
		i18n.SettingsAdminStatusReadyLogin,
		i18n.SettingsAdminStatusNotReady,
		i18n.SettingsAdminStatusNotReadyLogin,
	} {
		if app.Exists("text:" + i18n.T(key)) {
			t.Fatalf("%s should stay hidden while administrator mode is off", i18n.T(key))
		}
	}
	closeSettingsInfo(t, app, i18n.T(i18n.SettingsRunAsAdminDetail))

	// Opening with the setting on and the task missing shows the repair hint
	// inside the same help card.
	settingsModel.values.RunAsAdmin = true
	settingsModel.values.RunningAsAdmin = true
	settingsModel.values.AutoStart = true
	settingsModel.values.AdminTaskReady = false
	app = startAdminSettings(t, settingsModel)
	app.WaitFor("text:"+i18n.T(i18n.SettingsRunAsAdmin), 2*time.Second)
	if app.Exists("text:" + i18n.T(i18n.SettingsAdminStatusNotReadyLogin)) {
		t.Fatal("administrator status should not be stacked on the page")
	}
	openSettingsInfo(t, app, "settings-info-run-as-admin", i18n.T(i18n.SettingsRunAsAdminDetail))
	app.WaitFor("text:"+i18n.T(i18n.SettingsAdminStatusNotReadyLogin), 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.SettingsAdminStatusElevated), 2*time.Second)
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
	openSettingsInfo(t, app, "settings-info-run-as-admin", i18n.T(i18n.SettingsRunAsAdminDetail))
	app.WaitFor("text:"+i18n.T(i18n.SettingsAdminStatusReadyLogin), 2*time.Second)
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
	app.WaitFor("text:"+i18n.T(i18n.SettingsRunAsAdmin), 2*time.Second)
	openSettingsInfo(t, app, "settings-info-run-as-admin", i18n.T(i18n.SettingsRunAsAdminDetail))
	app.WaitFor("text:"+i18n.T(i18n.SettingsAdminStatusReadyLogin), 2*time.Second)
	closeSettingsInfo(t, app, i18n.T(i18n.SettingsRunAsAdminDetail))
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
	app.Settle()
	openSettingsInfo(t, app, "settings-info-run-as-admin", i18n.T(i18n.SettingsRunAsAdminDetail))
	app.WaitFor("text:"+i18n.T(i18n.SettingsAdminStatusStandard), 2*time.Second)
	if app.Exists("text:" + i18n.T(i18n.SettingsAdminStatusReadyLogin)) {
		t.Fatal("stale task status stayed in the help card after disabling")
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

func TestAdminStatusLines(t *testing.T) {
	cases := []struct {
		name    string
		values  presentation.SettingsValues
		running i18n.Key
		task    i18n.Key
	}{
		{"off standard", presentation.SettingsValues{}, i18n.SettingsAdminStatusStandard, ""},
		{"off elevated", presentation.SettingsValues{RunningAsAdmin: true}, i18n.SettingsAdminStatusElevated, ""},
		{"on ready", presentation.SettingsValues{RunAsAdmin: true, AdminTaskReady: true}, i18n.SettingsAdminStatusStandard, i18n.SettingsAdminStatusReady},
		{"on ready login", presentation.SettingsValues{RunAsAdmin: true, AdminTaskReady: true, AutoStart: true}, i18n.SettingsAdminStatusStandard, i18n.SettingsAdminStatusReadyLogin},
		{"on missing", presentation.SettingsValues{RunAsAdmin: true, RunningAsAdmin: true}, i18n.SettingsAdminStatusElevated, i18n.SettingsAdminStatusNotReady},
		{"on missing login", presentation.SettingsValues{RunAsAdmin: true, AutoStart: true}, i18n.SettingsAdminStatusStandard, i18n.SettingsAdminStatusNotReadyLogin},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			running, task := adminStatusLines(tc.values)
			if running != i18n.T(tc.running) {
				t.Fatalf("running = %q, want %q", running, i18n.T(tc.running))
			}
			if tc.task == "" {
				if task != "" {
					t.Fatalf("task = %q, want empty", task)
				}
			} else if task != i18n.T(tc.task) {
				t.Fatalf("task = %q, want %q", task, i18n.T(tc.task))
			}
		})
	}
}

func TestAdminStatusDetailStacksRunningAndTaskLines(t *testing.T) {
	off := presentation.SettingsValues{RunningAsAdmin: true}
	if got, want := adminStatusDetail(off), i18n.T(i18n.SettingsAdminStatusElevated); got != want {
		t.Fatalf("off detail = %q, want %q", got, want)
	}
	on := presentation.SettingsValues{RunAsAdmin: true, AutoStart: true}
	want := i18n.T(i18n.SettingsAdminStatusStandard) + "\n" + i18n.T(i18n.SettingsAdminStatusNotReadyLogin)
	if got := adminStatusDetail(on); got != want {
		t.Fatalf("on detail = %q, want %q", got, want)
	}
}
