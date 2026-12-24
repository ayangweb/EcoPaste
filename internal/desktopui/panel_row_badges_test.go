package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestPanelRowShowsFavoriteAndPinnedBadgesOnDetailLine(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "plain", Kind: "text", Title: "Plain clip", CreatedAt: time.Now()},
		{ID: "starred", Kind: "text", Title: "Starred clip", Favorite: true, CreatedAt: time.Now()},
		{ID: "pinned", Kind: "text", Title: "Pinned clip", Pinned: true, CreatedAt: time.Now()},
		{ID: "both", Kind: "text", Title: "Both clip", Favorite: true, Pinned: true, CreatedAt: time.Now()},
	}}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Both clip", 2*time.Second)

	for _, id := range []string{"plain", "starred", "pinned", "both"} {
		if len(app.Query("id:history-row-"+id)) == 0 {
			t.Fatalf("row %s not rendered", id)
		}
	}
	want := map[string]struct{ favorite, pinned bool }{
		"plain":   {false, false},
		"starred": {true, false},
		"pinned":  {false, true},
		"both":    {true, true},
	}
	for id, flags := range want {
		if got := len(app.Query("id:history-row-favorite-"+id)) > 0; got != flags.favorite {
			t.Errorf("row %s favorite badge shown = %v, want %v", id, got, flags.favorite)
		}
		if got := len(app.Query("id:history-row-pinned-"+id)) > 0; got != flags.pinned {
			t.Errorf("row %s pinned badge shown = %v, want %v", id, got, flags.pinned)
		}
	}

	// Badges sit on the metadata line beside the type/time detail, inside the
	// content column rather than over the title.
	badge := app.Find("id:history-row-favorite-starred")
	if float64(badge.Frame.Size.Width) != float64(historyRowBadgeSize) || float64(badge.Frame.Size.Height) != float64(historyRowBadgeSize) {
		t.Errorf("favorite badge size = %+v, want %vpt square", badge.Frame.Size, historyRowBadgeSize)
	}
	detail := app.Find("id:history-row-content-starred >> text:" + i18n.T(i18n.KindText))
	badgeY := float64(badge.Frame.Origin.Y)
	detailY := float64(detail.Frame.Origin.Y)
	detailBottom := detailY + float64(detail.Frame.Size.Height)
	if badgeY < detailY || badgeY > detailBottom {
		t.Errorf("favorite badge y = %v, detail line spans [%v, %v]", badgeY, detailY, detailBottom)
	}
	if float64(badge.Frame.Origin.X) < float64(detail.Frame.Origin.X) {
		t.Errorf("favorite badge x = %v left of detail text x = %v", badge.Frame.Origin.X, detail.Frame.Origin.X)
	}
}
