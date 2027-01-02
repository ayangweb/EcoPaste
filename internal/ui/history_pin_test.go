package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

func TestHistoryDefaultPinFollowsWindowOpening(t *testing.T) {
	posts := make(chan func(), 32)
	cx := core.NewRoot(core.RootOptions{
		Post:    func(fn func()) { posts <- fn },
		Windows: &core.WindowOptions{Width: 420, Height: 560},
	})
	t.Cleanup(cx.Dispose)
	model := &loadingModel{calls: make(chan historyListCall, 32)}
	var panel *historyPanel
	var window *desktop.Window
	tree := core.NewTree(cx, core.ApproxTextEngine{})
	tree.Mount(core.AppRoot(func(app *core.Scope) {
		window = desktop.OpenPanel(app, desktop.PanelOptions{}, func(scope *core.Scope) core.Node {
			panel = newHistoryPanel(scope, model, func() { window.Hide() })
			panel.start()
			return panel.node()
		})
	}))
	var pinCommands []bool
	commit := func() {
		tree.Commit()
		for _, surface := range tree.Surfaces() {
			if batch := surface.Commit(); batch != nil {
				for _, item := range batch.Items {
					if item.Value == "setWindowPinned" {
						pinCommands = append(pinCommands, item.Data().(bool))
					}
				}
			}
		}
	}
	assertPinned := func(want bool) {
		t.Helper()
		if panel.pinned != want {
			t.Fatalf("window pinned = %v, want %v", panel.pinned, want)
		}
	}
	commit()
	window.Show()
	commit()
	assertPinned(false)
	model.defaultPinned = true
	window.Focus()
	commit()
	assertPinned(false)
	window.Hide()
	commit()
	window.Show()
	commit()
	assertPinned(true)
	panel.handleWindowEvent("blurHide", nil)
	commit()
	if !window.Visible() {
		t.Fatal("default pinned window hid on blur")
	}
	panel.handleWindowEvent("pinChanged", false)
	window.Focus()
	commit()
	assertPinned(false)
	panel.handleWindowEvent("blurHide", nil)
	commit()
	if window.Visible() {
		t.Fatal("manually unpinned window did not hide on blur")
	}
	window.Show()
	commit()
	assertPinned(true)
	panel.handleWindowEvent("hide", nil)
	commit()
	if window.Visible() {
		t.Fatal("default pinned window ignored explicit hide")
	}
	model.defaultPinned = false
	window.Show()
	commit()
	assertPinned(true)
	panel.handleWindowEvent("pinChanged", false)
	window.Hide()
	commit()
	window.Show()
	commit()
	assertPinned(false)
	if len(pinCommands) != 2 || !pinCommands[0] || !pinCommands[1] {
		t.Fatalf("native pin commands = %v, want true only on the two default-pinned opens", pinCommands)
	}
}
