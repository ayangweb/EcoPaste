package desktopui

import (
	"context"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type selectionHistory struct {
	*fakeHistory
	requests chan presentation.BatchRequest
}

func (h *selectionHistory) MatchingItems(ctx context.Context, q presentation.HistoryQuery) ([]presentation.SelectionItem, error) {
	q.Limit = 0
	page, err := h.List(ctx, q)
	var items []presentation.SelectionItem
	for _, row := range presentation.HistoryRows(page.Items) {
		items = append(items, row.SelectionItem())
	}
	return items, err
}
func (h *selectionHistory) Batch(_ context.Context, r presentation.BatchRequest) (bool, error) {
	h.requests <- r
	return true, nil
}
func selectionHistoryFixture(count int) *selectionHistory {
	h := &selectionHistory{fakeHistory: &fakeHistory{}, requests: make(chan presentation.BatchRequest, 5)}
	for i := range count {
		id := fmt.Sprint(i)
		h.items = append(h.items, presentation.HistoryItem{ID: id, Title: "Card " + id, Kind: "text", CanDelete: i != 1, Favorite: i == 1})
	}
	return h
}
func (h *selectionHistory) next(t *testing.T) presentation.BatchRequest {
	t.Helper()
	select {
	case req := <-h.requests:
		return req
	case <-time.After(2 * time.Second):
		t.Fatal("batch did not reach history model")
		return presentation.BatchRequest{}
	}
}
func TestPanelBatchClicksAndKeyboard(t *testing.T) {
	h := selectionHistoryFixture(5)
	h.panelOptions.Behavior = presentation.PanelBehavior{SingleClick: true, Paste: true}
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", 2*time.Second)
	app.PressWith("text:Card 3", core.Modifiers{Control: true})
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), time.Second)
	app.Press("text:Card 2")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 3), time.Second)
	app.Press("text:Card 0")
	app.Key("ctrl+c")
	req := h.next(t)
	if req.Action != presentation.BatchCopy || !slices.Equal(req.IDs, []string{"3", "2"}) {
		t.Fatalf("copy = %+v", req)
	}
	app.WaitFor("id:history-multi", time.Second)
	h.mu.Lock()
	pastes := h.pasteCalls
	h.mu.Unlock()
	if pastes != 0 {
		t.Fatal("selection fired single click paste")
	}
	app.Press("id:history-multi")
	app.Press("text:Card 4")
	app.PressWith("text:Card 1", core.Modifiers{Shift: true})
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 4), time.Second)
	app.Key("shift+down")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 3), time.Second)
	app.Key("enter")
	req = h.next(t)
	if req.Action != presentation.BatchPaste || !slices.Equal(req.IDs, []string{"4", "3", "2"}) {
		t.Fatalf("paste = %+v", req)
	}
}
func TestPanelBatchSelectAllAndProtectedDelete(t *testing.T) {
	h := selectionHistoryFixture(165)
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", 2*time.Second)
	app.Key("ctrl+a")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 165), 2*time.Second)
	app.Key("backspace")
	app.WaitFor("text:"+i18n.Tf(i18n.BatchDeleteTitle, 164), time.Second)
	app.Press("id:delete-cancel")
	app.WaitForGone("id:delete-confirm", time.Second)
	app.Key("backspace")
	app.WaitFor("id:delete-confirm", time.Second)
	app.Press("id:delete-confirm-action")
	req := h.next(t)
	if req.Action != presentation.BatchDelete || len(req.IDs) != 164 || slices.Contains(req.IDs, "1") || req.IDs[163] != "164" || req.Protected != 1 {
		t.Fatalf("incorrect deletion set of %d", len(req.IDs))
	}
}
func TestPanelBatchHeaderClearDeletesSelectionOnly(t *testing.T) {
	h := selectionHistoryFixture(4)
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", 2*time.Second)
	app.Press("id:history-multi")
	app.Press("text:Card 3")
	app.Press("text:Card 1")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), time.Second)
	app.WaitUntil(time.Second, func() bool {
		view := app.Find("id:history-clear")
		return view != nil && !view.Props.Disabled
	})
	app.Press("id:history-clear")
	app.WaitFor("text:"+i18n.Tf(i18n.BatchDeleteTitle, 1), time.Second)
	if app.Exists("id:clear-confirm") {
		t.Fatal("toolbar delete opened the clear-all dialog during selection")
	}
	app.Press("id:delete-confirm-action")
	req := h.next(t)
	if req.Action != presentation.BatchDelete || !slices.Equal(req.IDs, []string{"3"}) || req.Protected != 1 {
		t.Fatalf("toolbar delete = %+v", req)
	}
}

