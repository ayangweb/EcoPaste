package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestHistoryRowCardStyleMatchesMacOS(t *testing.T) {
	theme := core.DefaultTheme()
	light := ui.Palette{
		Text:     theme.Light.Text,
		Accent:   theme.Light.Accent,
		OnAccent: theme.Light.AccentText,
	}
	style := historyRowStyle(light, false)
	if style.Background != ui.Alpha(light.Text, 0.04) {
		t.Fatalf("light idle fill = %v, want 4%% text alpha", style.Background)
	}
	if style.Hover == nil || style.Hover.Background != ui.Alpha(light.Text, 0.09) {
		t.Fatalf("light hover fill = %+v, want 9%% text alpha", style.Hover)
	}
	if style.Selected == nil || style.Selected.Background != core.RGB(historyRowSelectionLightHex) || style.Selected.Color != light.OnAccent {
		t.Fatalf("light selected style = %+v, want macOS selected-content fill with on-accent ink", style.Selected)
	}

	dark := ui.Palette{
		Text:     theme.Dark.Text,
		Accent:   theme.Dark.Accent,
		OnAccent: theme.Dark.AccentText,
	}
	style = historyRowStyle(dark, true)
	if style.Background != ui.Alpha(dark.Text, 0.06) {
		t.Fatalf("dark idle fill = %v, want 6%% text alpha", style.Background)
	}
	if style.Hover == nil || style.Hover.Background != ui.Alpha(dark.Text, 0.12) {
		t.Fatalf("dark hover fill = %+v, want 12%% text alpha", style.Hover)
	}
	if style.Selected == nil || style.Selected.Background != core.RGB(historyRowSelectionDarkHex) || style.Selected.Color != dark.OnAccent {
		t.Fatalf("dark selected style = %+v, want macOS selected-content fill with on-accent ink", style.Selected)
	}
}

func TestPanelRowSelectedTextSwitchesToAlternateInk(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "First clip\nFirst preview", CreatedAt: time.Now()},
		{ID: "two", Kind: "text", Title: "Second clip", CreatedAt: time.Now()},
	}}
	app := startPanel(t, Model{History: history})
	title := app.WaitFor("text:First clip", 2*time.Second)
	app.WaitFor("text:First preview", 2*time.Second)
	theme := core.DefaultTheme()
	onAccent := theme.Light.AccentText
	if title.TextStyle.Color != onAccent {
		t.Fatalf("selected title color = %v, want on-accent %v", title.TextStyle.Color, onAccent)
	}
	second := app.WaitFor("text:Second clip", 2*time.Second)
	if second.TextStyle.Color != theme.Light.Text {
		t.Fatalf("unselected title color = %v, want text %v", second.TextStyle.Color, theme.Light.Text)
	}
	if preview := app.Find("text:First preview"); preview.TextStyle.Color != ui.Alpha(onAccent, 0.9) {
		t.Fatalf("selected preview color = %v, want 90%% on-accent", preview.TextStyle.Color)
	}

	app.Key("down")
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("text:Second clip").TextStyle.Color == onAccent
	})
	if first := app.Find("text:First clip"); first.TextStyle.Color != theme.Light.Text {
		t.Fatalf("previous title color = %v, want normal text %v", first.TextStyle.Color, theme.Light.Text)
	}
	if preview := app.Find("text:First preview"); preview.TextStyle.Color != theme.Light.TextMuted {
		t.Fatalf("previous preview color = %v, want muted %v", preview.TextStyle.Color, theme.Light.TextMuted)
	}
}
