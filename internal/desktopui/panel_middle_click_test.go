package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func middleClick(app *nsgotest.App, id string) {
	app.MouseDown("id:history-row-"+id, core.MouseButtonMiddle)
	app.MouseUp("id:history-row-"+id, core.MouseButtonMiddle)
}

func waitForMiddleClick(t *testing.T, app *nsgotest.App, history *fakeHistory, action settings.MiddleClickAction, id string) {
	t.Helper()
	waitHistory(t, app, history, func(h *fakeHistory) bool {
		switch action {
		case settings.MiddleClickCopy:
			return h.copyCalls == 1 && h.copiedID == id
		case settings.MiddleClickPaste:
			return h.pasteCalls == 1 && h.pastedID == id
		case settings.MiddleClickPastePlain:
			return h.pastePlainCalls == 1 && h.pastedPlainID == id
		}
		return false
	})
	app.Advance(singleClickDelay)
	app.Settle()
	history.mu.Lock()
	defer history.mu.Unlock()
	copyCalls, pasteCalls, plainCalls := 0, 0, 0
	switch action {
	case settings.MiddleClickCopy:
		copyCalls = 1
	case settings.MiddleClickPaste:
		pasteCalls = 1
	case settings.MiddleClickPastePlain:
		plainCalls = 1
	}
	if history.copyCalls != copyCalls || history.pasteCalls != pasteCalls || history.pastePlainCalls != plainCalls || history.copyPlain {
		t.Fatalf("middle action %s: copy=%d (plain=%v), paste=%d, plainPaste=%d; want %d, %d, %d", action,
			history.copyCalls, history.copyPlain, history.pasteCalls, history.pastePlainCalls, copyCalls, pasteCalls, plainCalls)
	}
}

func TestPanelMiddleClickActions(t *testing.T) {
	for _, action := range []settings.MiddleClickAction{"", settings.MiddleClickDisabled, settings.MiddleClickCopy, settings.MiddleClickPaste, settings.MiddleClickPastePlain, "unknown"} {
		t.Run(string(action), func(t *testing.T) {
			history := &fakeHistory{
				items: panelHistoryItems(),
				panelOptions: presentation.HistoryPanelOptions{Behavior: presentation.PanelBehavior{
					SingleClick: true, DoubleClick: true, Paste: true, MiddleClickAction: action,
				}},
			}
			app := startPanel(t, Model{History: history})
			app.WaitFor("id:history-row-two", time.Second)
			middleClick(app, "two")
			switch action {
			case settings.MiddleClickCopy, settings.MiddleClickPaste, settings.MiddleClickPastePlain:
				waitForMiddleClick(t, app, history, action, "two")
				if app.Find("id:history-row-selection-two").Style.Opacity != 1 {
					t.Fatal("middle click did not select the clicked row")
				}
			default:
				assertNoPanelActions(t, app, history)
				if app.Find("id:history-row-selection-one").Style.Opacity != 1 {
					t.Fatal("inactive middle click changed selection")
				}
			}
			if app.Exists("id:history-preview") {
				t.Fatal("middle click opened the preview overlay")
			}
		})
	}
}

func TestPanelMiddleClickCancelsPendingLeftAction(t *testing.T) {
	for _, action := range []settings.MiddleClickAction{settings.MiddleClickCopy, settings.MiddleClickPaste, settings.MiddleClickPastePlain} {
		t.Run(string(action), func(t *testing.T) {
			history := &fakeHistory{
				items: panelHistoryItems(),
				panelOptions: presentation.HistoryPanelOptions{Behavior: presentation.PanelBehavior{
					SingleClick: true, DoubleClick: true, Paste: true, MiddleClickAction: action,
				}},
			}
			app := startPanel(t, Model{History: history})
			app.WaitFor("id:history-row-two", time.Second)
			app.Press("id:history-row-one")
			assertNoPanelActions(t, app, history)
			middleClick(app, "two")
			waitForMiddleClick(t, app, history, action, "two")
		})
	}
}

func TestPanelMiddleClickKeepsSearchQuery(t *testing.T) {
	for _, action := range []settings.MiddleClickAction{settings.MiddleClickCopy, settings.MiddleClickPaste, settings.MiddleClickPastePlain} {
		t.Run(string(action), func(t *testing.T) {
			history := &fakeHistory{items: panelHistoryItems(), panelOptions: presentation.HistoryPanelOptions{
				Behavior: presentation.PanelBehavior{MiddleClickAction: action},
			}}
			app := startPanel(t, Model{History: history})
			app.WaitFor("id:history-row-two", time.Second)
			app.Type("id:history-search", "Second")
			app.WaitForGone("id:history-row-one", time.Second)
			middleClick(app, "two")
			waitForMiddleClick(t, app, history, action, "two")
			if got := searchText(app); got != "Second" {
				t.Fatalf("middle click changed search query to %q", got)
			}
		})
	}
}

func TestPanelMiddleClickBlockedInReadOnlyOrMultiSelection(t *testing.T) {
	for _, action := range []settings.MiddleClickAction{settings.MiddleClickCopy, settings.MiddleClickPaste, settings.MiddleClickPastePlain} {
		for _, readOnly := range []bool{false, true} {
			name := string(action) + "/multi"
			if readOnly {
				name = string(action) + "/readonly"
			}
			t.Run(name, func(t *testing.T) {
				history := selectionHistoryFixture(3)
				history.panelOptions.Behavior.MiddleClickAction = action
				app := startPanel(t, Model{History: history, ReadOnly: readOnly})
				app.WaitFor("text:Card 1", time.Second)
				if !readOnly {
					app.Press("id:history-multi")
					app.Press("id:history-row-0")
					app.WaitFor("id:history-exit-multi", time.Second)
				}
				app.MouseDown("text:Card 1", core.MouseButtonMiddle)
				app.MouseUp("text:Card 1", core.MouseButtonMiddle)
				assertNoPanelActions(t, app, history.fakeHistory)
				if app.Find("id:history-row-selection-0").Style.Opacity != 1 || app.Find("id:history-row-selection-1").Style.Opacity != 0 {
					t.Fatal("blocked middle click changed selection")
				}
				requireNoEvent(t, app, history.requests, "middle click created a batch request")
			})
		}
	}
}
