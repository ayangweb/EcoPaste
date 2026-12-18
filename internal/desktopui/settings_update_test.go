package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func startUpdateSettings(t *testing.T, settingsModel *fakeSettings, requests <-chan struct{}) *nsgotest.App {
	t.Helper()
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0", UpdateRequests: requests}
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

func TestSettingsUpdateCheckLeavesProductionToPlatformUpdater(t *testing.T) {
	settingsModel := &fakeSettings{}
	app := startUpdateSettings(t, settingsModel, nil)
	openUpdateCheck(t, app)
	app.WaitUntil(2*time.Second, func() bool { return settingsModel.updateCalls.Load() == 1 })
	if app.Exists("id:" + settingsUpdateNoticeID) {
		t.Fatal("production update check showed an in-window notice")
	}
	if app.Exists("id:settings-update-dialog") {
		t.Fatal("production update check opened a custom update dialog")
	}
	if len(app.Alerts()) != 0 {
		t.Fatalf("settings UI opened native alerts: %+v", app.Alerts())
	}
}

func TestSettingsUpdateCheckReportsDevelopmentBuildInWindow(t *testing.T) {
	settingsModel := &fakeSettings{updateResult: UpdateCheck{Development: true}}
	app := startUpdateSettings(t, settingsModel, nil)
	openUpdateCheck(t, app)
	waitText(t, app, i18n.T(i18n.UpdateDevelopmentTitle))
	waitText(t, app, i18n.T(i18n.UpdateDevelopmentBody))
	toast := app.WaitFor("id:"+settingsUpdateNoticeID, 2*time.Second)
	if toast.Props.Role != core.RoleStatus {
		t.Fatalf("development toast role = %v, want status", toast.Props.Role)
	}
	if settingsModel.updateCalls.Load() != 1 {
		t.Fatalf("update checks = %d, want 1", settingsModel.updateCalls.Load())
	}
	if app.Exists("id:settings-update-dialog") {
		t.Fatal("development build opened a custom update dialog")
	}
	if len(app.Alerts()) != 0 {
		t.Fatalf("development notice opened native alerts: %+v", app.Alerts())
	}
}

func TestSettingsUpdateCheckFailureShowsFailureToast(t *testing.T) {
	settingsModel := &fakeSettings{updateErr: errors.New("network unreachable")}
	app := startUpdateSettings(t, settingsModel, nil)
	openUpdateCheck(t, app)
	waitText(t, app, i18n.T(i18n.UpdateCheckFailedTitle))
	waitText(t, app, i18n.T(i18n.UpdateCheckFailedBody))
	toast := app.WaitFor("id:"+settingsUpdateNoticeID, 2*time.Second)
	if toast.Props.Role != core.RoleAlert {
		t.Fatalf("failure toast role = %v, want alert", toast.Props.Role)
	}
}

func TestSettingsUpdateRequestOpensAboutPageAndChecks(t *testing.T) {
	requests := make(chan struct{}, 1)
	settingsModel := &fakeSettings{updateResult: UpdateCheck{Development: true}}
	app := startUpdateSettings(t, settingsModel, requests)
	if app.Exists("id:settings-about-update") {
		t.Fatal("about page is visible before an update request")
	}
	requests <- struct{}{}
	app.WaitFor("id:settings-about-update", 2*time.Second)
	waitText(t, app, i18n.T(i18n.UpdateDevelopmentTitle))
	if settingsModel.updateCalls.Load() != 1 {
		t.Fatalf("update checks = %d, want 1", settingsModel.updateCalls.Load())
	}
}
