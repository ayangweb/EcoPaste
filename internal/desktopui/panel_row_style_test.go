package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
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
	white := core.RGB(0xFFFFFF)
	style := historyRowStyle(light, false)
	if style.Background != ui.Alpha(white, 0.24) {
		t.Fatalf("light idle fill = %v, want 24%% white alpha", style.Background)
	}
	if style.Hover == nil || style.Hover.Background != ui.Alpha(white, 0.44) {
		t.Fatalf("light hover fill = %+v, want 44%% white alpha", style.Hover)
	}
	if style.Selected == nil || style.Selected.Background != core.RGB(historyRowSelectionLightHex) || style.Selected.Color != light.OnAccent {
		t.Fatalf("light selected style = %+v, want macOS selected-content fill with on-accent ink", style.Selected)
	}
	if style.Focus != nil {
		t.Fatalf("light focus style = %+v, want no system outline on history cards", style.Focus)
	}

	dark := ui.Palette{
		Text:     theme.Dark.Text,
		Accent:   theme.Dark.Accent,
		OnAccent: theme.Dark.AccentText,
	}
	style = historyRowStyle(dark, true)
	if style.Background != ui.Alpha(white, 0.06) {
		t.Fatalf("dark idle fill = %v, want 6%% white alpha", style.Background)
	}
	if style.Hover == nil || style.Hover.Background != ui.Alpha(white, 0.12) {
		t.Fatalf("dark hover fill = %+v, want 12%% white alpha", style.Hover)
	}
	if style.Selected == nil || style.Selected.Background != core.RGB(historyRowSelectionDarkHex) || style.Selected.Color != dark.OnAccent {
		t.Fatalf("dark selected style = %+v, want macOS selected-content fill with on-accent ink", style.Selected)
	}
	if style.Focus != nil {
		t.Fatalf("dark focus style = %+v, want no system outline on history cards", style.Focus)
	}
}

func TestPanelSelectedRowKeepsSelectionFillWhileHovered(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "one", Kind: "text", Title: "First clip"},
		{ID: "two", Kind: "text", Title: "Second clip"},
	}}
	app := startPanel(t, Model{History: history})
	row := app.WaitFor("id:history-row-one", 2*time.Second)
	app.Hover("id:history-row-one")
	layer := app.WaitFor("id:history-row-selection-one", 2*time.Second)
	if layer.Style.Background != core.RGB(historyRowSelectionLightHex) {
		t.Fatalf("hovered selection fill = %v, want the selected-content color", layer.Style.Background)
	}
	if layer.Style.Opacity != 1 {
		t.Fatalf("hovered selection opacity = %v, want 1", layer.Style.Opacity)
	}
	if layer.Frame.Origin.X != row.Frame.Origin.X-historyRowLeadingInset ||
		layer.Frame.Origin.Y != row.Frame.Origin.Y-historyRowVerticalPadding ||
		layer.Frame.Size.Width != row.Frame.Size.Width+historyRowLeadingInset+historyRowTrailingInset ||
		layer.Frame.Size.Height != row.Frame.Size.Height+2*historyRowVerticalPadding {
		t.Fatalf("selection layer %+v does not cover the hovered card around %+v", layer.Frame, row.Frame)
	}
	other := app.Find("id:history-row-selection-two")
	if other.Style.Opacity != 0 {
		t.Fatalf("unselected layer opacity = %v, want 0", other.Style.Opacity)
	}

	app.SetEnvironment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true})
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("id:history-row-selection-one").Style.Background == core.RGB(historyRowSelectionDarkHex)
	})
	if layer := app.Find("id:history-row-selection-one"); layer.Style.Background != core.RGB(historyRowSelectionDarkHex) {
		t.Fatalf("dark hovered selection fill = %v, want the dark selected-content color", layer.Style.Background)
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
	lightPalette := ui.Palette{Text: theme.Light.Text, OnAccent: theme.Light.AccentText}
	onAccent := theme.Light.AccentText
	if title.TextStyle.Color != onAccent {
		t.Fatalf("selected title color = %v, want on-accent %v", title.TextStyle.Color, onAccent)
	}
	second := app.WaitFor("text:Second clip", 2*time.Second)
	if got, want := second.TextStyle.Color, panelLabelInk(lightPalette, false); got != want {
		t.Fatalf("unselected title color = %v, want panel label ink %v", got, want)
	}
	if preview := app.Find("text:First preview"); preview.TextStyle.Color != ui.Alpha(onAccent, 0.9) {
		t.Fatalf("selected preview color = %v, want 90%% on-accent", preview.TextStyle.Color)
	}

	app.Key("down")
	app.WaitUntil(2*time.Second, func() bool {
		return app.Find("text:Second clip").TextStyle.Color == onAccent
	})
	if first := app.Find("text:First clip"); first.TextStyle.Color != panelLabelInk(lightPalette, false) {
		t.Fatalf("previous title color = %v, want panel label ink %v", first.TextStyle.Color, panelLabelInk(lightPalette, false))
	}
	if preview := app.Find("text:First preview"); preview.TextStyle.Color != panelSecondaryInk(lightPalette, false) {
		t.Fatalf("previous preview color = %v, want panel secondary ink %v", preview.TextStyle.Color, panelSecondaryInk(lightPalette, false))
	}
}

