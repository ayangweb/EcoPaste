package desktopui

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func liveUpdateHistory(count int) *fakeHistory {
	items := make([]presentation.HistoryItem, count)
	for i := range items {
		items[i] = presentation.HistoryItem{
			ID:            fmt.Sprintf("entry-%03d", i+1),
			Kind:          "text",
			Title:         fmt.Sprintf("Entry %03d", i+1),
			SourceAppIcon: fmt.Sprintf("C:\\icons\\entry-%03d.png", i+1),
			CreatedAt:     time.Now(),
		}
	}
	return &fakeHistory{items: items, updates: make(chan struct{}, 1)}
}

func prependLiveItem(t *testing.T, history *fakeHistory, id, title string) {
	t.Helper()
	history.mu.Lock()
	history.items = append([]presentation.HistoryItem{{
		ID:            id,
		Kind:          "image",
		Title:         title,
		SourceAppIcon: "C:\\icons\\fresh.png",
		CreatedAt:     time.Now(),
	}}, history.items...)
	history.mu.Unlock()
	history.updates <- struct{}{}
}

func TestPanelNewRowAtTopStaysVisibleAtTop(t *testing.T) {
	history := liveUpdateHistory(30)
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Entry 001", 2*time.Second)
	waitPreviewed(t, app, history, "entry-001")
	if got := listOffsetY(t, app); got != 0 {
		t.Fatalf("list starts at offset %v, want 0", got)
	}

	prependLiveItem(t, history, "fresh", "Fresh clip")
	app.WaitFor("text:Fresh clip", 2*time.Second)
	app.WaitFor("text:"+labelCount(31), 2*time.Second)

	if got := listOffsetY(t, app); got != 0 {
		t.Fatalf("prepending a row at the top scrolled the list to %v, want it to stay at 0", got)
	}
	scroll := panelListScroll(app)
	row := app.Find("id:history-row-fresh")
	if scroll == nil || row == nil {
		t.Fatal("history scroll view or prepended row is missing")
	}
	rowBounds, scrollBounds := row.Bounds(), scroll.Bounds()
	rowTop := rowBounds.Origin.Y - historyRowVerticalPadding
	rowBottom := rowBounds.Origin.Y + rowBounds.Size.Height + historyRowVerticalPadding
	viewTop := scrollBounds.Origin.Y
	viewBottom := scrollBounds.Origin.Y + scrollBounds.Size.Height
	if rowTop < viewTop-1.5 || rowBottom > viewBottom+1.5 {
		t.Fatalf("prepended row is outside the viewport: row %v..%v, viewport %v..%v (offset %v)",
			rowTop, rowBottom, viewTop, viewBottom, listOffsetY(t, app))
	}
	if math.Abs(float64(rowTop-(viewTop+5))) > 1.5 {
		t.Fatalf("prepended row starts at %v, want the list top padding at %v", rowTop, viewTop+5)
	}
	if !app.Exists("text:Entry 001") {
		t.Fatal("prepending a row dropped the previous first row")
	}
}

func TestPanelNewRowKeepsExistingRowsMounted(t *testing.T) {
	history := liveUpdateHistory(30)
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Entry 001", 2*time.Second)
	waitPreviewed(t, app, history, "entry-001")
	app.Settle()

	beforeRow := app.Find("id:history-row-entry-001")
	beforeIcon := app.Find("id:history-source-icon-entry-001")
	if beforeRow == nil || beforeIcon == nil {
		t.Fatal("first row or its source icon is missing before the update")
	}
	rowID, iconID := beforeRow.ID, beforeIcon.ID

	prependLiveItem(t, history, "fresh", "Fresh clip")
	app.WaitFor("text:Fresh clip", 2*time.Second)
	app.WaitFor("text:"+labelCount(31), 2*time.Second)
	app.Settle()

	afterRow := app.Find("id:history-row-entry-001")
	afterIcon := app.Find("id:history-source-icon-entry-001")
	if afterRow == nil || afterIcon == nil {
		t.Fatal("existing row or its source icon disappeared after the update")
	}
	if afterRow.ID != rowID {
		t.Fatalf("existing row was rebuilt after prepending a row: view %v -> %v", rowID, afterRow.ID)
	}
	if afterIcon.ID != iconID {
		t.Fatalf("existing source icon was rebuilt after prepending a row: view %v -> %v", iconID, afterIcon.ID)
	}
	if fresh := app.Find("id:history-row-fresh"); fresh == nil {
		t.Fatal("prepended row was not mounted")
	}
}
