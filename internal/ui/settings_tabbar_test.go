package ui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSettingsTabBarFollowsAppearanceChanges(t *testing.T) {
	model := &settingsNoticeModel{}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(cx, model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))

	var hasDrawingColor func(view *nsgotest.View, want core.Color) bool
	hasDrawingColor = func(view *nsgotest.View, want core.Color) bool {
		if view == nil {
			return false
		}
		if view.Kind == nsgotest.KindCanvas && view.Drawing != nil {
			for _, op := range view.Drawing.Ops {
				if core.Color(op.Color) == want {
					return true
				}
			}
		}
		for _, child := range view.Children {
			if hasDrawingColor(child, want) {
				return true
			}
		}
		return false
	}
	var titleText func(view *nsgotest.View) *nsgotest.View
	titleText = func(view *nsgotest.View) *nsgotest.View {
		if view == nil {
			return nil
		}
		if view.Kind == nsgotest.KindText {
			return view
		}
		for _, child := range view.Children {
			if found := titleText(child); found != nil {
				return found
			}
		}
		return nil
	}
	tabTitleColor := func(id string) core.Color {
		if title := titleText(app.Find("id:settings-tab-" + id)); title != nil {
			return title.TextStyle.Color
		}
		return 0
	}

	app.WaitFor("id:settings-tab-general", 2*time.Second)
	generalTitle := titleText(app.Find("id:settings-tab-general"))
	aboutTitle := titleText(app.Find("id:settings-tab-about"))
	if generalTitle == nil || aboutTitle == nil {
		t.Fatal("settings tab titles did not render")
	}
	if got := app.Find("id:settings-tab-general").Style.Background; got != core.RGBA(0x5393FF, 0.13) {
		t.Fatalf("light active tab background = %v, want %v", got, core.RGBA(0x5393FF, 0.13))
	}
	if got := generalTitle.TextStyle.Color; got != core.RGB(0x3478F6) {
		t.Fatalf("light active tab title color = %v, want %v", got, core.RGB(0x3478F6))
	}
	if got := aboutTitle.TextStyle.Color; got != core.RGB(0x6E6E73) {
		t.Fatalf("light inactive tab title color = %v, want %v", got, core.RGB(0x6E6E73))
	}
	if !hasDrawingColor(app.Find("id:settings-tab-general"), core.RGB(0x3478F6)) {
		t.Fatal("light active tab icon does not use the light accent color")
	}
	if !hasDrawingColor(app.Find("id:settings-tab-about"), core.RGB(0x8E8E93)) {
		t.Fatal("light inactive tab icon does not use the light icon color")
	}

	app.SetEnvironment(core.Environment{
		OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true,
	})
	app.WaitUntil(2*time.Second, func() bool {
		return tabTitleColor("about") == core.RGB(0x98989D)
	})
	if got := app.Find("id:settings-tab-general").Style.Background; got != core.RGBA(0x5393FF, 0.20) {
		t.Fatalf("dark active tab background = %v, want %v", got, core.RGBA(0x5393FF, 0.20))
	}
	if got := tabTitleColor("general"); got != core.RGB(0x64A8FF) {
		t.Fatalf("dark active tab title color = %v, want %v", got, core.RGB(0x64A8FF))
	}
	if got := tabTitleColor("about"); got != core.RGB(0x98989D) {
		t.Fatalf("dark inactive tab title color = %v, want %v", got, core.RGB(0x98989D))
	}
	if !hasDrawingColor(app.Find("id:settings-tab-general"), core.RGB(0x64A8FF)) {
		t.Fatal("dark active tab icon does not use the dark accent color")
	}
	if !hasDrawingColor(app.Find("id:settings-tab-about"), core.RGB(0x98989D)) {
		t.Fatal("dark inactive tab icon does not use the dark icon color")
	}

	app.SetEnvironment(core.Environment{
		OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: false,
	})
	app.WaitUntil(2*time.Second, func() bool {
		return tabTitleColor("about") == core.RGB(0x6E6E73)
	})
	if !hasDrawingColor(app.Find("id:settings-tab-about"), core.RGB(0x8E8E93)) {
		t.Fatal("inactive tab icon did not return to the light icon color")
	}
}
