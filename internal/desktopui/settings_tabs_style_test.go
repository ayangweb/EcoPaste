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

func TestSettingsTabBarUsesThemeTokens(t *testing.T) {
	theme := core.DefaultTheme()
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US",
	}}
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))

	general := app.WaitFor("id:settings-tab-general", 2*time.Second)
	if general.Style.Background != ui.Alpha(theme.Light.Accent, 0.13) {
		t.Fatalf("active tab background = %v, want accent tint", general.Style.Background)
	}
	generalTitle := app.Find("id:settings-tab-general >> text:" + i18n.T(i18n.SettingsTabGeneral))
	if generalTitle.TextStyle.Color != theme.Light.Accent {
		t.Fatalf("active tab title color = %v, want %v", generalTitle.TextStyle.Color, theme.Light.Accent)
	}

	about := app.Find("id:settings-tab-about")
	if about.Style.Background != 0 {
		t.Fatalf("inactive tab background = %v, want none", about.Style.Background)
	}
	aboutTitle := app.Find("id:settings-tab-about >> text:" + i18n.T(i18n.SettingsTabAbout))
	if aboutTitle.TextStyle.Color != theme.Light.TextMuted {
		t.Fatalf("inactive tab title color = %v, want %v", aboutTitle.TextStyle.Color, theme.Light.TextMuted)
	}

	app.Press("id:settings-tab-about")
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("id:settings-tab-about").Style.Background != 0
	})
	if bg := app.Find("id:settings-tab-general").Style.Background; bg != 0 {
		t.Fatalf("previous tab background = %v, want none after switching", bg)
	}
	if color := app.Find("id:settings-tab-about >> text:" + i18n.T(i18n.SettingsTabAbout)).TextStyle.Color; color != theme.Light.Accent {
		t.Fatalf("new active tab title color = %v, want %v", color, theme.Light.Accent)
	}
}
