package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestCapsuleTokensMatchMacOS(t *testing.T) {
	theme := core.DefaultTheme()
	light := theme.Light.Text
	unselected := capsuleTokensFor(light, false, false)
	if unselected.rest != ui.Alpha(light, 0.04) || unselected.hover != ui.Alpha(light, 0.07) || unselected.ink != ui.Alpha(light, 0.66) {
		t.Fatalf("light unselected tokens = %+v, want 4%%/7%% fill and 66%% ink", unselected)
	}
	selected := capsuleTokensFor(light, true, false)
	if selected.rest != ui.Alpha(light, 0.10) || selected.hover != ui.Alpha(light, 0.13) || selected.ink != light {
		t.Fatalf("light selected tokens = %+v, want 10%%/13%% fill and full ink", selected)
	}

	dark := theme.Dark.Text
	unselected = capsuleTokensFor(dark, false, true)
	if unselected.rest != ui.Alpha(dark, 0.06) || unselected.hover != ui.Alpha(dark, 0.10) || unselected.ink != ui.Alpha(dark, 0.66) {
		t.Fatalf("dark unselected tokens = %+v, want 6%%/10%% fill and 66%% ink", unselected)
	}
	selected = capsuleTokensFor(dark, true, true)
	if selected.rest != ui.Alpha(dark, 0.14) || selected.hover != ui.Alpha(dark, 0.18) || selected.ink != dark {
		t.Fatalf("dark selected tokens = %+v, want 14%%/18%% fill and full ink", selected)
	}
}

func TestPanelCapsuleSelectionUsesNeutralFill(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()},
	}}
	app := startPanel(t, Model{History: history})
	theme := core.DefaultTheme()
	text := theme.Light.Text

	all := app.WaitFor("id:capsule-all", 2*time.Second)
	if all.Style.Background != ui.Alpha(text, 0.10) {
		t.Fatalf("selected capsule fill = %v, want 10%% text alpha", all.Style.Background)
	}
	allLabel := app.Find("id:capsule-all >> text:" + i18n.T(i18n.PanelAll))
	if allLabel.TextStyle.Color != text {
		t.Fatalf("selected capsule ink = %v, want %v", allLabel.TextStyle.Color, text)
	}

	fav := app.WaitFor("id:capsule-favorite", 2*time.Second)
	if fav.Style.Background != ui.Alpha(text, 0.04) {
		t.Fatalf("unselected capsule fill = %v, want 4%% text alpha", fav.Style.Background)
	}
	favLabel := app.Find("id:capsule-favorite >> text:" + i18n.T(i18n.PanelFavorites))
	if favLabel.TextStyle.Color != ui.Alpha(text, 0.66) {
		t.Fatalf("unselected capsule ink = %v, want 66%% text alpha", favLabel.TextStyle.Color)
	}

	app.Press("id:capsule-favorite")
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("id:capsule-favorite").Style.Background == ui.Alpha(text, 0.10)
	})
	if all := app.Find("id:capsule-all"); all.Style.Background != ui.Alpha(text, 0.04) {
		t.Fatalf("previous capsule fill = %v, want 4%% text alpha", all.Style.Background)
	}
}
