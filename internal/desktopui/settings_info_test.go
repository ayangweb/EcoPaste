package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func openSettingsInfo(t *testing.T, app *nsgotest.App, id, hint string) {
	t.Helper()
	app.Hover("id:" + id)
	app.WaitFor("text:"+hint, 2*time.Second)
}

func closeSettingsInfo(t *testing.T, app *nsgotest.App, hint string) {
	t.Helper()
	app.HoverOut()
	app.WaitForGone("text:"+hint, 2*time.Second)
}

// revealSettingsInfo hovers the macOS-style "?" button, waits for its hint
// card and closes it again.
func revealSettingsInfo(t *testing.T, app *nsgotest.App, id, hint string) {
	t.Helper()
	openSettingsInfo(t, app, id, hint)
	closeSettingsInfo(t, app, hint)
}

func infoTestSettings() *fakeSettings {
	return &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US", Sort: "updatedAtDesc", Retention: "forever",
		DataDir: `C:\Old\EcoPasteData\dev`, CanRestoreDataDir: true,
		AdminLaunchSupported: true, AutoStart: true,
		CopySound: presentation.SoundSettings{Enabled: true, Effect: "tap"},
		Apps: []presentation.SettingsApp{
			{ID: `C:\Apps\Notepad.exe`, Name: "Notepad", Mode: sourceapp.ModeAllowed},
		},
	}}
}

func TestSettingsInfoButtonsRevealHintsOnHover(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: infoTestSettings(), Version: "2.0.0"})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))

	pages := []struct {
		tab   string
		items []struct {
			id     string
			hint   i18n.Key
			detail string
		}
	}{
		{"general", []struct {
			id     string
			hint   i18n.Key
			detail string
		}{
			{"settings-info-run-as-admin", i18n.SettingsRunAsAdminDetail, ""},
		}},
		{"appearance", []struct {
			id     string
			hint   i18n.Key
			detail string
		}{
			{"settings-info-density", i18n.SettingsDensityHint, ""},
		}},
		{"shortcuts", []struct {
			id     string
			hint   i18n.Key
			detail string
		}{
			{"settings-info-shortcuts-global", i18n.SettingsShortcutRuleWindows, ""},
			{"settings-info-shortcuts-window", i18n.SettingsShortcutRuleWindowWindows, ""},
		}},
		{"clipboard", []struct {
			id     string
			hint   i18n.Key
			detail string
		}{
			{"settings-info-capture", i18n.SettingsCaptureHint, ""},
			{"settings-info-keep-all-formats", i18n.SettingsKeepAllFormatsHint, ""},
			{"settings-info-apps", i18n.SettingsAppsIntroWindows, ""},
		}},
		{"interaction", []struct {
			id     string
			hint   i18n.Key
			detail string
		}{
			{"settings-info-window", i18n.SettingsWindowHint, ""},
			{"settings-info-middle-click", i18n.SettingsMiddleClickHint, ""},
			{"settings-info-interaction", i18n.SettingsInteractionIntroWindows, ""},
			{"settings-info-update-on-reuse", i18n.SettingsUpdateOnReuseHint, ""},
			{"settings-info-sounds", i18n.SettingsSoundsHint, ""},
		}},
		{"data", []struct {
			id     string
			hint   i18n.Key
			detail string
		}{
			{"settings-info-sensitive", i18n.SettingsHistoryHint, ""},
			{"settings-info-deletion", i18n.SettingsDeletionIntro, ""},
			{"settings-info-data-dir", i18n.SettingsDataDirHint, `C:\Old\EcoPasteData\dev`},
			{"settings-info-backup-export", i18n.SettingsExportBackupHint, ""},
			{"settings-info-backup-import", i18n.SettingsImportBackupHint, ""},
		}},
	}
	for _, page := range pages {
		if page.tab != "general" {
			app.Press("id:settings-tab-" + page.tab)
		}
		app.Settle()
		for _, item := range page.items {
			hint := i18n.T(item.hint)
			if app.Exists("text:" + hint) {
				t.Fatalf("%s: hint is still stacked on the page instead of hidden behind the ? button", item.id)
			}
			openSettingsInfo(t, app, item.id, hint)
			if item.detail != "" {
				app.WaitUntil(2*time.Second, func() bool { return app.Exists("text:" + item.detail) })
			}
			closeSettingsInfo(t, app, hint)
		}
	}
}

func TestSettingsInfoButtonFocusEscapeAndAccessibility(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: infoTestSettings(), Version: "2.0.0"})(cx)
	},
		nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}),
		nsgotest.Size(480, 900))

	app.Press("id:settings-tab-appearance")
	button := app.WaitFor("id:settings-info-density", 2*time.Second)
	if button.Props.Role != core.RoleButton || button.Props.Label != i18n.T(i18n.SettingsInfoA11y) {
		t.Fatalf("info button role/label = %v/%q, want button with %q", button.Props.Role, button.Props.Label, i18n.T(i18n.SettingsInfoA11y))
	}
	if len(button.Children) != 1 || button.Children[0].Kind != nsgotest.KindCanvas {
		t.Fatal("info button should render its static question-mark glyph on the first frame")
	}
	hint := i18n.T(i18n.SettingsDensityHint)

	app.Focus("id:settings-info-density")
	app.WaitFor("text:"+hint, 2*time.Second)
	app.Key("escape")
	app.WaitForGone("text:"+hint, 2*time.Second)
}

func TestSettingsInfoCardsWrapLongHintsWithinMacOSWidth(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: infoTestSettings(), Version: "2.0.0"})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))

	app.Press("id:settings-tab-interaction")
	hint := i18n.T(i18n.SettingsInteractionIntroWindows)
	openSettingsInfo(t, app, "settings-info-interaction", hint)
	text := app.Find("text:" + hint)
	if width := float64(text.Frame.Size.Width); width > float64(settingsInfoMaxWidth)-24 {
		t.Fatalf("hint text width = %v, want wrapped within %v", width, float64(settingsInfoMaxWidth)-24)
	}
	if height := float64(text.Frame.Size.Height); height <= 17 {
		t.Fatalf("long hint size = %vx%v, want wrapped onto multiple lines", text.Frame.Size.Width, text.Frame.Size.Height)
	}
	closeSettingsInfo(t, app, hint)
}
