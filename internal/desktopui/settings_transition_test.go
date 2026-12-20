package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func startSettingsTransitionTest(t *testing.T, env core.Environment) (*nsgotest.App, *desktop.Window) {
	t.Helper()
	settings := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US", Sort: "updatedAtDesc",
	}}
	var window *desktop.Window
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
			if window == nil {
				window = cx.CurrentWindow()
			}
			return SettingsWindow(Model{Settings: settings, Version: "2.0.0"})(cx)
		})
	}, nsgotest.Environment(env), nsgotest.Size(480, 620), nsgotest.ManualFrames())
	return app, window
}

func settingsTransitionEnv() core.Environment {
	return core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}
}

func TestSettingsPageFadesInOnTabSwitch(t *testing.T) {
	app, _ := startSettingsTransitionTest(t, settingsTransitionEnv())
	app.WaitFor("id:settings-tab-general", 2*time.Second)
	if got := app.Animated("id:settings-page").Opacity; got != 1 {
		t.Fatalf("initial page opacity = %v, want 1", got)
	}

	app.Press("id:settings-tab-interaction")
	if got := app.Animated("id:settings-page").Opacity; got != 0 {
		t.Fatalf("page opacity after tab switch = %v, want 0", got)
	}
	app.Advance(settingsPageTransitionDuration / 2)
	mid := app.Animated("id:settings-page").Opacity
	if mid <= 0.5 || mid >= 1 {
		t.Fatalf("mid-fade page opacity = %v, want easeOut progress between 0.5 and 1", mid)
	}
	app.Advance(settingsPageTransitionDuration / 2)
	if got := app.Animated("id:settings-page").Opacity; got != 1 {
		t.Fatalf("settled page opacity = %v, want 1", got)
	}
}

func TestSettingsPageFadeSkipsUnderReduceMotion(t *testing.T) {
	env := settingsTransitionEnv()
	env.ReduceMotion = true
	app, _ := startSettingsTransitionTest(t, env)
	app.WaitFor("id:settings-tab-general", 2*time.Second)
	app.Press("id:settings-tab-interaction")
	if got := app.Animated("id:settings-page").Opacity; got != 1 {
		t.Fatalf("reduced-motion page opacity = %v, want 1 immediately", got)
	}
}

func TestSettingsPageFadeSkipsWhileHidden(t *testing.T) {
	app, window := startSettingsTransitionTest(t, settingsTransitionEnv())
	app.WaitFor("id:settings-tab-general", 2*time.Second)
	if window == nil {
		t.Fatal("settings window scope has no window")
	}
	app.Post(window.Hide)
	app.Settle()
	app.Press("id:settings-tab-interaction")
	if got := app.Animated("id:settings-page").Opacity; got != 1 {
		t.Fatalf("hidden-window page opacity = %v, want 1 immediately", got)
	}
}
