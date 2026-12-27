package desktopui

import (
	"fmt"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPanelLoadsMoreHistoryPagesOnScroll(t *testing.T) {
	items := make([]presentation.HistoryItem, 170)
	for i := range items {
		items[i] = presentation.HistoryItem{
			ID:        fmt.Sprintf("entry-%03d", i+1),
			Kind:      "text",
			Title:     fmt.Sprintf("Entry %03d", i+1),
			CreatedAt: time.Now().Add(-time.Duration(i) * time.Second),
		}
	}
	history := &fakeHistory{items: items}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Entry 001", 2*time.Second)

	offsets := func() []int {
		history.mu.Lock()
		defer history.mu.Unlock()
		out := make([]int, 0, len(history.queries))
		for _, query := range history.queries {
			out = append(out, query.Offset)
		}
		return out
	}
	hasOffset := func(want int) bool {
		for _, offset := range offsets() {
			if offset == want {
				return true
			}
		}
		return false
	}
	app.WaitUntil(2*time.Second, func() bool { return hasOffset(0) })
	history.mu.Lock()
	first := history.queries[0]
	history.mu.Unlock()
	if first.Limit != historyPageSize {
		t.Fatalf("first page limit = %d, want %d", first.Limit, historyPageSize)
	}

	app.Scroll("id:history-list", 50000)
	app.WaitUntil(2*time.Second, func() bool { return hasOffset(80) })
	app.Scroll("id:history-list", 50000)
	app.WaitUntil(2*time.Second, func() bool { return hasOffset(160) })
	app.Settle()

	history.mu.Lock()
	got := append([]presentation.HistoryQuery(nil), history.queries...)
	history.mu.Unlock()
	counts := map[int]int{}
	for _, query := range got {
		if query.Limit != historyPageSize {
			t.Fatalf("query limit = %d, want %d", query.Limit, historyPageSize)
		}
		counts[query.Offset]++
	}
	if counts[0] == 0 || counts[80] != 1 || counts[160] != 1 || len(counts) != 3 {
		t.Fatalf("query offsets = %+v, want initial page once and next pages at 80 and 160", counts)
	}
	if got[len(got)-1].Offset != 160 {
		t.Fatalf("last query offset = %d, want 160", got[len(got)-1].Offset)
	}
}

func TestLoadMoreAppendsPagesAndStopsAtEnd(t *testing.T) {
	items := make([]presentation.HistoryItem, 170)
	for i := range items {
		items[i] = presentation.HistoryItem{ID: fmt.Sprintf("entry-%03d", i+1), Kind: "text", Title: fmt.Sprintf("Entry %03d", i+1)}
	}
	history := &fakeHistory{items: items}
	var state *historyState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		if state == nil {
			state = newHistoryState(cx, history, nil)
			cx.Effect(func() {
				state.hasMore.Get()
				state.loading.Get()
				state.rows.Get()
			})
		}
		return core.View{}
	})
	snapshot := func() (count, selected int, hasMore bool) {
		var result [3]int
		app.Post(func() {
			result[0] = len(state.items.Get())
			result[1] = len(state.rows.Get())
			if state.hasMore.Get() {
				result[2] = 1
			}
		})
		app.Settle()
		return result[0], result[1], result[2] == 1
	}
	app.WaitUntil(2*time.Second, func() bool {
		count, rows, _ := snapshot()
		return count == 80 && rows == 80
	})
	app.Post(func() {
		state.selectRow("entry-005")
		state.loadMore()
	})
	app.WaitUntil(2*time.Second, func() bool {
		count, _, _ := snapshot()
		return count == 160
	})
	app.Post(func() { state.loadMore() })
	app.WaitUntil(2*time.Second, func() bool {
		count, _, hasMore := snapshot()
		return count == 170 && !hasMore
	})
	app.Post(func() {
		if got := state.selectedID.Get(); got != "entry-005" {
			t.Errorf("selection after load more = %q, want entry-005", got)
		}
		state.loadMore()
	})
	app.Settle()
	history.mu.Lock()
	queryCount := len(history.queries)
	history.mu.Unlock()
	if queryCount != 3 {
		t.Fatalf("queries after reaching the end = %d, want 3", queryCount)
	}
}

func TestHistoryScrollBeforeClick(t *testing.T) {
	items := make([]presentation.HistoryItem, 40)
	for i := range items {
		items[i] = presentation.HistoryItem{ID: fmt.Sprint(i), Kind: "text", Title: fmt.Sprintf("Wheel %d", i)}
	}
	app := startPanel(t, Model{History: &fakeHistory{items: items}})
	y := func() core.Points { return app.WaitFor("text:Wheel 2", 2*time.Second).WindowFrame().Origin.Y }
	before := y()
	app.Scroll("id:history-list", 48)
	app.Settle()
	if y() >= before {
		t.Fatal("scroll did not advance list before click")
	}
	app.Scroll("id:history-list", -48)
	app.Settle()
	if y() != before {
		t.Fatal("reverse scroll did not restore start")
	}
}
