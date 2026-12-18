package desktopui

import (
	"math"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestPanelGlassSurfaceLiftMatchesMacOS(t *testing.T) {
	theme := core.DefaultTheme()
	light := ui.Palette{Surface: theme.Light.Surface, Text: theme.Light.Text}
	dark := ui.Palette{Surface: theme.Dark.Surface, Text: theme.Dark.Text}
	if got := panelCardSurface(light, false); got != light.Surface {
		t.Fatalf("light card surface = %v, want white NSGo surface", got)
	}
	if got := panelCapsuleRailSurface(light, false); got != ui.Mix(light.Surface, light.Text, 0.045) {
		t.Fatalf("light rail surface = %v, want 4.5%% text tint", got)
	}
	if got, want := panelCardSurface(dark, true), panelDarkGlassSurface(dark, 0.15); got != want {
		t.Fatalf("dark card surface = %v, want macOS glass lift %v", got, want)
	}
	if got, want := panelCapsuleRailSurface(dark, true), panelDarkGlassSurface(dark, 0.22); got != want {
		t.Fatalf("dark rail surface = %v, want macOS rail lift %v", got, want)
	}
	if panelCardSurface(dark, true) == ui.Mix(dark.Surface, dark.Text, 0.15) {
		t.Fatalf("dark card surface should carry the cool glass tint")
	}
}

func TestPanelCapsuleRailFloatsAboveCard(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()}},
	}
	app := startPanel(t, Model{History: history})
	rail := app.WaitFor("id:panel-capsule-rail", 2*time.Second)
	card := app.WaitFor("id:panel-card", 2*time.Second)
	if math.Abs(float64(rail.Frame.Size.Height)-panelCapsuleSurfaceHeight) > 0.5 {
		t.Fatalf("capsule rail height = %v, want %d", rail.Frame.Size.Height, panelCapsuleSurfaceHeight)
	}
	if math.Abs(float64(rail.Frame.Size.Width)-panelCardWidth) > 0.5 || math.Abs(float64(card.Frame.Size.Width)-panelCardWidth) > 0.5 {
		t.Fatalf("rail/card width = %v/%v, want %d", rail.Frame.Size.Width, card.Frame.Size.Width, panelCardWidth)
	}
	gap := float64(card.Frame.Origin.Y) - float64(rail.Frame.Origin.Y+rail.Frame.Size.Height)
	if math.Abs(gap-panelCapsuleSurfaceGap) > 0.5 {
		t.Fatalf("capsule rail gap = %v, want %d", gap, panelCapsuleSurfaceGap)
	}
}

func TestPanelChromeMatchesMacOSGeometry(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()}},
	}
	app := startPanel(t, Model{History: history, OpenSettings: func() {}})
	app.WaitFor("id:history-clear", 2*time.Second)

	toolbar := []string{
		"history-toolbar-clear",
		"history-toolbar-filter",
		"history-toolbar-settings",
		"history-toolbar-pin",
	}
	var previousEnd float64
	for i, id := range toolbar {
		view := app.WaitFor("id:"+id, 2*time.Second)
		if math.Abs(float64(view.Frame.Size.Width)-panelHeaderIconSize) > 0.5 ||
			math.Abs(float64(view.Frame.Size.Height)-panelHeaderIconSize) > 0.5 {
			t.Fatalf("%s size = %v x %v, want %v square", id, view.Frame.Size.Width, view.Frame.Size.Height, panelHeaderIconSize)
		}
		if i > 0 {
			if gap := float64(view.Frame.Origin.X) - previousEnd; math.Abs(gap-2) > 0.5 {
				t.Fatalf("%s gap from previous toolbar icon = %v, want 2", id, gap)
			}
		}
		previousEnd = float64(view.Frame.Origin.X + view.Frame.Size.Width)
	}
	for _, id := range []string{"history-clear", "history-filter", "history-open-settings", "history-pin-window"} {
		app.WaitFor("id:"+id, 2*time.Second)
	}

	search := app.WaitFor("id:history-search", 2*time.Second)
	if math.Abs(float64(search.Frame.Size.Height)-26) > 0.5 {
		t.Fatalf("search height = %v, want 26", search.Frame.Size.Height)
	}

	footer := app.WaitFor("id:history-footer", 2*time.Second)
	if math.Abs(float64(footer.Frame.Size.Height)-30) > 0.5 {
		t.Fatalf("footer height = %v, want 30", footer.Frame.Size.Height)
	}
	shortcuts := app.WaitFor("id:history-shortcuts", 2*time.Second)
	if math.Abs(float64(shortcuts.Frame.Size.Width)-26) > 0.5 || math.Abs(float64(shortcuts.Frame.Size.Height)-26) > 0.5 {
		t.Fatalf("shortcut button size = %v x %v, want 26 square", shortcuts.Frame.Size.Width, shortcuts.Frame.Size.Height)
	}
}

