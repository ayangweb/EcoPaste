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
			{"settings-info-default-pinned", i18n.SettingsDefaultPinnedHint, ""},
			{"settings-info-left-click", i18n.SettingsInteractionIntro, ""},
			{"settings-info-middle-click-open", i18n.SettingsMiddleClickOpenHint, ""},
			{"settings-info-middle-click-action", i18n.SettingsMiddleClickActionHint, ""},
			{"settings-info-update-on-reuse", i18n.SettingsUpdateOnReuseHint, ""},
			{"settings-info-note-display", i18n.SettingsNoteDisplayHint, ""},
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
			} else if text := app.Find("text:" + hint); text.Parent == nil || len(text.Parent.Children) != 1 {
				t.Fatalf("%s: purpose-only help card contains extra detail rows", item.id)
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

	for _, item := range []struct {
		tab  string
		id   string
		hint i18n.Key
	}{
		{"appearance", "settings-info-density", i18n.SettingsDensityHint},
		{"interaction", "settings-info-default-pinned", i18n.SettingsDefaultPinnedHint},
		{"interaction", "settings-info-left-click", i18n.SettingsInteractionIntro},
		{"interaction", "settings-info-middle-click-open", i18n.SettingsMiddleClickOpenHint},
		{"interaction", "settings-info-middle-click-action", i18n.SettingsMiddleClickActionHint},
		{"interaction", "settings-info-note-display", i18n.SettingsNoteDisplayHint},
	} {
		app.Press("id:settings-tab-" + item.tab)
		button := app.WaitFor("id:"+item.id, 2*time.Second)
		if button.Props.Role != core.RoleButton || button.Props.Label != i18n.T(i18n.SettingsInfoA11y) {
			t.Fatalf("%s: info button role/label = %v/%q, want button with %q", item.id, button.Props.Role, button.Props.Label, i18n.T(i18n.SettingsInfoA11y))
		}
		if len(button.Children) != 1 || button.Children[0].Kind != nsgotest.KindCanvas {
			t.Fatalf("%s: info button should render its static question-mark glyph on the first frame", item.id)
		}
		hint := i18n.T(item.hint)
		if app.Exists("text:" + hint) {
			t.Fatalf("%s: hint is visible before the question mark receives focus", item.id)
		}
		app.Focus("id:" + item.id)
		app.WaitFor("text:"+hint, 2*time.Second)
		app.Key("escape")
		app.WaitForGone("text:"+hint, 2*time.Second)
	}
}

func TestSettingsInfoCardsWrapLongHintsWithinMacOSWidth(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: infoTestSettings(), Version: "2.0.0"})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))

	app.Press("id:settings-tab-interaction")
	hint := i18n.T(i18n.SettingsUpdateOnReuseHint)
	openSettingsInfo(t, app, "settings-info-update-on-reuse", hint)
	text := app.Find("text:" + hint)
	if width := float64(text.Frame.Size.Width); width > float64(settingsInfoMaxWidth)-24 {
		t.Fatalf("hint text width = %v, want wrapped within %v", width, float64(settingsInfoMaxWidth)-24)
	}
	if height := float64(text.Frame.Size.Height); height <= 17 {
		t.Fatalf("long hint size = %vx%v, want wrapped onto multiple lines", text.Frame.Size.Width, text.Frame.Size.Height)
	}
	closeSettingsInfo(t, app, hint)
}
