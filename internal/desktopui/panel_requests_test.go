package desktopui

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type blockingListHistory struct {
	*fakeHistory
	mu           sync.Mutex
	blockKeyword string
	started      chan struct{}
	canceled     chan struct{}
}

func (h *blockingListHistory) List(ctx context.Context, query presentation.HistoryQuery) (presentation.HistoryPage, error) {
	h.mu.Lock()
	block := h.blockKeyword != "" && query.Keyword == h.blockKeyword
	h.mu.Unlock()
	if block {
		select {
		case h.started <- struct{}{}:
		default:
		}
		<-ctx.Done()
		select {
		case h.canceled <- struct{}{}:
		default:
		}
		return presentation.HistoryPage{}, ctx.Err()
	}
	return h.fakeHistory.List(ctx, query)
}

func (h *blockingListHistory) setBlockedKeyword(keyword string) {
	h.mu.Lock()
	h.blockKeyword = keyword
	h.mu.Unlock()
}

type blockingPreviewHistory struct {
	*fakeHistory
	blockID  string
	started  chan struct{}
	canceled chan struct{}
}

func (h *blockingPreviewHistory) Preview(ctx context.Context, id string) (presentation.HistoryPreview, error) {
	if id == h.blockID {
		select {
		case h.started <- struct{}{}:
		default:
		}
		<-ctx.Done()
		select {
		case h.canceled <- struct{}{}:
		default:
		}
		return presentation.HistoryPreview{}, ctx.Err()
	}
	return h.fakeHistory.Preview(ctx, id)
}

func startPanelWithClock(t *testing.T, model Model, clock *core.ManualClock) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(model)(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Clock(clock), nsgotest.Size(420, 612), nsgotest.ManualFrames())
}

func waitChannel(t *testing.T, app *nsgotest.App, ch <-chan struct{}, what string) {
	t.Helper()
	var received bool
	app.WaitUntil(2*time.Second, func() bool {
		if received {
			return true
		}
		select {
		case <-ch:
			received = true
		default:
		}
		return received
	})
}

func TestPanelSearchDebouncesQueries(t *testing.T) {
	history := &fakeHistory{items: panelHistoryItems()}
	clock := core.NewManualClock(time.Unix(0, 0))
	app := startPanelWithClock(t, Model{History: history}, clock)
	app.WaitFor("text:First clip", 2*time.Second)

	history.mu.Lock()
	before := len(history.queries)
	history.mu.Unlock()

	app.Type("id:history-search", "sl")
	app.Settle()
	history.mu.Lock()
	afterType := len(history.queries)
	history.mu.Unlock()
	if afterType != before {
		t.Fatalf("queries ran before debounce: %d -> %d", before, afterType)
	}

	clock.Advance(searchDebounce - time.Millisecond)
	app.Settle()
	history.mu.Lock()
	early := len(history.queries)
	history.mu.Unlock()
	if early != before {
		t.Fatalf("queries ran before debounce elapsed: %d -> %d", before, early)
	}

	clock.Advance(time.Millisecond)
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return len(history.queries) == before+1
	})
	history.mu.Lock()
	last := history.queries[len(history.queries)-1]
	history.mu.Unlock()
	if last.Keyword != "sl" {
		t.Fatalf("debounced query keyword = %q, want %q", last.Keyword, "sl")
	}
}

func TestPanelSearchCancelsInFlightQueryAndPendingDebounce(t *testing.T) {
	history := &blockingListHistory{
		fakeHistory: &fakeHistory{items: panelHistoryItems()},
		started:     make(chan struct{}, 4),
		canceled:    make(chan struct{}, 4),
	}
	history.setBlockedKeyword("slow")
	clock := core.NewManualClock(time.Unix(0, 0))
	app := startPanelWithClock(t, Model{History: history}, clock)
	app.WaitFor("text:First clip", 2*time.Second)

	app.Type("id:history-search", "slow")
	clock.Advance(searchDebounce)
	waitChannel(t, app, history.started, "slow query to start")

	history.fakeHistory.mu.Lock()
	clearBefore := len(history.fakeHistory.queries)
	history.fakeHistory.mu.Unlock()
	app.Clear("id:history-search")
	clock.Advance(searchDebounce)
	waitChannel(t, app, history.canceled, "superseded query to be canceled")
	app.WaitUntil(2*time.Second, func() bool {
		history.fakeHistory.mu.Lock()
		defer history.fakeHistory.mu.Unlock()
		return len(history.fakeHistory.queries) > clearBefore
	})
	app.WaitFor("text:First clip", 2*time.Second)

	history.fakeHistory.mu.Lock()
	before := len(history.fakeHistory.queries)
	history.fakeHistory.mu.Unlock()
	app.Type("id:history-search", "pending")
	clock.Advance(searchDebounce - 20*time.Millisecond)
	app.SetEnvironment(panelTestEnv(core.LifecycleInactive))
	history.fakeHistory.mu.Lock()
	afterHide := len(history.fakeHistory.queries)
	history.fakeHistory.mu.Unlock()
	if afterHide != before {
		t.Fatalf("pending search ran before hide: %d -> %d", before, afterHide)
	}
	clock.Advance(searchDebounce + time.Second)
	app.Settle()
	history.fakeHistory.mu.Lock()
	afterWait := len(history.fakeHistory.queries)
	history.fakeHistory.mu.Unlock()
	if afterWait != before {
		t.Fatalf("debounced search ran after hide: %d -> %d", before, afterWait)
	}
}

