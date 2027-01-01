package desktopui

import (
	"fmt"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPanelTimeFormatRefreshesWhileOpen(t *testing.T) {
	for _, os := range []core.OS{core.OSWindows, core.OSLinux} {
		t.Run(string(os), func(t *testing.T) {
			created := time.Now().Add(-90 * time.Minute)
			history := &fakeHistory{
				items: []presentation.HistoryItem{{
					ID: "one", Kind: "text", Title: "Timestamp", CreatedAt: created,
					TimeFormat: settings.TimeFormatRelative,
				}},
				updates: make(chan struct{}, 1),
			}
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return ClipboardPanel(Model{History: history})(cx)
			}, nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop}), nsgotest.Size(420, 612))
			relative := i18n.T(i18n.KindText) + " · " + i18n.Tf(i18n.TimeHoursAgo, 1)
			absolute := i18n.T(i18n.KindText) + " · " + created.Local().Format(time.DateTime)
			app.WaitFor("text:"+relative, 2*time.Second)
			for _, change := range []struct {
				format settings.TimeFormat
				want   string
				stale  string
			}{
				{settings.TimeFormatAbsolute, absolute, relative},
				{settings.TimeFormatRelative, relative, absolute},
			} {
				history.mu.Lock()
				history.items[0].TimeFormat = change.format
				history.mu.Unlock()
				history.updates <- struct{}{}
				app.WaitFor("text:"+change.want, 2*time.Second)
				app.WaitForGone("text:"+change.stale, 2*time.Second)
			}
		})
	}
}

func TestTimeFormatSharesListDisplayCard(t *testing.T) {
	defer i18n.SetLanguage("en-US")
	for _, language := range []string{"en-US", "zh-CN"} {
		for _, os := range []core.OS{core.OSWindows, core.OSLinux} {
			t.Run(fmt.Sprintf("%s/%s", language, os), func(t *testing.T) {
				i18n.SetLanguage(language)
				model := &fakeSettings{values: presentation.SettingsValues{
					Theme: "auto", Language: language, Density: "standard", TimeFormat: "relative",
				}}
				app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
					return SettingsWindow(Model{Settings: model})(cx)
				}, nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop}), nsgotest.Size(480, 900))
				app.Press("id:settings-tab-appearance")
				density := app.WaitFor("text:"+i18n.T(i18n.SettingsDensityLevel), 2*time.Second)
				format := app.WaitFor("text:"+i18n.T(i18n.SettingsTimeFormat), 2*time.Second)
				if density.Parent.Parent.Parent != format.Parent.Parent.Parent {
					t.Fatal("density and time format are in different cards")
				}
				if absoluteOriginY(format) <= absoluteOriginY(density) {
					t.Fatal("time format should follow density")
				}
				hint := i18n.T(i18n.SettingsDensityHint)
				if app.Exists("text:" + hint) {
					t.Fatal("list display help is visible before opening its question mark")
				}
				openSettingsInfo(t, app, "settings-info-density", hint)
				if text := app.Find("text:" + hint); text.Parent == nil || len(text.Parent.Children) != 1 {
					t.Fatal("list display help should contain only its purpose")
				}
				closeSettingsInfo(t, app, hint)
			})
		}
	}
}