func TestPanelBatchMenuAndEscape(t *testing.T) {
	h := selectionHistoryFixture(4)
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", 2*time.Second)
	app.Key("shift+down")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), time.Second)
	app.Key("escape")
	app.WaitFor("id:history-multi", time.Second)
	app.Press("id:history-multi")
	app.Press("text:Card 3")
	app.Press("text:Card 1")
	app.RightClick("text:Card 1")
	app.WaitFor("id:batch-favorite", time.Second)
	app.Press("id:batch-favorite")
	req := h.next(t)
	if req.Action != presentation.BatchFavorite || !slices.Equal(req.IDs, []string{"3", "1"}) {
		t.Fatalf("favorite = %+v", req)
	}
}

func TestPanelBatchHeaderEntryWithoutFooterActions(t *testing.T) {
	h := selectionHistoryFixture(4)
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", 2*time.Second)
	search := app.WaitFor("id:history-search-slot", 2*time.Second)
	multiSlot := app.WaitFor("id:history-toolbar-multi", 2*time.Second)
	clearSlot := app.WaitFor("id:history-toolbar-clear", 2*time.Second)
	multi := app.WaitFor("id:history-multi", 2*time.Second)
	if math.Abs(float64(multiSlot.Frame.Size.Width)-panelHeaderIconSize) > 0.5 ||
		math.Abs(float64(multiSlot.Frame.Size.Height)-panelHeaderIconSize) > 0.5 {
		t.Fatalf("multi-select slot = %v x %v, want %v square", multiSlot.Frame.Size.Width, multiSlot.Frame.Size.Height, panelHeaderIconSize)
	}
	if gap := float64(multiSlot.Frame.Origin.X) - float64(search.Frame.Origin.X+search.Frame.Size.Width); math.Abs(gap-10) > 0.5 {
		t.Fatalf("gap between search and multi-select = %v, want 10 (search=%+v multi=%+v)", gap, search.Frame, multiSlot.Frame)
	}
	if gap := float64(clearSlot.Frame.Origin.X) - float64(multiSlot.Frame.Origin.X+multiSlot.Frame.Size.Width); math.Abs(gap-2) > 0.5 {
		t.Fatalf("gap between multi-select and clear = %v, want 2", gap)
	}
	if got := multi.Props.Description; got != i18n.T(i18n.MultiSelectTooltip) {
		t.Fatalf("multi-select tooltip = %q, want %q", got, i18n.T(i18n.MultiSelectTooltip))
	}
	clear := app.WaitFor("id:history-clear", time.Second)
	if clear.Props.Disabled || clear.Props.Label != i18n.T(i18n.PanelClearHistory) {
		t.Fatalf("idle clear button = disabled:%v label:%q", clear.Props.Disabled, clear.Props.Label)
	}
	multiX := multiSlot.Frame.Origin.X
	clearX := clearSlot.Frame.Origin.X

	app.Press("id:history-multi")
	exit := app.WaitFor("id:history-exit-multi", time.Second)
	if exitSlot := app.WaitFor("id:history-toolbar-multi", time.Second); exitSlot.Frame.Origin.X != multiX {
		t.Fatalf("selection toggle moved from %v to %v when entering selection", multiX, exitSlot.Frame.Origin.X)
	}
	if exit.Props.Description != i18n.T(i18n.ExitSelectionTooltip) {
		t.Fatalf("exit tooltip = %q", exit.Props.Description)
	}
	if clearSlot := app.WaitFor("id:history-toolbar-clear", time.Second); clearSlot.Frame.Origin.X != clearX {
		t.Fatalf("clear slot moved from %v to %v when entering selection", clearX, clearSlot.Frame.Origin.X)
	}
	app.WaitUntil(2*time.Second, func() bool {
		view := app.Find("id:history-clear")
		return view != nil && view.Props.Disabled && view.Props.Description == i18n.T(i18n.BatchDeleteTooltip)
	})
	if clear = app.Find("id:history-clear"); clear == nil || !clear.Props.Disabled || clear.Props.Description != i18n.T(i18n.BatchDeleteTooltip) {
		t.Fatalf("empty selection delete button = %+v", clear)
	}
	app.Press("text:Card 0")
	app.Press("text:Card 2")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), time.Second)
	app.WaitUntil(time.Second, func() bool {
		view := app.Find("id:history-clear")
		return view != nil && !view.Props.Disabled
	})
	app.Press("id:history-clear")
	app.WaitFor("id:delete-confirm", time.Second)
	if app.Exists("id:clear-confirm") {
		t.Fatal("toolbar delete opened the clear-all dialog during selection")
	}
	app.Press("id:delete-cancel")
	app.WaitForGone("id:delete-confirm", time.Second)
	for _, id := range []string{"history-all", "history-batch-paste", "history-batch-copy", "history-batch-delete", "history-batch-menu"} {
		if app.Exists("id:" + id) {
			t.Fatalf("footer action %q stayed visible during selection", id)
		}
	}
	app.Press("id:history-exit-multi")
	app.WaitFor("id:history-multi", time.Second)
	app.WaitFor("id:history-clear", time.Second)
}

