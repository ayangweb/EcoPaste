package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

func TestHistoryDefaultPinCommandReachesNativeOnColdOpen(t *testing.T) {
	posts := make(chan func(), 32)
	cx := core.NewRoot(core.RootOptions{
		Post:    func(fn func()) { posts <- fn },
		Windows: &core.WindowOptions{Width: 420, Height: 560},
	})
	t.Cleanup(cx.Dispose)
	model := &loadingModel{behaviorModel: behaviorModel{defaultPinned: true}, calls: make(chan historyListCall, 32)}
	var panel *historyPanel
	tree := core.NewTree(cx, core.ApproxTextEngine{})
	tree.Mount(core.AppRoot(func(app *core.Scope) {
		window := desktop.OpenPanel(app, desktop.PanelOptions{}, func(scope *core.Scope) core.Node {
			panel = newHistoryPanel(scope, model, func() {})
			panel.start()
			return panel.node()
		})
		window.Show()
	}))
	tree.Commit()
	commands := 0
	for _, surface := range tree.Surfaces() {
		batch := surface.Commit()
		if batch == nil {
			continue
		}
		for _, item := range batch.Items {
			if item.Value == "setWindowPinned" && item.Payload == true {
				commands++
			}
		}
	}
	if !panel.pinned || commands != 1 {
		t.Fatalf("cold open runtime pin=%v native pin commands=%d, want true/1", panel.pinned, commands)
	}
}
