package desktopui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestPanelRowMetricsMatchMacOS(t *testing.T) {
	if historyRowVerticalPadding != 6 {
		t.Fatalf("row vertical padding = %d, want 6 (macOS 8pt cell padding minus 2pt card inset)", historyRowVerticalPadding)
	}
	if historyRowMinHeight != 48 {
		t.Fatalf("row min height = %d, want 48", historyRowMinHeight)
	}
	if historyRowIconSize != 30 || historyRowSourceIconSize != 25 {
		t.Fatalf("row icon column = %d, source icon = %d, want 30/25", historyRowIconSize, historyRowSourceIconSize)
	}
	if got := historyRowTitleStyle("html"); got.FontWeight != ui.Medium || got.FontSize != 13 || got.LineHeight != 16 {
		t.Fatalf("non-text title style = %+v, want 13/16 medium", got)
	}
	if got := historyRowTitleStyle("text"); got.FontWeight != ui.Regular || got.FontSize != 13 || got.LineHeight != 16 {
		t.Fatalf("text title style = %+v, want 13/16 regular", got)
	}
}

func TestPanelLightGlassAndInkMatchMacOSMeasurements(t *testing.T) {
	theme := core.DefaultTheme()
	palette := ui.Palette{Surface: theme.Light.Surface, Text: theme.Light.Text}
	if got, want := panelCardSurface(palette, false), ui.Mix(palette.Surface, core.RGB(0x1A3652), 0.14); got != want {
		t.Fatalf("light card surface = %v, want %v", got, want)
	}
	if got, want := panelCapsuleRailSurface(palette, false), ui.Mix(palette.Surface, core.RGB(0x1A3652), 0.10); got != want {
		t.Fatalf("light rail surface = %v, want %v", got, want)
	}
	if got, want := panelLabelInk(palette, false), ui.Mix(palette.Text, core.RGB(0x000000), 0.32); got != want {
		t.Fatalf("light label ink = %v, want %v", got, want)
	}
	if got, want := panelSecondaryInk(palette, false), ui.Alpha(panelLabelInk(palette, false), 0.60); got != want {
		t.Fatalf("light secondary ink = %v, want %v", got, want)
	}
	if got, want := panelTertiaryInk(palette, false), ui.Alpha(panelLabelInk(palette, false), 0.30); got != want {
		t.Fatalf("light tertiary ink = %v, want %v", got, want)
	}
	darkPalette := ui.Palette{Surface: theme.Dark.Surface, Text: theme.Dark.Text}
	if got := panelLabelInk(darkPalette, true); got != darkPalette.Text {
		t.Fatalf("dark label ink = %v, want palette text %v", got, darkPalette.Text)
	}
}
