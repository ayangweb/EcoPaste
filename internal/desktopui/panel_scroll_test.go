package desktopui

import (
	"fmt"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func listScrollOffset(t *testing.T, app *nsgotest.App) int {
	t.Helper()
	root := app.Find("id:history-list")
	var walk func(v *nsgotest.View) *nsgotest.View
	walk = func(v *nsgotest.View) *nsgotest.View {
		if v.Kind == nsgotest.KindScroll {
			return v
		}
		for _, child := range v.Children {
			if found := walk(child); found != nil {
				return found
			}
		}
		return nil
	}
	scroll := walk(root)
	if scroll == nil {
		t.Fatal("history-list has no scroll view")
	}
	return int(scroll.Offset.Y)
}

func TestPanelCollectionSwitchKeepsListTopPadding(t *testing.T) {
	items := make([]presentation.HistoryItem, 0, 25)
	for i := 1; i <= 25; i++ {
		items = append(items, presentation.HistoryItem{
			ID:       fmt.Sprintf("item-%02d", i),
			Kind:     "text",
			Title:    fmt.Sprintf("Item %02d", i),
			Favorite: i%6 == 1,
		})
	}
	history := &fakeHistory{items: items}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Item 01", 2*time.Second)
	if got := listScrollOffset(t, app); got != 0 {
		t.Fatalf("fresh panel list offset = %v, want 0", got)
	}

	app.Scroll("id:history-list", 300)
	app.WaitUntil(2*time.Second, func() bool { return listScrollOffset(t, app) > 0 })

	before := queryCount(history)
	app.Press("id:capsule-favorite")
	app.WaitUntil(2*time.Second, func() bool { return queryCount(history) > before })
	app.WaitFor("text:Item 01", 2*time.Second)

	before = queryCount(history)
	app.Press("id:capsule-all")
	app.WaitUntil(2*time.Second, func() bool { return queryCount(history) > before })
	app.WaitFor("text:Item 01", 2*time.Second)
	// Switching back must land on the very top (offset 0, keeping the list's
	// top padding), not aligned to the first row's edge.
	if got := listScrollOffset(t, app); got != 0 {
		t.Fatalf("list offset after switching collection = %v, want 0", got)
	}
}
