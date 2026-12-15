package app

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestApplyAppLanguageFollowsSystemAfterExplicitChoice(t *testing.T) {
	previous := i18n.Current()
	t.Cleanup(func() { i18n.SetLanguage(string(previous)) })

	nsgotest.StartApp(t, func(app *core.Scope) {
		i18n.Bind(app)
		if got := applyAppLanguage(app, string(i18n.LanguageEnUS)); got != i18n.LanguageEnUS {
			t.Errorf("explicit en-US resolved %q", got)
		}
		if got := applyAppLanguage(app, string(i18n.LanguageAuto)); got != i18n.LanguageZhCN {
			t.Errorf("auto after en-US resolved %q, want system zh-CN", got)
		}
	}, nsgotest.Locale("zh-Hans-CN"))
}
