package desktopapp

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type panelOpenHistory struct {
	desktopui.HistoryModel
	behavior presentation.HistoryOpenBehavior
}

func (h *panelOpenHistory) OpenBehavior() presentation.HistoryOpenBehavior { return h.behavior }

func TestPanelOpenDefaultsRespectSessionPin(t *testing.T) {
	history := &panelOpenHistory{}
	var model desktopui.Model
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		model = desktopui.Model{History: history, Pinned: core.NewSignal(cx, false)}
		return core.View{}
	})
	check := func(wasVisible, want bool) {
		t.Helper()
		var got bool
		app.Post(func() {
			applyPanelOpenDefaults(model, wasVisible)
			got = model.Pinned.Get()
		})
		app.Settle()
		if got != want {
			t.Fatalf("visible=%v defaultPinned=%v: pin=%v, want %v", wasVisible, history.behavior.DefaultPinned, got, want)
		}
	}
	check(false, false)
	app.Post(func() { model.Pinned.Set(true) })
	app.Settle()
	check(false, true) // Default-off preserves manual pin across hides.
	app.Post(func() { model.Pinned.Set(false) })
	app.Settle()
	history.behavior.DefaultPinned = true
	check(true, false) // Changing the preference does not repin a visible panel.
	check(false, true)
	app.Post(func() { model.Pinned.Set(false) })
	app.Settle()
	check(true, false) // Manual unpin survives a focus or paste restoration.
	check(false, true) // The next open applies the preference again.
	history.behavior.DefaultPinned = false
	check(true, true)
	check(false, true)
}
