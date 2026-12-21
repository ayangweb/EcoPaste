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

func TestSettingsAboutNoticesUseTimedToasts(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US"}}
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(480, 900), nsgotest.ManualFrames())
	app.WaitFor("id:settings-tab-about", 2*time.Second)
	app.Press("id:settings-tab-about")

	app.Press("id:settings-about-diagnostics")
	waitSettingsToast(t, app, settingsAboutNoticeID, i18n.T(i18n.SettingsCopied))
	if toast := app.Find("id:" + settingsAboutNoticeID); toast.Props.Role != core.RoleStatus {
		t.Fatalf("diagnostics toast role = %v, want status", toast.Props.Role)
	}
	if !app.Exists("id:" + settingsAboutNoticeID + "-close") {
		t.Fatal("success toast is missing its close button")
	}
	app.Advance(noticeSuccessDuration - time.Second)
	if !app.Exists("id:" + settingsAboutNoticeID) {
		t.Fatal("success toast closed before its duration")
	}
	app.Advance(2 * time.Second)
	if app.Exists("id:" + settingsAboutNoticeID) {
		t.Fatal("success toast stayed past its duration")
	}

	settingsModel.aboutErr = errors.New("about action failed")
	app.Press("id:settings-about-logs")
	waitSettingsToast(t, app, settingsAboutNoticeID, "about action failed")
	toast := app.Find("id:" + settingsAboutNoticeID)
	if toast.Props.Role != core.RoleAlert || toast.Props.Label != i18n.T(i18n.NoticeSettingsFailed)+". about action failed" {
		t.Fatalf("failure toast reads %q as %v", toast.Props.Label, toast.Props.Role)
	}
	app.Advance(noticeFailureDuration - 2*time.Second)
	if !app.Exists("id:" + settingsAboutNoticeID) {
		t.Fatal("failure toast closed before its duration")
	}
	app.Advance(3 * time.Second)
	if app.Exists("id:" + settingsAboutNoticeID) {
		t.Fatal("failure toast stayed past its duration")
	}
}

func waitSettingsToast(t *testing.T, app *nsgotest.App, id, text string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if app.Exists("id:"+id) && app.Exists("text:"+text) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("settings toast %q with %q did not appear", id, text)
		}
		app.Advance(50 * time.Millisecond)
	}
}
