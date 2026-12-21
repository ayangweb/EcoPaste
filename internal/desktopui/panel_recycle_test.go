package desktopui

import (
	"fmt"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestHistoryListShowsRecycledRowsAfterScroll(t *testing.T) {
	items := make([]presentation.HistoryItem, 40)
	for i := range items {
		items[i] = presentation.HistoryItem{
			ID:    fmt.Sprintf("entry-%03d", i+1),
			Kind:  "text",
			Title: fmt.Sprintf("Entry %03d", i+1),
		}
	}
	app := startPanel(t, Model{History: &fakeHistory{items: items}})
	app.WaitFor("text:Entry 001", 2*time.Second)

	app.Scroll("id:history-list", 50000)
	app.Settle()
	app.WaitFor("text:Entry 040", 2*time.Second)
	app.WaitFor("id:history-row-entry-040", 2*time.Second)
	if app.Exists("id:history-row-entry-001") {
		t.Fatal("a recycled cell kept the first row's identity")
	}
}