func TestPanelHideCancelsInFlightQuery(t *testing.T) {
	history := &blockingListHistory{
		fakeHistory: &fakeHistory{items: panelHistoryItems()},
		started:     make(chan struct{}, 4),
		canceled:    make(chan struct{}, 4),
	}
	history.setBlockedKeyword("slow")
	clock := core.NewManualClock(time.Unix(0, 0))
	app := startPanelWithClock(t, Model{History: history}, clock)
	app.WaitFor("text:First clip", 2*time.Second)

	app.Type("id:history-search", "slow")
	clock.Advance(searchDebounce)
	waitChannel(t, app, history.started, "slow query to start")
	app.SetEnvironment(panelTestEnv(core.LifecycleInactive))
	waitChannel(t, app, history.canceled, "hidden panel's query to be canceled")
}

func TestHiddenPanelSkipsHistoryUpdates(t *testing.T) {
	history := &fakeHistory{
		items:   panelHistoryItems(),
		updates: make(chan struct{}, 1),
	}
	var visible *core.Signal[bool]
	ready := make(chan *core.Signal[bool], 1)
	model := Model{History: history}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		visible = core.NewSignal(cx, false)
		model.PanelVisible = visible
		select {
		case ready <- visible:
		default:
		}
		return ClipboardPanel(model)(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleInactive)), nsgotest.Size(420, 612), nsgotest.ManualFrames())
	visible = <-ready
	app.Settle()
	history.mu.Lock()
	initialQueries := len(history.queries)
	initialGroups := history.groupCalls
	history.mu.Unlock()
	if initialQueries != 0 || initialGroups != 0 {
		t.Fatalf("hidden panel queried on startup: queries=%d groups=%d", initialQueries, initialGroups)
	}

	history.updates <- struct{}{}
	app.WaitUntil(2*time.Second, func() bool { return len(history.updates) == 0 })
	app.Settle()
	time.Sleep(20 * time.Millisecond)
	app.Settle()
	history.mu.Lock()
	hiddenQueries := len(history.queries)
	history.mu.Unlock()
	if hiddenQueries != 0 {
		t.Fatalf("hidden panel ran %d queries, want 0", hiddenQueries)
	}

	visible.Set(true)
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return len(history.queries) == 1
	})
	history.mu.Lock()
	openedQueries := len(history.queries)
	history.mu.Unlock()
	history.updates <- struct{}{}
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return len(history.queries) == openedQueries+1
	})
}

func TestPanelUpdateDoesNotReloadGroups(t *testing.T) {
	history := &fakeHistory{
		items:   panelHistoryItems(),
		updates: make(chan struct{}, 1),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)

	history.mu.Lock()
	queriesBefore := len(history.queries)
	groupsBefore := history.groupCalls
	history.mu.Unlock()
	if groupsBefore == 0 {
		t.Fatal("initial open did not load groups")
	}

	history.updates <- struct{}{}
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return len(history.queries) > queriesBefore
	})
	history.mu.Lock()
	groupsAfter := history.groupCalls
	history.mu.Unlock()
	if groupsAfter != groupsBefore {
		t.Fatalf("groups reloaded on clipboard update: %d -> %d", groupsBefore, groupsAfter)
	}
}

func TestPanelPreviewCancelsSupersededRequest(t *testing.T) {
	history := &blockingPreviewHistory{
		fakeHistory: &fakeHistory{
			items: panelHistoryItems(),
			preview: presentation.HistoryPreview{
				Enabled: true,
				Kind:    "text",
				Title:   "Second clip",
				Text:    "Second body",
			},
		},
		blockID:  "one",
		started:  make(chan struct{}, 4),
		canceled: make(chan struct{}, 4),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitChannel(t, app, history.started, "blocked preview to start")

	app.Press("text:Second clip")
	waitChannel(t, app, history.canceled, "superseded preview to be canceled")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.previewedID == "two"
	})
}

func TestPanelHideCancelsInFlightPreviewAndReloadsOnReopen(t *testing.T) {
	history := &blockingPreviewHistory{
		fakeHistory: &fakeHistory{items: panelHistoryItems()},
		blockID:     "one",
		started:     make(chan struct{}, 4),
		canceled:    make(chan struct{}, 4),
	}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:First clip", 2*time.Second)
	waitChannel(t, app, history.started, "blocked preview to start")

	app.SetEnvironment(panelTestEnv(core.LifecycleInactive))
	waitChannel(t, app, history.canceled, "hidden panel's preview to be canceled")

	app.SetEnvironment(panelTestEnv(core.LifecycleActive))
	app.WaitFor("text:First clip", 2*time.Second)
	waitChannel(t, app, history.started, "reopened panel to reload preview")
}