func TestPanelMultiSelectionStatesKeepCleanCards(t *testing.T) {
	h := selectionHistoryFixture(4)
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 2", 2*time.Second)
	theme := core.DefaultTheme()
	light := ui.Palette{Text: theme.Light.Text, OnAccent: theme.Light.AccentText}
	dark := ui.Palette{Text: theme.Dark.Text, OnAccent: theme.Dark.AccentText}
	normalLight := panelLabelInk(light, false)
	normalDark := panelLabelInk(dark, true)

	app.Press("id:history-multi")
	app.WaitFor("id:history-exit-multi", time.Second)
	app.Press("text:Card 2")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), time.Second)
	if got := app.Find("text:Card 2").TextStyle.Color; got != theme.Light.AccentText {
		t.Fatalf("checked title color = %v, want on-accent", got)
	}
	layer := app.Find("id:history-row-selection-2")
	if layer.Style.Background != core.RGB(historyRowSelectionLightHex) || layer.Style.Opacity != 1 || layer.Style.BorderWidth != 0 {
		t.Fatalf("checked layer = %+v, want clean selection fill without border", layer.Style)
	}

	// A second mouse click unchecks the row and must restore the default card
	// and ink immediately, with no focus border or neutral focus fill left.
	app.Advance(600 * time.Millisecond)
	app.Press("text:Card 2")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 0), time.Second)
	app.Settle()
	if got := app.Find("text:Card 2").TextStyle.Color; got != normalLight {
		t.Fatalf("unchecked title color = %v, want default %v", got, normalLight)
	}
	layer = app.Find("id:history-row-selection-2")
	if layer.Style.BorderWidth != 0 || layer.Style.Opacity != 0 || layer.Style.Background != 0 {
		t.Fatalf("unchecked layer = %+v, want hidden with no border", layer.Style)
	}

	// Hovering an unchecked row shows only the list's hover card fill.
	app.Hover("text:Card 1")
	app.Settle()
	if got := app.Find("text:Card 1").TextStyle.Color; got != normalLight {
		t.Fatalf("hovered title color = %v, want default %v", got, normalLight)
	}
	if layer := app.Find("id:history-row-selection-1"); layer.Style.BorderWidth != 0 || layer.Style.Opacity != 0 {
		t.Fatalf("hovered layer = %+v, want no hover overlay or border", layer.Style)
	}

	// Arrow navigation shows keyboard focus as the same neutral hover fill on
	// an unchecked row, never as a border or white text.
	app.Key("down")
	app.WaitUntil(time.Second, func() bool {
		layer := app.Find("id:history-row-selection-3")
		return layer.Style.Opacity == 1 && layer.Style.Background == historyRowFocusLayerColor(false)
	})
	layer = app.Find("id:history-row-selection-3")
	if layer.Style.BorderWidth != 0 {
		t.Fatalf("keyboard-focused unchecked layer has border %+v", layer.Style)
	}
	if got := app.Find("text:Card 3").TextStyle.Color; got != normalLight {
		t.Fatalf("keyboard-focused unchecked title color = %v, want default %v", got, normalLight)
	}

	// Space checks the focused row: fill becomes blue with white ink and still
	// no border. Moving focus to a checked row keeps its clean selection fill.
	app.Key("space")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), time.Second)
	layer = app.Find("id:history-row-selection-3")
	if layer.Style.Background != core.RGB(historyRowSelectionLightHex) || layer.Style.BorderWidth != 0 {
		t.Fatalf("keyboard-checked layer = %+v, want selection fill without border", layer.Style)
	}
	app.Key("up")
	app.WaitUntil(time.Second, func() bool {
		layer := app.Find("id:history-row-selection-2")
		return layer.Style.Opacity == 1 && layer.Style.Background == historyRowFocusLayerColor(false)
	})
	app.Key("space")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), time.Second)
	app.Key("space")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), time.Second)
	layer = app.Find("id:history-row-selection-2")
	if layer.Style.BorderWidth != 0 || layer.Style.Background != historyRowFocusLayerColor(false) {
		t.Fatalf("keyboard-unchecked layer = %+v, want neutral focus fill without border", layer.Style)
	}
	if got := app.Find("text:Card 2").TextStyle.Color; got != normalLight {
		t.Fatalf("keyboard-unchecked title color = %v, want default %v", got, normalLight)
	}

	app.SetEnvironment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true})
	app.WaitUntil(2*time.Second, func() bool {
		layer := app.Find("id:history-row-selection-2")
		return layer.Style.Background == historyRowFocusLayerColor(true)
	})
	if got := app.Find("text:Card 2").TextStyle.Color; got != normalDark {
		t.Fatalf("dark unchecked title color = %v, want default %v", got, normalDark)
	}
	if layer := app.Find("id:history-row-selection-2"); layer.Style.BorderWidth != 0 {
		t.Fatalf("dark focus layer border = %v, want 0", layer.Style.BorderWidth)
	}
}
