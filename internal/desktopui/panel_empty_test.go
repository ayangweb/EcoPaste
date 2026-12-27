package desktopui

import (
	"math"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestPanelEmptyStateMatchesMacOS(t *testing.T) {
	app := startPanel(t, Model{History: &fakeHistory{}})
	icon := app.WaitFor("id:panel-empty-icon", 2*time.Second)
	if icon.Frame.Size.Width != panelEmptyIconSize || icon.Frame.Size.Height != panelEmptyIconSize {
		t.Fatalf("empty icon frame = %+v, want %dx%d", icon.Frame, panelEmptyIconSize, panelEmptyIconSize)
	}
	if icon.Style.Background != 0 || icon.Style.CornerRadius != 0 {
		t.Fatalf("empty icon style = %+v, want a plain illustration without tile fill", icon.Style)
	}

	theme := core.DefaultTheme()
	lightPalette := ui.Palette{Text: theme.Light.Text}
	title := app.WaitFor("text:"+i18n.T(i18n.PanelEmpty), 2*time.Second)
	if got, want := title.TextStyle.Color, panelSecondaryInk(lightPalette, false); title.TextStyle.Font.Size != 13 || title.TextStyle.LineHeight != 17 || got != want {
		t.Fatalf("empty title style = %+v, want 13/17 secondary ink %v", title.TextStyle, want)
	}
	detail := app.WaitFor("text:"+i18n.T(i18n.PanelEmptyDetail), 2*time.Second)
	if got, want := detail.TextStyle.Color, panelTertiaryInk(lightPalette, false); detail.TextStyle.Font.Size != 11 || detail.TextStyle.LineHeight != 15 || got != want {
		t.Fatalf("empty detail style = %+v, want 11/15 tertiary ink %v", detail.TextStyle, want)
	}

	if gap := title.Frame.Origin.Y - (icon.Frame.Origin.Y + icon.Frame.Size.Height); math.Abs(float64(gap-8)) > 1 {
		t.Fatalf("icon-title gap = %.1f, want 8", gap)
	}
	if gap := detail.Frame.Origin.Y - (title.Frame.Origin.Y + title.Frame.Size.Height); math.Abs(float64(gap-4)) > 1 {
		t.Fatalf("title-detail gap = %.1f, want 4", gap)
	}

	app.WaitUntil(2*time.Second, func() bool {
		overlay := app.Find("id:panel-empty-overlay")
		icon := app.Find("id:panel-empty-icon")
		detail := app.Find("text:" + i18n.T(i18n.PanelEmptyDetail))
		if overlay == nil || icon == nil || detail == nil {
			return false
		}
		iconBox := boundsWithin(icon, overlay)
		detailBox := boundsWithin(detail, overlay)
		contentTop := iconBox.Origin.Y
		contentBottom := detailBox.Origin.Y + detailBox.Size.Height
		want := float64(overlay.Frame.Size.Height) / 2
		return math.Abs(float64(contentTop+contentBottom)/2-want) <= 1
	})
	overlay := app.Find("id:panel-empty-overlay")
	icon = app.Find("id:panel-empty-icon")
	detail = app.Find("text:" + i18n.T(i18n.PanelEmptyDetail))
	iconBox := boundsWithin(icon, overlay)
	detailBox := boundsWithin(detail, overlay)
	contentTop := iconBox.Origin.Y
	contentBottom := detailBox.Origin.Y + detailBox.Size.Height
	if want, got := overlay.Frame.Size.Height/2, (contentTop+contentBottom)/2; math.Abs(float64(got-want)) > 1 {
		t.Fatalf("empty state vertical center = %.1f, want %.1f within the list area", got, want)
	}
	if want, got := overlay.Frame.Size.Width/2, iconBox.Origin.X+iconBox.Size.Width/2; math.Abs(float64(got-want)) > 1 {
		t.Fatalf("empty state horizontal center = %.1f, want %.1f within the list area", got, want)
	}
}

// boundsWithin returns view's frame in ancestor's coordinate space.
func boundsWithin(view, ancestor *nsgotest.View) core.Bounds {
	b := view.Frame
	for parent := view.Parent; parent != nil && parent != ancestor; parent = parent.Parent {
		b.Origin.X += parent.Frame.Origin.X
		b.Origin.Y += parent.Frame.Origin.Y
	}
	return b
}
