package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func firstTint(view *nsgotest.View) core.Color {
	if view == nil {
		return 0
	}
	if view.Kind == nsgotest.KindCanvas && view.Drawing != nil {
		for _, op := range view.Drawing.Ops {
			if op.Color != 0 {
				return core.Color(op.Color)
			}
		}
	}
	if view.Style.TintColor != 0 {
		return view.Style.TintColor
	}
	for _, child := range view.Children {
		if tint := firstTint(child); tint != 0 {
			return tint
		}
	}
	return 0
}

func TestPanelFilterIconUsesSecondaryIdleAndAccentActiveInBothThemes(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "text", Kind: "text", Title: "Text clip"},
		{ID: "image", Kind: "image", Title: "Image clip"},
	}}
	app := startPanel(t, Model{History: history})
	theme := core.DefaultTheme()
	lightIdle := panelSecondaryInk(ui.Palette{Text: theme.Light.Text}, false)
	darkIdle := panelSecondaryInk(ui.Palette{Text: theme.Dark.Text}, true)

	tint := firstTint(app.Find("id:history-filter"))
	if tint != lightIdle {
		t.Fatalf("light idle filter tint = %v, want secondary ink %v", tint, lightIdle)
	}

	app.SetEnvironment(core.Environment{
		OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true,
	})
	app.WaitUntil(2*time.Second, func() bool {
		return firstTint(app.Find("id:history-filter")) == darkIdle
	})
	if got := firstTint(app.Find("id:history-filter")); got != darkIdle {
		t.Fatalf("dark idle filter tint = %v, want secondary ink %v", got, darkIdle)
	}

	app.Press("id:history-filter")
	app.WaitFor("id:filter-image", 2*time.Second)
	app.Press("id:filter-image")
	app.WaitUntil(2*time.Second, func() bool {
		return firstTint(app.Find("id:history-filter")) == theme.Dark.Accent
	})
	if got := firstTint(app.Find("id:history-filter")); got != theme.Dark.Accent {
		t.Fatalf("dark active filter tint = %v, want accent %v", got, theme.Dark.Accent)
	}

	app.SetEnvironment(core.Environment{
		OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive,
	})
	app.WaitUntil(2*time.Second, func() bool {
		return firstTint(app.Find("id:history-filter")) == theme.Light.Accent
	})
	if got := firstTint(app.Find("id:history-filter")); got != theme.Light.Accent {
		t.Fatalf("light active filter tint = %v, want accent %v", got, theme.Light.Accent)
	}
}
