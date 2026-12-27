package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestSettingsWindowAdaptsColorsWhenAppearanceChanges(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US", Sort: "updatedAtDesc", DataDir: "C:/data",
	}}
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}), nsgotest.Size(480, 900))

	theme := core.DefaultTheme()
	generalTab := app.WaitFor("id:settings-tab-general", 2*time.Second)
	if generalTab.Style.Background != ui.Alpha(theme.Light.Accent, 0.13) {
		t.Fatalf("light selected tab fill = %v, want 13%% light accent", generalTab.Style.Background)
	}
	label := app.Find("id:settings-tab-general >> text:" + i18n.T(i18n.SettingsTabGeneral))
	if label.TextStyle.Color != theme.Light.Accent {
		t.Fatalf("light selected tab ink = %v, want %v", label.TextStyle.Color, theme.Light.Accent)
	}

	app.Press("id:settings-tab-about")
	icon := app.WaitFor("id:settings-about-icon", 2*time.Second)
	if icon.Style.Background != ui.Alpha(blueTint(false), 0.13) {
		t.Fatalf("light about icon fill = %v, want 13%% light blue", icon.Style.Background)
	}
	aboutTab := app.WaitFor("id:settings-tab-about", 2*time.Second)
	if aboutTab.Style.Background != ui.Alpha(theme.Light.Accent, 0.13) {
		t.Fatalf("light selected about tab fill = %v, want 13%% light accent", aboutTab.Style.Background)
	}

	app.SetEnvironment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true})
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("id:settings-tab-about").Style.Background == ui.Alpha(theme.Dark.Accent, 0.20) &&
			app.Find("id:settings-about-icon").Style.Background == ui.Alpha(blueTint(true), 0.22)
	})
	if got := app.Find("id:settings-tab-about").Style.Background; got != ui.Alpha(theme.Dark.Accent, 0.20) {
		t.Fatalf("dark selected tab fill = %v, want 20%% dark accent", got)
	}
	label = app.Find("id:settings-tab-about >> text:" + i18n.T(i18n.SettingsTabAbout))
	if label.TextStyle.Color != theme.Dark.Accent {
		t.Fatalf("dark selected tab ink = %v, want %v", label.TextStyle.Color, theme.Dark.Accent)
	}
	if got := app.Find("id:settings-about-icon").Style.Background; got != ui.Alpha(blueTint(true), 0.22) {
		t.Fatalf("dark about icon fill = %v, want 22%% dark blue", got)
	}
}

func TestSettingsBackupPasswordAdaptsColorsAfterThemeSwitch(t *testing.T) {
	settingsModel := &fakeSettings{
		values:            presentation.SettingsValues{Theme: "auto", Language: "en-US"},
		backupInspectMode: presentation.BackupModeEncrypted,
	}
	requests := make(chan string, 1)
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0", BackupRequests: requests}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}), nsgotest.Size(480, 900), nsgotest.PendingAlerts())
	app.WaitFor("id:settings-tab-data", 2*time.Second)
	app.Press("id:settings-tab-data")
	app.WaitFor("id:settings-backup-import", 2*time.Second)

	theme := core.DefaultTheme()
	app.SetEnvironment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true})
	requests <- `C:\Backups\secure.ecopastebak`
	title := app.WaitFor("text:"+i18n.T(i18n.BackupPasswordTitle), 2*time.Second)
	if title.TextStyle.Color != theme.Dark.Text {
		t.Fatalf("dark backup password title = %v, want %v", title.TextStyle.Color, theme.Dark.Text)
	}
	field := app.WaitFor("id:settings-backup-password-input", 2*time.Second)
	if got, want := field.Style.Background, theme.Dark.Colors["field"]; got != want {
		t.Fatalf("dark backup password field = %v, want %v", got, want)
	}
}
