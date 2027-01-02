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
	white := core.RGB(0xFFFFFF)
	black := core.RGB(0x000000)
	lightPalette := ui.Palette{Text: theme.Light.Text}
	light := panelLabelInk(lightPalette, false)
	unselected := capsuleTokensFor(light, false, false)
	if unselected.rest != ui.Alpha(white, 0) || unselected.hover != ui.Alpha(white, 0.30) || unselected.ink != ui.Alpha(black, 0.66) {
		t.Fatalf("light unselected tokens = %+v, want clear rest, 30%% white hover fill and 66%% black ink", unselected)
	}
	selected := capsuleTokensFor(light, true, false)
	if selected.rest != ui.Alpha(white, 0.62) || selected.hover != ui.Alpha(white, 0.62) || selected.ink != light {
		t.Fatalf("light selected tokens = %+v, want steady 62%% white fill and full label ink", selected)
	}

	dark := theme.Dark.Text
	unselected = capsuleTokensFor(dark, false, true)
	if unselected.rest != ui.Alpha(white, 0) || unselected.hover != ui.Alpha(white, 0.08) || unselected.ink != ui.Alpha(dark, 0.66) {
		t.Fatalf("dark unselected tokens = %+v, want clear rest, 8%% white hover fill and 66%% ink", unselected)
	}
	selected = capsuleTokensFor(dark, true, true)
	if selected.rest != ui.Alpha(white, 0.18) || selected.hover != ui.Alpha(white, 0.18) || selected.ink != dark {
		t.Fatalf("dark selected tokens = %+v, want steady 18%% white fill and full ink", selected)
	}
}

func TestPanelCapsuleSelectionUsesNeutralFill(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()},
	}}
	app := startPanel(t, Model{History: history})
	theme := core.DefaultTheme()
	lightPalette := ui.Palette{Text: theme.Light.Text}
	text := panelLabelInk(lightPalette, false)
	white := core.RGB(0xFFFFFF)
	black := core.RGB(0x000000)

	all := app.WaitFor("id:capsule-all", 2*time.Second)
	if all.Style.Background != ui.Alpha(white, 0.62) {
		t.Fatalf("selected capsule fill = %v, want 62%% white", all.Style.Background)
	}
	allLabel := app.Find("id:capsule-all >> text:" + i18n.T(i18n.PanelAll))
	if allLabel.TextStyle.Color != text {
		t.Fatalf("selected capsule ink = %v, want %v", allLabel.TextStyle.Color, text)
	}
	allDot := app.WaitFor("id:capsule-all-dot", 2*time.Second)
	if allDot.Style.Background != panelTertiaryInk(lightPalette, false) {
		t.Fatalf("all dot = %v, want panel tertiary ink %v", allDot.Style.Background, panelTertiaryInk(lightPalette, false))
	}

	fav := app.WaitFor("id:capsule-favorite", 2*time.Second)
	if fav.Style.Background != ui.Alpha(white, 0) {
		t.Fatalf("unselected capsule fill = %v, want transparent", fav.Style.Background)
	}
	favLabel := app.Find("id:capsule-favorite >> text:" + i18n.T(i18n.PanelFavorites))
	if favLabel.TextStyle.Color != ui.Alpha(black, 0.66) {
		t.Fatalf("unselected capsule ink = %v, want 66%% black", favLabel.TextStyle.Color)
	}
	favDot := app.WaitFor("id:capsule-favorite-dot", 2*time.Second)
	if favDot.Style.Background != core.RGB(capsuleFavoriteDotLightHex) {
		t.Fatalf("favorite dot = %v, want light system pink #%06X", favDot.Style.Background, capsuleFavoriteDotLightHex)
	}
	if favDot.Frame.Size.Width != panelCapsuleLeadingDot || favDot.Frame.Size.Height != panelCapsuleLeadingDot {
		t.Fatalf("favorite dot size = %v x %v, want %d square", favDot.Frame.Size.Width, favDot.Frame.Size.Height, panelCapsuleLeadingDot)
	}

	app.Press("id:capsule-favorite")
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("id:capsule-favorite").Style.Background == ui.Alpha(white, 0.62)
	})
	if all := app.Find("id:capsule-all"); all.Style.Background != ui.Alpha(white, 0) {
		t.Fatalf("previous capsule fill = %v, want transparent", all.Style.Background)
	}
}