func TestPanelBatchReverseTransferAndRightClick(t *testing.T) {
	h := selectionHistoryFixture(4)
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", 2*time.Second)
	app.Press("id:history-multi")
	app.Press("text:Card 1")
	app.RightClick("text:Card 1")
	app.WaitFor("id:batch-copy", time.Second)
	if app.Exists("id:batch-paste-reverse") || app.Exists("id:batch-copy-reverse") {
		t.Fatal("single item selection offered reverse transfer")
	}
	app.Press("id:batch-copy")
	if req := h.next(t); req.Action != presentation.BatchCopy || req.Reverse || !slices.Equal(req.IDs, []string{"1"}) {
		t.Fatalf("single copy = %+v", req)
	}
	app.WaitFor("id:history-multi", time.Second)

	app.Press("id:history-multi")
	app.Press("text:Card 3")
	app.Press("text:Card 0")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), time.Second)
	// Right-clicking an unchecked row checks it and keeps selection mode.
	app.RightClick("text:Card 2")
	app.WaitFor("id:batch-paste-reverse", time.Second)
	if !app.Exists("id:history-exit-multi") {
		t.Fatal("right-clicking an unchecked row exited selection mode")
	}
	if count := i18n.Tf(i18n.SelectedCount, 3); !app.Exists("text:" + count) {
		t.Fatalf("right-clicked row was not added to selection")
	}
	app.Press("id:batch-paste-reverse")
	req := h.next(t)
	if req.Action != presentation.BatchPaste || !req.Reverse || !slices.Equal(req.IDs, []string{"3", "0", "2"}) ||
		!slices.Equal(req.TransferIDs(), []string{"2", "0", "3"}) {
		t.Fatalf("reverse paste = %+v", req)
	}
	app.WaitFor("id:history-multi", time.Second)

	app.Press("id:history-multi")
	app.Press("text:Card 0")
	app.Press("text:Card 3")
	app.RightClick("text:Card 0")
	app.Press("id:batch-copy-reverse")
	req = h.next(t)
	if req.Action != presentation.BatchCopy || !req.Reverse || !slices.Equal(req.TransferIDs(), []string{"3", "0"}) {
		t.Fatalf("reverse copy = %+v", req)
	}
}
func TestPanelBatchSearchOwnsEditing(t *testing.T) {
	h := selectionHistoryFixture(4)
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", 2*time.Second)
	app.Type("id:history-search", "Card")
	app.Key("ctrl+a")
	app.KeyPress("id:history-search", "Backspace")
	app.WaitUntil(time.Second, func() bool { return searchText(app) == "" })
	if app.Exists("id:history-exit-multi") || app.Exists("id:delete-confirm") {
		t.Fatal("editing changed the row selection")
	}
	app.Press("id:history-multi")
	app.Press("text:Card 2")
	app.Type("id:history-search", "3")
	app.WaitFor("id:history-multi", time.Second)
	app.WaitForGone("text:Card 2", time.Second)
}

