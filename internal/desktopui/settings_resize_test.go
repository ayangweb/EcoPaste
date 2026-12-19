package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSettingsWindowReportsPageHeightForHostResize(t *testing.T) {
	settings := &fakeSettings{values: presentation.SettingsValues{
		Theme: "auto", Language: "en-US", Sort: "updatedAtDesc",
	}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: settings, Version: "2.0.0"})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 620))
	app.WaitFor("id:settings-tab-general", 2*time.Second)
	if settings.resizeScope == nil {
		t.Fatal("settings host did not receive the window scope")
	}
	app.WaitUntil(2*time.Second, func() bool { return settings.resizeCalls.Load() > 0 })
	generalHeight := settings.resizeHeight.Load()
	if generalHeight <= 0 {
		t.Fatalf("general page height = %d, want > 0", generalHeight)
	}
	app.Press("id:settings-tab-interaction")
	app.WaitUntil(2*time.Second, func() bool {
		return settings.resizeHeight.Load() != generalHeight
	})
}
