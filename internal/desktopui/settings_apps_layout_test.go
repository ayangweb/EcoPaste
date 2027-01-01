package desktopui

import (
	"fmt"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestSettingsSourceAppWindowShortcutRuleFits(t *testing.T) {
	defer i18n.SetLanguage("en-US")
	for _, language := range []string{"en-US", "zh-CN"} {
		for _, os := range []core.OS{core.OSWindows, core.OSLinux} {
			t.Run(fmt.Sprintf("%s/%s", language, os), func(t *testing.T) {
				i18n.SetLanguage(language)
				for _, dark := range []bool{false, true} {
					var state *settingsState
					app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
						if state == nil {
							state = newSettingsState(cx, Model{Settings: infoTestSettings()})
						}
						return core.View{
							Style:    core.Style{Width: core.Pt(sourceAppRulesWidth), Padding: core.All(13)},
							Children: sourceAppRuleNodes(cx, state, 0, infoTestSettings().values.Apps[0], ui.ColorsOf(cx), func() bool { return false }),
						}
					}, nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop, Dark: dark}), nsgotest.Size(480, 900))
					label := app.WaitFor("id:settings-app-rule-0-blockWake >> text:"+i18n.T(i18n.SettingsAppModeBlockWake), 2*time.Second)
					labelRight := absoluteOriginX(label) + float64(label.Frame.Size.Width)
					if labelRight > float64(sourceAppRulesWidth)-13 {
						t.Fatalf("dark=%v: shortcut-rule label ends at %v outside panel content ending at %v", dark, labelRight, sourceAppRulesWidth-13)
					}
				}
			})
		}
	}
}