func TestPanelBatchArrowFocusPreservesSelection(t *testing.T) {
	h := selectionHistoryFixture(5)
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", 2*time.Second)
	app.Press("id:history-multi")
	app.Press("text:Card 2")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), time.Second)
	if !app.Exists("id:history-row-badge-2") {
		t.Fatal("selection badge missing for the toggled row")
	}
	app.Key("down")
	app.Settle()
	app.Key("space")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), time.Second)
	app.Key("end")
	app.Settle()
	app.Key("space")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 3), time.Second)
	app.Key("ctrl+c")
	req := h.next(t)
	if req.Action != presentation.BatchCopy || !slices.Equal(req.IDs, []string{"2", "3", "4"}) {
		t.Fatalf("copy after keyboard focus = %+v", req)
	}
}

func TestPanelPinnedFocusLossKeepsMultiSelection(t *testing.T) {
	h := selectionHistoryFixture(4)
	var active, visible, pinned *core.Signal[bool]
	lost := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		active = core.NewSignal(cx, true)
		visible = core.NewSignal(cx, true)
		pinned = core.NewSignal(cx, true)
		return ClipboardPanel(Model{
			History:      h,
			Pinned:       pinned,
			PanelActive:  active,
			PanelVisible: visible,
			OnFocusLost:  func() { lost++ },
		})(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(420, 612))
	app.WaitFor("text:Card 0", 2*time.Second)
	app.Press("id:history-multi")
	app.WaitFor("id:history-exit-multi", time.Second)
	app.Press("text:Card 2")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), time.Second)

	// A pinned panel stays visible when it loses keyboard ownership, so the
	// selection and its badges survive and can continue where they left off.
	active.Set(false)
	app.Settle()
	if lost != 0 {
		t.Fatalf("pinned focus loss called OnFocusLost %d times", lost)
	}
	if !app.Exists("id:history-exit-multi") || !app.Exists("text:"+i18n.Tf(i18n.SelectedCount, 1)) {
		t.Fatal("pinned focus loss exited selection")
	}
	active.Set(true)
	app.Settle()
	app.Press("text:Card 0")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), time.Second)
	app.Key("ctrl+c")
	if req := h.next(t); req.Action != presentation.BatchCopy || !slices.Equal(req.IDs, []string{"2", "0"}) {
		t.Fatalf("copy after refocus = %+v", req)
	}
	app.WaitFor("id:history-multi", time.Second)

	// Hiding the panel still clears selection for the next open.
	app.Press("id:history-multi")
	app.Press("text:Card 1")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), time.Second)
	visible.Set(false)
	active.Set(false)
	app.Settle()
	if app.Exists("id:history-exit-multi") || !app.Exists("id:history-multi") {
		t.Fatal("hiding the panel kept selection mode")
	}
	if app.Exists("id:history-row-badge-1") {
		t.Fatal("hiding the panel kept the selection badge")
	}
}

