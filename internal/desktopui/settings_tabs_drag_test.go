package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSettingsTabBarDragFollowsModel(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US",
	}}
	for _, drag := range []bool{false, true} {
		model := Model{Settings: settingsModel, Version: "2.0.0", SettingsWindowDrag: drag}
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return SettingsWindow(model)(cx)
		}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))

		bar := app.WaitFor("id:settings-tab-bar", 2*time.Second)
		want := core.WindowDragInherit
		if drag {
			want = core.WindowDragOn
		}
		if bar.Props.WindowDrag != want {
			t.Fatalf("settings tab bar WindowDrag = %v with SettingsWindowDrag=%v, want %v", bar.Props.WindowDrag, drag, want)
		}
		app.Press("id:settings-tab-about")
		app.WaitUntil(2*time.Second, func() bool {
			return app.Find("id:settings-tab-about").Style.Background != 0
		})
		if app.Find("id:settings-tab-about").Style.Background == 0 {
			t.Fatalf("tab press did not switch pages with SettingsWindowDrag=%v", drag)
		}
	}
}
