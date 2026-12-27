package desktopui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestShortcutKeyLabelsStayEnglishInChineseUI(t *testing.T) {
	UseEnglishKeyLabels()
	settingsModel := newShortcutTestSettings()
	settingsModel.values.Language = "zh-CN"
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	env := core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Locale: "zh-CN"}
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Environment(env), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-shortcuts")

	app.WaitFor("id:settings-shortcut-window-paste >> text:Enter", 2*time.Second)
	app.WaitFor("id:settings-shortcut-window-preview >> text:Space", 2*time.Second)
	app.WaitFor("id:settings-shortcut-window-delete >> text:Backspace", 2*time.Second)
}