func TestPanelCapsuleAccentsAdaptToAppearance(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{{ID: "g-work", Name: "Work"}},
		items: []presentation.HistoryItem{{
			ID: "work-item", Kind: "text", Title: "Work clip", GroupID: "g-work",
		}},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("id:capsule-favorite-dot", 2*time.Second)
	app.WaitFor("id:capsule-group-g-work-dot", 2*time.Second)

	if got := app.Find("id:capsule-favorite-dot").Style.Background; got != core.RGB(capsuleFavoriteDotLightHex) {
		t.Fatalf("light favorite dot = %v, want #%06X", got, capsuleFavoriteDotLightHex)
	}
	if got := app.Find("id:capsule-group-g-work-dot").Style.Background; got != core.RGB(groupDotLightHex) {
		t.Fatalf("light group dot = %v, want #%06X", got, groupDotLightHex)
	}

	app.SetEnvironment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true})
	theme := core.DefaultTheme()
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("id:capsule-favorite-dot").Style.Background == core.RGB(capsuleFavoriteDotDarkHex) &&
			app.Find("id:capsule-group-g-work-dot").Style.Background == core.RGB(groupDotDarkHex)
	})
	if got := app.Find("id:capsule-favorite-dot").Style.Background; got != core.RGB(capsuleFavoriteDotDarkHex) {
		t.Fatalf("dark favorite dot = %v, want #%06X", got, capsuleFavoriteDotDarkHex)
	}
	if got := app.Find("id:capsule-group-g-work-dot").Style.Background; got != core.RGB(groupDotDarkHex) {
		t.Fatalf("dark group dot = %v, want #%06X", got, groupDotDarkHex)
	}
	all := app.Find("id:capsule-all")
	if all.Style.Background != ui.Alpha(core.RGB(0xFFFFFF), 0.18) {
		t.Fatalf("dark selected capsule fill = %v, want 18%% white", all.Style.Background)
	}
	allLabel := app.Find("id:capsule-all >> text:" + i18n.T(i18n.PanelAll))
	if allLabel.TextStyle.Color != theme.Dark.Text {
		t.Fatalf("dark selected capsule ink = %v, want %v", allLabel.TextStyle.Color, theme.Dark.Text)
	}
}

func TestPanelScrolledGroupDotAdaptsToAppearance(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{
			{ID: "g-work", Name: "Work"},
			{ID: "g-personal", Name: "Personal"},
			{ID: "g-projects", Name: "Projects"},
			{ID: "g-learning", Name: "Learning"},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("id:capsule-group-g-learning", 2*time.Second)
	app.Scroll("id:collection-scroll", 5000)
	dot := app.WaitFor("id:capsule-group-g-learning-dot", 2*time.Second)
	scrolledColors := groupDotPalette[presentation.GroupDotPaletteIndex(3)]
	if dot.Style.Background != core.RGB(scrolledColors.lightHex) {
		t.Fatalf("light scrolled group dot = %v, want #%06X", dot.Style.Background, scrolledColors.lightHex)
	}

	app.SetEnvironment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true})
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("id:capsule-group-g-learning-dot").Style.Background == core.RGB(scrolledColors.darkHex)
	})
	if got := app.Find("id:capsule-group-g-learning-dot").Style.Background; got != core.RGB(scrolledColors.darkHex) {
		t.Fatalf("dark scrolled group dot = %v, want #%06X", got, scrolledColors.darkHex)
	}
}

func TestPanelGroupDotsUseDistinctPaletteColors(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{
			{ID: "g-menyuan", Name: "门源"},
			{ID: "g-tips", Name: "攻略"},
		},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("id:capsule-group-g-menyuan-dot", 2*time.Second)
	app.WaitFor("id:capsule-group-g-tips-dot", 2*time.Second)

	first := groupDotPalette[presentation.GroupDotPaletteIndex(0)]
	second := groupDotPalette[presentation.GroupDotPaletteIndex(1)]
	if first == second {
		t.Fatal("neighboring group palette slots must differ")
	}
	if got := app.Find("id:capsule-group-g-menyuan-dot").Style.Background; got != core.RGB(first.lightHex) {
		t.Fatalf("first group dot = %v, want #%06X", got, first.lightHex)
	}
	if got := app.Find("id:capsule-group-g-tips-dot").Style.Background; got != core.RGB(second.lightHex) {
		t.Fatalf("second group dot = %v, want #%06X", got, second.lightHex)
	}

	app.SetEnvironment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true})
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("id:capsule-group-g-menyuan-dot").Style.Background == core.RGB(first.darkHex) &&
			app.Find("id:capsule-group-g-tips-dot").Style.Background == core.RGB(second.darkHex)
	})
}
