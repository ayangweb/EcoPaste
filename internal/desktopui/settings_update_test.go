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
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(480, 900))
	app.WaitFor("id:settings-tab-about", 2*time.Second)
	return app
}

func openUpdateCheck(t *testing.T, app *nsgotest.App) {
	t.Helper()
	app.Press("id:settings-tab-about")
	app.WaitFor("id:settings-about-update", 2*time.Second)
	app.Press("id:settings-about-update")
}

func TestSettingsUpdateCheckReportsUpToDateInWindow(t *testing.T) {
	settingsModel := &fakeSettings{updateResult: UpdateCheck{Current: "2.0.0"}}
	app := startUpdateSettings(t, settingsModel, nil)
	openUpdateCheck(t, app)
	waitText(t, app, i18n.T(i18n.UpdateUpToDateTitle))
	waitText(t, app, i18n.Tf(i18n.UpdateUpToDateBody, "2.0.0"))
	toast := app.WaitFor("id:"+settingsUpdateNoticeID, 2*time.Second)
	if toast.Props.Role != core.RoleStatus {
		t.Fatalf("up-to-date toast role = %v, want status", toast.Props.Role)
	}
	if settingsModel.updateCalls.Load() != 1 {
		t.Fatalf("update checks = %d, want 1", settingsModel.updateCalls.Load())
	}
	if len(app.Alerts()) != 0 {
		t.Fatalf("update check opened native alerts: %+v", app.Alerts())
	}
}

func TestSettingsUpdateCheckReportsDevelopmentBuildInWindow(t *testing.T) {
	settingsModel := &fakeSettings{updateResult: UpdateCheck{Development: true}}
	app := startUpdateSettings(t, settingsModel, nil)
	openUpdateCheck(t, app)
	waitText(t, app, i18n.T(i18n.UpdateDevelopmentTitle))
	waitText(t, app, i18n.T(i18n.UpdateDevelopmentBody))
	if app.Exists("id:settings-update-dialog") {
		t.Fatal("development build opened the update dialog")
	}
	if len(app.Alerts()) != 0 {
		t.Fatalf("update check opened native alerts: %+v", app.Alerts())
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

func TestSettingsUpdateCheckOffersDownloadInWindowDialog(t *testing.T) {
	const downloadURL = "https://github.com/ayangweb/EcoPaste/releases/latest"
	settingsModel := &fakeSettings{updateResult: UpdateCheck{Current: "2.0.0", Version: "2.1.0", URL: downloadURL}}
	app := startUpdateSettings(t, settingsModel, nil)

	openUpdateCheck(t, app)
	app.WaitFor("id:settings-update-dialog", 2*time.Second)
	waitText(t, app, i18n.T(i18n.UpdateAvailableTitle))
	waitText(t, app, i18n.Tf(i18n.UpdateAvailableBody, "2.1.0", "2.0.0"))
	app.Press("id:settings-update-cancel")
	app.WaitForGone("id:settings-update-dialog", 2*time.Second)
	if len(settingsModel.downloadCalls) != 0 {
		t.Fatalf("cancel opened downloads: %q", settingsModel.downloadCalls)
	}

	app.Press("id:settings-about-update")
	app.WaitFor("id:settings-update-dialog", 2*time.Second)
	app.Press("id:settings-update-download")
	app.WaitForGone("id:settings-update-dialog", 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool { return len(settingsModel.downloadCalls) == 1 })
	if len(settingsModel.downloadCalls) != 1 || settingsModel.downloadCalls[0] != downloadURL {
		t.Fatalf("download calls = %q, want %q", settingsModel.downloadCalls, downloadURL)
	}
	if len(app.Alerts()) != 0 {
		t.Fatalf("update check opened native alerts: %+v", app.Alerts())
	}
}

func TestSettingsUpdateDownloadFailureShowsToast(t *testing.T) {
	settingsModel := &fakeSettings{
		updateResult: UpdateCheck{Current: "2.0.0", Version: "2.1.0", URL: "ftp://invalid"},
		downloadErr:  errors.New("无法打开链接"),
	}
	app := startUpdateSettings(t, settingsModel, nil)
	openUpdateCheck(t, app)
	app.WaitFor("id:settings-update-dialog", 2*time.Second)
	app.Press("id:settings-update-download")
	waitText(t, app, i18n.T(i18n.ErrorOpenLink))
	toast := app.WaitFor("id:"+settingsUpdateNoticeID, 2*time.Second)
	if toast.Props.Role != core.RoleAlert {
		t.Fatalf("download failure toast role = %v, want alert", toast.Props.Role)
	}
}

func TestSettingsUpdateCheckKeepsLoadingToastUntilResult(t *testing.T) {
	release := make(chan struct{})
	settingsModel := &fakeSettings{updateFn: func() (UpdateCheck, error) {
		<-release
		return UpdateCheck{Handled: true}, nil
	}}
	app := startUpdateSettings(t, settingsModel, nil)
	openUpdateCheck(t, app)
	waitText(t, app, i18n.T(i18n.NoticeUpdateChecking))
	if app.Exists("id:settings-update-dialog") {
		t.Fatal("update dialog opened before the check finished")
	}
	close(release)
	app.WaitForGone("id:"+settingsUpdateNoticeID, 2*time.Second)
	if app.Exists("id:settings-update-dialog") {
		t.Fatal("handled update opened the in-window dialog")
	}
}

func TestSettingsUpdateCheckShowsAvailableNoticeWithoutDownloadURL(t *testing.T) {
	settingsModel := &fakeSettings{updateResult: UpdateCheck{Current: "2.0.0", Version: "2.1.0"}}
	app := startUpdateSettings(t, settingsModel, nil)
	openUpdateCheck(t, app)
	waitText(t, app, i18n.T(i18n.UpdateAvailableTitle))
	waitText(t, app, i18n.Tf(i18n.UpdateAvailableBody, "2.1.0", "2.0.0"))
	if app.Exists("id:settings-update-dialog") {
		t.Fatal("release without a download URL opened the confirmation dialog")
	}
}

func TestSettingsUpdateRequestOpensAboutPageAndChecks(t *testing.T) {
	requests := make(chan struct{}, 1)
	settingsModel := &fakeSettings{updateResult: UpdateCheck{Current: "2.0.0"}}
	app := startUpdateSettings(t, settingsModel, requests)
	if app.Exists("id:settings-about-update") {
		t.Fatal("about page is visible before an update request")
	}
	requests <- struct{}{}
	app.WaitFor("id:settings-about-update", 2*time.Second)
	waitText(t, app, i18n.T(i18n.UpdateUpToDateTitle))
	if settingsModel.updateCalls.Load() != 1 {
		t.Fatalf("update checks = %d, want 1", settingsModel.updateCalls.Load())
	}
}
