package desktopui

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func revealTestItems(count int) []presentation.HistoryItem {
	items := make([]presentation.HistoryItem, count)
	for i := range items {
		items[i] = presentation.HistoryItem{
			ID:        fmt.Sprintf("entry-%03d", i+1),
			Kind:      "text",
			Title:     fmt.Sprintf("Entry %03d", i+1),
			CreatedAt: time.Now().Add(-time.Duration(i) * time.Second),
		}
	}
	return items
}

func waitPreviewed(t *testing.T, history *fakeHistory, wantID string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		history.mu.Lock()
		got := history.previewedID
		history.mu.Unlock()
		if got == wantID {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	history.mu.Lock()
	got := history.previewedID
	history.mu.Unlock()
	t.Fatalf("preview requested for %q, want %q", got, wantID)
}

// panelListScroll finds the scroll view inside the history list wrapper.
func panelListScroll(app *nsgotest.App) *nsgotest.View {
	var find func(*nsgotest.View) *nsgotest.View
	find = func(v *nsgotest.View) *nsgotest.View {
		if v == nil {
			return nil
		}
		if v.Kind == nsgotest.KindScroll {
			return v
		}
		for _, child := range v.Children {
			if got := find(child); got != nil {
				return got
			}
		}
		return nil
	}
	return find(app.Find("id:history-list"))
}

func listOffsetY(t *testing.T, app *nsgotest.App) float32 {
	t.Helper()
	scroll := panelListScroll(app)
	if scroll == nil {
		t.Fatal("history list scroll view is missing")
	}
	return float32(scroll.Offset.Y)
}

func TestPanelSelectingVisibleRowsKeepsScrollPosition(t *testing.T) {
	history := &fakeHistory{items: revealTestItems(40)}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Entry 001", 2*time.Second)
	waitPreviewed(t, history, "entry-001")
	if got := listOffsetY(t, app); got != 0 {
		t.Fatalf("list starts at offset %v, want 0", got)
	}

	app.Key("down")
	app.Key("down")
	waitPreviewed(t, history, "entry-003")
	if got := listOffsetY(t, app); got != 0 {
		t.Fatalf("moving down over visible rows scrolled the list to %v, want 0", got)
	}

	app.Key("up")
	waitPreviewed(t, history, "entry-002")
	if got := listOffsetY(t, app); got != 0 {
		t.Fatalf("moving up over visible rows scrolled the list to %v, want 0", got)
	}

	app.Press("text:Entry 004")
	waitPreviewed(t, history, "entry-004")
	if got := listOffsetY(t, app); got != 0 {
		t.Fatalf("clicking a visible row scrolled the list to %v, want 0", got)
	}
}

func TestPanelSelectionRevealsHiddenRowAtViewportEdge(t *testing.T) {
	history := &fakeHistory{items: revealTestItems(40)}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Entry 001", 2*time.Second)

	const tolerance = 1.5
	for step := 1; step <= 20; step++ {
		selected := fmt.Sprintf("entry-%03d", step+1)
		before := listOffsetY(t, app)
		app.Key("down")
		waitPreviewed(t, history, selected)
		after := listOffsetY(t, app)
		if after == before {
			continue
		}
		if after < before {
			t.Fatalf("moving down scrolled the list backwards: %v -> %v", before, after)
		}
		row := app.Find("id:history-row-" + selected)
		scroll := panelListScroll(app)
		if row == nil || scroll == nil {
			t.Fatalf("selected row %q or scroll view missing", selected)
		}
		rowBounds, scrollBounds := row.Bounds(), scroll.Bounds()
		rowTop := rowBounds.Origin.Y - historyRowVerticalPadding
		rowBottom := rowBounds.Origin.Y + rowBounds.Size.Height + historyRowVerticalPadding
		viewBottom := scrollBounds.Origin.Y + scrollBounds.Size.Height
		if math.Abs(float64(rowBottom-viewBottom)) > tolerance {
			t.Fatalf("hidden row revealed with bottom %v, want viewport bottom %v (offset %v)", rowBottom, viewBottom, after)
		}
		if rowTop < scrollBounds.Origin.Y-tolerance {
			t.Fatalf("revealed row starts above the viewport: row top %v, viewport top %v", rowTop, scrollBounds.Origin.Y)
		}
		return
	}
	t.Fatal("moving down through 20 rows never scrolled a hidden row into view")
}

func TestPanelSelectionRevealsTallRowsFully(t *testing.T) {
	items := revealTestItems(30)
	for i := range items {
		if i%3 == 1 {
			items[i].Title = fmt.Sprintf("Entry %03d\nPreview one\nPreview two\nPreview three", i+1)
		}
	}
	history := &fakeHistory{items: items}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Entry 001", 2*time.Second)

	const tolerance = 1.5
	for step := 1; step <= 20; step++ {
		selected := fmt.Sprintf("entry-%03d", step+1)
		before := listOffsetY(t, app)
		app.Key("down")
		waitPreviewed(t, history, selected)
		after := listOffsetY(t, app)
		if after == before {
			continue
		}
		row := app.Find("id:history-row-" + selected)
		scroll := panelListScroll(app)
		if row == nil || scroll == nil {
			t.Fatalf("selected row %q or scroll view missing", selected)
		}
		rowBounds, scrollBounds := row.Bounds(), scroll.Bounds()
		rowBottom := rowBounds.Origin.Y + rowBounds.Size.Height + historyRowVerticalPadding
		viewBottom := scrollBounds.Origin.Y + scrollBounds.Size.Height
		if math.Abs(float64(rowBottom-viewBottom)) > tolerance {
			t.Fatalf("tall row revealed with bottom %v, want viewport bottom %v (offset %v)", rowBottom, viewBottom, after)
		}
		return
	}
	t.Fatal("moving down through tall rows never scrolled a hidden row into view")
}

func TestPanelJumpSelectionRevealsEdges(t *testing.T) {
	history := &fakeHistory{items: revealTestItems(40)}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Entry 001", 2*time.Second)
	// A row click drops the search field's focus, as navigating by pointer
	// leaves the panel on the macOS table keys.
	app.Press("text:Entry 002")
	waitPreviewed(t, history, "entry-002")

	app.Key("end")
	waitPreviewed(t, history, "entry-040")
	if listOffsetY(t, app) <= 0 {
		t.Fatal("End did not scroll the list to reveal the last row")
	}
	last := app.Find("id:history-row-entry-040")
	scroll := panelListScroll(app)
	if last == nil || scroll == nil {
		t.Fatal("last row or scroll view missing")
	}
	rowBounds, scrollBounds := last.Bounds(), scroll.Bounds()
	rowBottom := rowBounds.Origin.Y + rowBounds.Size.Height + historyRowVerticalPadding
	viewBottom := scrollBounds.Origin.Y + scrollBounds.Size.Height
	if math.Abs(float64(rowBottom-viewBottom)) > 1.5 {
		t.Fatalf("last row bottom %v, want viewport bottom %v", rowBottom, viewBottom)
	}

	app.Key("home")
	waitPreviewed(t, history, "entry-001")
	first := app.Find("id:history-row-entry-001")
	scroll = panelListScroll(app)
	if first == nil || scroll == nil {
		t.Fatal("first row or scroll view missing")
	}
	firstBounds, scrollBounds := first.Bounds(), scroll.Bounds()
	firstTop := firstBounds.Origin.Y - historyRowVerticalPadding
	firstBottom := firstBounds.Origin.Y + firstBounds.Size.Height + historyRowVerticalPadding
	viewTop := scrollBounds.Origin.Y
	viewBottom = scrollBounds.Origin.Y + scrollBounds.Size.Height
	if firstTop < viewTop-1.5 || firstBottom > viewBottom+1.5 {
		t.Fatalf("Home left the first row partly hidden: row %v..%v, viewport %v..%v", firstTop, firstBottom, viewTop, viewBottom)
	}
	if math.Abs(float64(firstTop-viewTop)) > 1.5 {
		t.Fatalf("Home aligned the first row at %v, want viewport top %v", firstTop, viewTop)
	}
}

func TestPruneRowRefsDropsMissingRowsAndClearsKeepFlags(t *testing.T) {
	state := &historyState{}
	first := state.rowRef("first")
	state.rowRef("second")
	rows := []presentation.HistoryRow{{ID: "first"}, {ID: "third"}}

	state.pruneRowRefs(rows)
	if got := state.rowRef("first"); got != first {
		t.Fatal("prune replaced the ref of a retained row")
	}
	if _, ok := state.rowRefs["second"]; ok {
		t.Fatal("prune kept the ref of a removed row")
	}

	third := state.rowRef("third")
	state.pruneRowRefs(rows)
	if _, ok := state.rowRefs["first"]; !ok {
		t.Fatal("second prune dropped a retained first-row ref")
	}
	if _, ok := state.rowRefs["third"]; !ok {
		t.Fatal("second prune dropped a retained third-row ref")
	}
	if got := state.rowRef("third"); got != third {
		t.Fatal("second prune replaced a retained third-row ref")
	}
	if got := state.rowRef("first"); got != first {
		t.Fatal("second prune replaced a retained first-row ref")
	}
}
