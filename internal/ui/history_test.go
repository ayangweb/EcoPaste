package ui

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

type behaviorModel struct {
	HistoryModel
	behavior      presentation.PanelBehavior
	defaultPinned bool
}

func (m *behaviorModel) PanelOptions() presentation.HistoryPanelOptions {
	return presentation.HistoryPanelOptions{
		Behavior: m.behavior,
		Display:  presentation.PanelDisplay{},
	}
}
func (m *behaviorModel) OpenBehavior() presentation.HistoryOpenBehavior {
	return presentation.HistoryOpenBehavior{DefaultPinned: m.defaultPinned, Filter: "preserve", GroupID: "preserve"}
}

func TestPanelBehaviorFollowsSettingsOnEveryPropsPass(t *testing.T) {
	cx := core.NewRoot(core.RootOptions{Post: func(fn func()) { fn() }})
	t.Cleanup(cx.Dispose)
	model := &behaviorModel{
		behavior: presentation.PanelBehavior{SingleClick: true, Paste: false},
	}
	panel := newHistoryPanel(cx, model, nil)
	node := panel.node().(core.Native)
	behavior, _ := node.PropsFunc()["behavior"].(presentation.PanelBehavior)
	if !behavior.SingleClick || behavior.DoubleClick || behavior.Paste {
		t.Fatalf("initial behavior = %+v", behavior)
	}

	model.behavior = presentation.PanelBehavior{DoubleClick: true, Paste: true}
	behavior, _ = node.PropsFunc()["behavior"].(presentation.PanelBehavior)
	if behavior.SingleClick || !behavior.DoubleClick || !behavior.Paste {
		t.Fatalf("updated behavior = %+v", behavior)
	}
}
