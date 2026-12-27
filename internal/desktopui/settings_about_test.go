package desktopui

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSettingsAboutHeroCardAndActions(t *testing.T) {
	icon, err := os.ReadFile("../desktopapp/assets/app.png")
	if err != nil {
		t.Fatalf("read app icon: %v", err)
	}
	settingsModel := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US"}}
	model := Model{Settings: settingsModel, Version: "2.0.0", AppIcon: icon}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-about")
	app.WaitFor("id:settings-about-card", 2*time.Second)
	app.WaitFor("id:settings-about-icon", 2*time.Second)
	app.WaitFor("text:EcoPaste", 2*time.Second)
	app.WaitFor("text:2.0.0", 2*time.Second)
	for _, id := range []string{
		"settings-about-update",
		"settings-about-source",
		"settings-about-feedback",
		"settings-about-diagnostics",
		"settings-about-logs",
	} {
		app.WaitFor("id:"+id, 2*time.Second)
	}

	waitCalls := func(name string, counter func() int32) {
		t.Helper()
		app.WaitUntil(2*time.Second, func() bool { return counter() == 1 })
		if got := counter(); got != 1 {
			t.Fatalf("%s calls = %d, want 1", name, got)
		}
	}

	app.Press("id:settings-about-update")
	waitCalls("CheckForUpdates", settingsModel.updateCalls.Load)
	app.Press("id:settings-about-source")
	waitCalls("OpenSource", settingsModel.sourceCalls.Load)
	app.Press("id:settings-about-feedback")
	waitCalls("OpenIssues", settingsModel.issuesCalls.Load)
	app.Press("id:settings-about-logs")
	waitCalls("OpenLogs", settingsModel.logsCalls.Load)
	app.Press("id:settings-about-diagnostics")
	waitCalls("CopyDiagnostics", settingsModel.diagnosticsCalls.Load)
	app.WaitFor("text:"+i18n.T(i18n.SettingsCopied), 2*time.Second)

	settingsModel.aboutErr = errors.New("about action failed")
	app.Press("id:settings-about-logs")
	app.WaitFor("text:about action failed", 2*time.Second)
	if app.Exists("text:" + i18n.T(i18n.SettingsCopied)) {
		t.Fatal("stale success notice stayed visible after an action failed")
	}
	if toast := app.Find("id:" + settingsAboutNoticeID); toast.Props.Role != core.RoleAlert {
		t.Fatalf("about failure toast role = %v, want alert", toast.Props.Role)
	}
	if got := settingsModel.logsCalls.Load(); got != 2 {
		t.Fatalf("OpenLogs calls = %d, want 2", got)
	}
}

func TestSettingsAboutFallsBackToDevelopmentBuild(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US"}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: settingsModel})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-about")
	app.WaitFor("text:"+i18n.T(i18n.SettingsDevBuild), 2*time.Second)
}
