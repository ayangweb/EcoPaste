package desktopui

import (
	"math"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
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
	title := app.WaitFor("text:"+i18n.T(i18n.PanelEmpty), 2*time.Second)
	if title.TextStyle.Font.Size != 13 || title.TextStyle.LineHeight != 17 || title.TextStyle.Color != theme.Light.TextMuted {
		t.Fatalf("empty title style = %+v, want 13/17 secondary ink", title.TextStyle)
	}
	detail := app.WaitFor("text:"+i18n.T(i18n.PanelEmptyDetail), 2*time.Second)
	if detail.TextStyle.Font.Size != 11 || detail.TextStyle.LineHeight != 15 || detail.TextStyle.Color != theme.Light.Colors["faint"] {
		t.Fatalf("empty detail style = %+v, want 11/15 tertiary ink", detail.TextStyle)
	}

	if gap := title.Frame.Origin.Y - (icon.Frame.Origin.Y + icon.Frame.Size.Height); math.Abs(float64(gap-8)) > 1 {
		t.Fatalf("icon-title gap = %.1f, want 8", gap)
	}
	if gap := detail.Frame.Origin.Y - (title.Frame.Origin.Y + title.Frame.Size.Height); math.Abs(float64(gap-4)) > 1 {
		t.Fatalf("title-detail gap = %.1f, want 4", gap)
	}
}
