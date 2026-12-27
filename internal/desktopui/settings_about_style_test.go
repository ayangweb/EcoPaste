package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

// TestSettingsAboutActionsAreTextLinks mirrors macOS settingsButtonLink:
// about-page actions carry no fill in any state and blend their accent text
// lighter under the pointer and darker while pressed.
func TestSettingsAboutActionsAreTextLinks(t *testing.T) {
	theme := core.DefaultTheme()
	settingsModel := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US"}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: settingsModel, Version: "2.0.0"})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-about")
	app.WaitFor("id:settings-about-card", 2*time.Second)

	accent := theme.Light.Accent
	ids := []string{
		"settings-about-update",
		"settings-about-source",
		"settings-about-feedback",
		"settings-about-diagnostics",
		"settings-about-logs",
	}
	for _, id := range ids {
		link := app.Find("id:" + id)
		if link.Style.Background != 0 {
			t.Fatalf("%s background at rest = %v, want none", id, link.Style.Background)
		}
		if link.Style.BorderWidth != 0 {
			t.Fatalf("%s border at rest = %v, want none", id, link.Style.BorderWidth)
		}
		if got := link.Children[0].TextStyle.Color; got != accent {
			t.Fatalf("%s text color = %v, want accent %v", id, got, accent)
		}
	}

	update := "id:settings-about-update"
	app.Hover(update)
	if bg := app.Find(update).Style.Background; bg != 0 {
		t.Fatalf("hovered update link background = %v, want none", bg)
	}
	if got, want := app.Find(update).Children[0].TextStyle.Color, ui.Mix(accent, ui.White(1), aboutLinkHover); got != want {
		t.Fatalf("hovered update link text color = %v, want %v", got, want)
	}
	app.HoverOut()

	finger := app.Touch(update, core.Point{X: 10, Y: 10})
	if bg := app.Find(update).Style.Background; bg != 0 {
		t.Fatalf("pressed update link background = %v, want none", bg)
	}
	if got, want := app.Find(update).Children[0].TextStyle.Color, ui.Mix(accent, ui.Black(1), aboutLinkPressed); got != want {
		t.Fatalf("pressed update link text color = %v, want %v", got, want)
	}
	finger.Lift()

	app.SetEnvironment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true})
	if got := app.Find(update).Children[0].TextStyle.Color; got != theme.Dark.Accent {
		t.Fatalf("dark update link text color = %v, want %v", got, theme.Dark.Accent)
	}
}
