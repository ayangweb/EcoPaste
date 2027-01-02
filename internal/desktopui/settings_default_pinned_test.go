package desktopui

import (
	"fmt"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDefaultPinnedSettingAppliesWithoutChangingOtherWindowOptions(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		WindowPosition: "center", ClearFiltersOnOpen: true, ScrollToTopOnOpen: true,
	}}
	applied := make(chan bool, 2)
	settingsModel.applyFn = func(path string, value any) {
		if path != "window.defaultPinned" {
			t.Errorf("unexpected setting path %q", path)
			return
		}
		settingsModel.values.DefaultPinned = value.(bool)
		applied <- value.(bool)
	}
	var app *nsgotest.App
	model := Model{Settings: settingsModel}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-interaction")
	selector := func() string {
		title := app.WaitFor("text:"+i18n.T(i18n.SettingsDefaultPinned), 2*time.Second)
		return fmt.Sprintf("view:%d >> role:switch", title.Parent.Parent.ID)
	}
	if app.Find(selector()).Props.Checked {
		t.Fatal("default pin setting should start unchecked")
	}
	for _, enabled := range []bool{true, false} {
		app.Press(selector())
		if got := waitEvent(t, app, applied); got != enabled {
			t.Fatalf("applied=%v, want %v", got, enabled)
		}
		app.Settle()
		if got := app.Find(selector()).Props.Checked; got != enabled {
			t.Fatalf("checked=%v, want %v", got, enabled)
		}
		if v := settingsModel.values; v.WindowPosition != "center" || !v.ClearFiltersOnOpen || !v.ScrollToTopOnOpen {
			t.Fatal("default pin changed other window options")
		}
	}
}
