package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func startUpdateSettings(t *testing.T, settingsModel *fakeSettings) *nsgotest.App {
	t.Helper()
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(480, 900), nsgotest.PendingAlerts())
	app.WaitFor("id:settings-tab-about", 2*time.Second)
	return app
}

func openUpdateCheck(t *testing.T, app *nsgotest.App) {
	t.Helper()
	app.Press("id:settings-tab-about")
	app.WaitFor("id:settings-about-update", 2*time.Second)
	app.Press("id:settings-about-update")
}

func TestSettingsUpdateCheckLeavesFlowToNSGoUpdater(t *testing.T) {
	settingsModel := &fakeSettings{}
	app := startUpdateSettings(t, settingsModel)
	openUpdateCheck(t, app)
	app.WaitUntil(2*time.Second, func() bool { return settingsModel.updateCalls.Load() == 1 })
	if app.Exists("id:" + settingsUpdateNoticeID) {
		t.Fatal("update check showed an in-window notice")
	}
	if app.Exists("id:settings-update-dialog") {
		t.Fatal("update check opened a custom update dialog")
	}
	if len(app.Alerts()) != 0 {
		t.Fatalf("settings UI opened native alerts: %+v", app.Alerts())
	}
}

func TestSettingsUpdateCheckFailureShowsFailureToast(t *testing.T) {
	settingsModel := &fakeSettings{updateErr: errors.New("network unreachable")}
	app := startUpdateSettings(t, settingsModel)
	openUpdateCheck(t, app)
	waitText(t, app, i18n.T(i18n.UpdateCheckFailedTitle))
	waitText(t, app, i18n.T(i18n.UpdateCheckFailedBody))
	toast := app.WaitFor("id:"+settingsUpdateNoticeID, 2*time.Second)
	if toast.Props.Role != core.RoleAlert {
		t.Fatalf("failure toast role = %v, want alert", toast.Props.Role)
	}
}