func TestPanelToolbarIconsCenteredInSlots(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()}},
	}
	app := startPanel(t, Model{History: history, OpenSettings: func() {}})
	app.WaitFor("id:history-clear", 2*time.Second)

	var findCanvas func(*nsgotest.View) *nsgotest.View
	findCanvas = func(v *nsgotest.View) *nsgotest.View {
		for _, child := range v.Children {
			if child.Kind == nsgotest.KindCanvas {
				return child
			}
			if found := findCanvas(child); found != nil {
				return found
			}
		}
		return nil
	}
	for _, id := range []string{
		"history-toolbar-clear",
		"history-toolbar-filter",
		"history-toolbar-settings",
		"history-toolbar-pin",
	} {
		slot := app.WaitFor("id:"+id, 2*time.Second)
		canvas := findCanvas(slot)
		if canvas == nil {
			t.Fatalf("%s has no glyph canvas", id)
		}
		slotFrame, canvasFrame := slot.Bounds(), canvas.Bounds()
		wantX := slotFrame.Origin.X + (slotFrame.Size.Width-canvasFrame.Size.Width)/2
		wantY := slotFrame.Origin.Y + (slotFrame.Size.Height-canvasFrame.Size.Height)/2
		if math.Abs(float64(canvasFrame.Origin.X-wantX)) > 0.5 || math.Abs(float64(canvasFrame.Origin.Y-wantY)) > 0.5 {
			t.Fatalf("%s glyph frame = (%v, %v), want centered at (%v, %v)", id, canvasFrame.Origin.X, canvasFrame.Origin.Y, wantX, wantY)
		}
	}
}

func TestHistoryRowKeepsGapBetweenIconAndContent(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()}},
	}
	app := startPanel(t, Model{History: history, OpenSettings: func() {}})
	row := app.WaitFor("id:history-row-one", 2*time.Second)
	content := app.WaitFor("id:history-row-content-one", 2*time.Second)

	rowFrame, contentFrame := row.Bounds(), content.Bounds()
	gap := float64(contentFrame.Origin.X) - (float64(rowFrame.Origin.X) + historyRowIconSize)
	if math.Abs(gap-historyRowIconGap) > 0.5 {
		t.Fatalf("gap between row icon and content = %v, want %v (row=%+v content=%+v)", gap, historyRowIconGap, rowFrame, contentFrame)
	}
	rowRight := float64(rowFrame.Origin.X + rowFrame.Size.Width)
	contentRight := float64(contentFrame.Origin.X + contentFrame.Size.Width)
	if math.Abs(contentRight-rowRight) > 0.5 {
		t.Fatalf("row content right edge = %v, want row right edge %v", contentRight, rowRight)
	}
}

func TestPanelCapsuleRailMatchesMacOSGeometry(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{
			{ID: "g-work", Name: "Work"},
			{ID: "g-home", Name: "Home"},
		},
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip", CreatedAt: time.Now()}},
	}
	app := startPanel(t, Model{History: history})
	all := app.WaitFor("id:capsule-all", 2*time.Second)
	favorite := app.WaitFor("id:capsule-favorite", 2*time.Second)
	workButton := app.WaitFor("id:capsule-group-g-work", 2*time.Second)
	homeButton := app.WaitFor("id:capsule-group-g-home", 2*time.Second)
	rail := app.WaitFor("id:group-capsules", 2*time.Second)
	work := app.WaitFor("id:group-menu-g-work", 2*time.Second)
	home := app.WaitFor("id:group-menu-g-home", 2*time.Second)
	addSlot := app.WaitFor("id:panel-new-group-slot", 2*time.Second)
	add := app.WaitFor("id:group-add", 2*time.Second)
	for _, capsule := range []struct {
		id    string
		frame core.Bounds
	}{{"capsule-all", all.Frame}, {"capsule-favorite", favorite.Frame}, {"capsule-group-g-work", workButton.Frame}, {"capsule-group-g-home", homeButton.Frame}} {
		if math.Abs(float64(capsule.frame.Size.Height)-30) > 0.5 {
			t.Fatalf("%s height = %v, want 30", capsule.id, capsule.frame.Size.Height)
		}
	}
	if gap := float64(favorite.Frame.Origin.X) - float64(all.Frame.Origin.X+all.Frame.Size.Width); math.Abs(gap-panelCapsuleGap) > 0.5 {
		t.Fatalf("capsule gap after all = %v, want %d", gap, panelCapsuleGap)
	}
	if gap := float64(rail.Frame.Origin.X) - float64(favorite.Frame.Origin.X+favorite.Frame.Size.Width); math.Abs(gap-panelCapsuleGap) > 0.5 {
		t.Fatalf("capsule gap after favorites = %v, want %d", gap, panelCapsuleGap)
	}
	if gap := float64(home.Frame.Origin.X) - float64(work.Frame.Origin.X+work.Frame.Size.Width); math.Abs(gap-panelCapsuleGap) > 0.5 {
		t.Fatalf("group capsule gap = %v, want %d", gap, panelCapsuleGap)
	}
	if math.Abs(float64(add.Frame.Size.Width)-panelCapsuleActionSize) > 0.5 || math.Abs(float64(add.Frame.Size.Height)-panelCapsuleActionSize) > 0.5 {
		t.Fatalf("new group button size = %v x %v, want %d square", add.Frame.Size.Width, add.Frame.Size.Height, panelCapsuleActionSize)
	}
	// The NSGo card border insets its content box by 1pt on each side.
	cardLeft := float64(all.Frame.Origin.X) - panelCapsuleRailPaddingLeft
	cardRight := cardLeft + panelCardWidth - 2
	rightInset := cardRight - float64(addSlot.Frame.Origin.X+addSlot.Frame.Size.Width)
	if math.Abs(rightInset-panelCapsuleRailPaddingRight) > 0.5 {
		t.Fatalf("new group button right inset = %v, want %d", rightInset, panelCapsuleRailPaddingRight)
	}
	dot := app.WaitFor("id:capsule-group-g-work-dot", 2*time.Second)
	if math.Abs(float64(dot.Frame.Size.Width)-panelCapsuleLeadingDot) > 0.5 || math.Abs(float64(dot.Frame.Size.Height)-panelCapsuleLeadingDot) > 0.5 {
		t.Fatalf("group dot size = %v x %v, want %d square", dot.Frame.Size.Width, dot.Frame.Size.Height, panelCapsuleLeadingDot)
	}
}
