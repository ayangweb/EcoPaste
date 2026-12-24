package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestPanelCompactCategoriesMovesCollectionsIntoHeader(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "One", CreatedAt: time.Now()},
		},
		panelOptions: presentation.HistoryPanelOptions{CompactCategories: true},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:One", 2*time.Second)
	if len(app.Query("id:panel-capsule-rail")) != 0 {
		t.Fatal("capsule rail still rendered in compact category mode")
	}
	app.WaitFor("id:history-collection-all", 2*time.Second)
	app.WaitFor("id:history-collection-favorite", 2*time.Second)

	before := queryCount(history)
	app.Press("id:history-collection-favorite")
	app.WaitUntil(2*time.Second, func() bool { return queryCount(history) > before })
	history.mu.Lock()
	last := history.queries[len(history.queries)-1]
	history.mu.Unlock()
	if !last.FavoriteOnly {
		t.Fatalf("header favorite icon query = %+v, want FavoriteOnly", last)
	}

	before = queryCount(history)
	app.Press("id:history-collection-all")
	app.WaitUntil(2*time.Second, func() bool { return queryCount(history) > before })
	history.mu.Lock()
	last = history.queries[len(history.queries)-1]
	history.mu.Unlock()
	if last.FavoriteOnly || last.GroupID != "" {
		t.Fatalf("header all icon query = %+v, want unfiltered collection", last)
	}
}

func TestPanelCompactCategoriesKeepsCapsuleWhenGroupsExist(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "One", CreatedAt: time.Now()},
		},
		groups:       []presentation.GroupOption{{ID: "g-work", Name: "Work"}},
		panelOptions: presentation.HistoryPanelOptions{CompactCategories: true},
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:One", 2*time.Second)
	app.WaitFor("id:panel-capsule-rail", 2*time.Second)
	if len(app.Query("id:history-collection-all")) != 0 {
		t.Fatal("compact header icons rendered while custom groups keep the capsule rail")
	}
}

func TestPanelCompactCategoriesAppliesLiveOnUpdates(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "one", Kind: "text", Title: "One", CreatedAt: time.Now()},
		},
		updates: make(chan struct{}, 1),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:One", 2*time.Second)
	app.WaitFor("id:panel-capsule-rail", 2*time.Second)

	history.mu.Lock()
	history.panelOptions.CompactCategories = true
	history.mu.Unlock()
	history.updates <- struct{}{}
	app.WaitFor("id:history-collection-all", 2*time.Second)
	app.WaitForGone("id:panel-capsule-rail", 2*time.Second)
}