func TestPanelBatchBackgroundRefreshPrunesAndKeepsFocusFallback(t *testing.T) {
	h := selectionHistoryFixture(4)
	h.updates = make(chan struct{}, 1)
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", 2*time.Second)
	app.Press("id:history-multi")
	app.Press("text:Card 2")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), time.Second)
	app.Press("text:Card 3")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 2), time.Second)

	h.mu.Lock()
	h.items = slices.DeleteFunc(h.items, func(item presentation.HistoryItem) bool { return item.ID == "2" })
	h.mu.Unlock()
	h.updates <- struct{}{}
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), 2*time.Second)

	h.mu.Lock()
	h.items = append([]presentation.HistoryItem{{ID: "fresh", Kind: "text", Title: "Card fresh", CanDelete: true}}, h.items...)
	h.mu.Unlock()
	h.updates <- struct{}{}
	app.WaitFor("text:Card fresh", 2*time.Second)
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), 2*time.Second)
	app.Key("ctrl+c")
	req := h.next(t)
	if req.Action != presentation.BatchCopy || !slices.Equal(req.IDs, []string{"3"}) {
		t.Fatalf("copy after background changes = %+v", req)
	}
	app.WaitFor("id:history-multi", time.Second)

	// Removing the focused row falls back to the nearest row while keeping
	// selection mode and its empty checked set active.
	app.Press("id:history-multi")
	app.Press("text:Card 1")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), time.Second)
	h.mu.Lock()
	h.items = slices.DeleteFunc(h.items, func(item presentation.HistoryItem) bool { return item.ID == "1" })
	h.mu.Unlock()
	h.updates <- struct{}{}
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 0), 2*time.Second)
	if !app.Exists("id:history-exit-multi") {
		t.Fatal("removing the focused row exited selection mode")
	}
	app.Key("space")
	app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 1), time.Second)
	app.Key("ctrl+c")
	req = h.next(t)
	if req.Action != presentation.BatchCopy || !slices.Equal(req.IDs, []string{"3"}) {
		t.Fatalf("focus fallback selected = %+v", req)
	}
}

func TestPanelBatchCustomizedShortcutsRouteToBatch(t *testing.T) {
	h := selectionHistoryFixture(5)
	shortcuts := settings.Default().Shortcuts
	shortcuts.Window.Copy = settings.ShortcutBinding{Enabled: true, Keys: "Alt+C"}
	shortcuts.Window.CopyPlain = settings.ShortcutBinding{Enabled: true, Keys: "Alt+Shift+C"}
	shortcuts.Window.Paste = settings.ShortcutBinding{Enabled: true, Keys: "Alt+V"}
	shortcuts.Window.Favorite = settings.ShortcutBinding{Enabled: true, Keys: "Alt+F"}
	shortcuts.Window.Pin = settings.ShortcutBinding{Enabled: true, Keys: "Alt+P"}
	shortcuts.Window.Delete = settings.ShortcutBinding{Enabled: true, Keys: "Alt+Backspace"}
	h.panelOptions.Shortcuts = presentation.PanelShortcutsFromSettings(shortcuts)
	app := startPanel(t, Model{History: h})
	app.WaitFor("text:Card 0", 2*time.Second)

	selectAll := func() {
		t.Helper()
		app.Key("ctrl+a")
		app.WaitFor("text:"+i18n.Tf(i18n.SelectedCount, 5), 2*time.Second)
	}
	selectAll()
	app.Key("ctrl+1")
	app.Settle()
	h.mu.Lock()
	pastes := h.pasteCalls
	h.mu.Unlock()
	if pastes != 0 || !app.Exists("id:history-exit-multi") {
		t.Fatal("numbered paste ran while selection mode was active")
	}
	app.Key("alt+c")
	if req := h.next(t); req.Action != presentation.BatchCopy || !slices.Equal(req.IDs, []string{"0", "1", "2", "3", "4"}) {
		t.Fatalf("custom copy = %+v", req)
	}
	app.WaitFor("id:history-multi", time.Second)

	for _, tc := range []struct {
		key    string
		action presentation.BatchAction
	}{
		{"alt+f", presentation.BatchFavorite},
		{"alt+p", presentation.BatchPin},
		{"alt+shift+c", presentation.BatchCopy},
		{"alt+v", presentation.BatchPaste},
	} {
		selectAll()
		app.Key(tc.key)
		req := h.next(t)
		if req.Action != tc.action || !slices.Equal(req.IDs, []string{"0", "1", "2", "3", "4"}) {
			t.Fatalf("%s dispatch = %+v", tc.key, req)
		}
		app.WaitFor("id:history-multi", time.Second)
	}

	selectAll()
	app.Key("alt+backspace")
	app.WaitFor("id:delete-confirm", time.Second)
	app.Press("id:delete-confirm-action")
	req := h.next(t)
	if req.Action != presentation.BatchDelete || !slices.Equal(req.IDs, []string{"0", "2", "3", "4"}) || req.Protected != 1 {
		t.Fatalf("custom delete = %+v", req)
	}
}
