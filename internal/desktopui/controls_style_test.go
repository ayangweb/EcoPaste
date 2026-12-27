package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestPanelIconButtonFillMatchesMacOS(t *testing.T) {
	theme := core.DefaultTheme()
	style := iconButtonStateStyle(theme.Light.Text)
	if style.Background != 0 {
		t.Fatalf("icon button resting background = %v, want none", style.Background)
	}
	if style.Hover == nil || style.Hover.Background != ui.Alpha(theme.Light.Text, iconButtonHoverAlpha) {
		t.Fatalf("icon button hover = %+v, want %v%% label tint", style.Hover, iconButtonHoverAlpha*100)
	}
	if style.Pressed == nil || style.Pressed.Background != ui.Alpha(theme.Light.Text, iconButtonPressedAlpha) {
		t.Fatalf("icon button pressed = %+v, want %v%% label tint", style.Pressed, iconButtonPressedAlpha*100)
	}
	if iconButtonCornerRadius != 6 || iconButtonHoverAlpha != 0.06 || iconButtonPressedAlpha != 0.12 {
		t.Fatalf("icon button tokens changed: radius %d hover %v pressed %v", iconButtonCornerRadius, iconButtonHoverAlpha, iconButtonPressedAlpha)
	}
}

func TestPanelToolbarIconButtonsHaveNoRestingChip(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()},
	}}
	app := startPanel(t, Model{History: history, OpenSettings: func() {}})
	for _, id := range []string{"history-clear", "history-open-settings", "history-pin-window"} {
		btn := app.WaitFor("id:"+id, 2*time.Second)
		if btn.Style.Background != 0 {
			t.Fatalf("%s resting background = %v, want none", id, btn.Style.Background)
		}
		if btn.Style.CornerRadius != iconButtonCornerRadius {
			t.Fatalf("%s corner radius = %v, want %d", id, btn.Style.CornerRadius, iconButtonCornerRadius)
		}
	}

	app.Press("id:history-pin-window")
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("id:history-pin-window").Style.Background == 0
	})
	if btn := app.Find("id:history-pin-window"); btn.Style.Background != 0 {
		t.Fatalf("pinned button resting background = %v, want none", btn.Style.Background)
	}
}
