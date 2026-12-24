//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestPanelSingleClickTimingByBehavior(t *testing.T) {
	cases := []struct {
		name      string
		behavior  presentation.PanelBehavior
		immediate bool
		waits     bool
	}{
		{name: "single paste", behavior: presentation.PanelBehavior{SingleClick: true, Paste: true}, immediate: true},
		{name: "single copy", behavior: presentation.PanelBehavior{SingleClick: true}, immediate: true},
		{name: "single waits with double click", behavior: presentation.PanelBehavior{SingleClick: true, DoubleClick: true, Paste: true}, waits: true},
		{name: "double paste", behavior: presentation.PanelBehavior{DoubleClick: true, Paste: true}},
		{name: "double copy", behavior: presentation.PanelBehavior{DoubleClick: true}},
		{name: "disabled", behavior: presentation.PanelBehavior{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				panel := NewPanel(nil).(*Panel)
				defer panel.Close()
				panel.setRows([]presentation.HistoryRow{{ID: "one"}})
				var events []string
				panel.cx = previewTestEmitter(func(name string, data any) {
					if name == "activateSingleClick" {
						events = append(events, data.(string))
					}
				})
				panel.behavior = tc.behavior
				panel.handleSingleClick(panel.table, 0)
				if tc.immediate {
					if len(events) != 1 || events[0] != "one" {
						t.Fatalf("single-click events = %v, want [one] immediately", events)
					}
					if panel.pendingClick != "" {
						t.Errorf("immediate single click left pending click %q", panel.pendingClick)
					}
					return
				}
				if len(events) != 0 {
					t.Fatalf("single-click fired before the double-click window: %v", events)
				}
				if !tc.waits {
					if panel.pendingClick != "" {
						t.Errorf("unexpected pending click %q", panel.pendingClick)
					}
					return
				}
				if panel.pendingClick != "one" {
					t.Fatalf("pendingClick = %q, want one", panel.pendingClick)
				}
				historyTableActivatePendingClick(panel.table, sel("activatePendingClick:"), 0)
				if len(events) != 1 || events[0] != "one" {
					t.Errorf("delayed single-click events = %v, want [one]", events)
				}
				if panel.pendingClick != "" {
					t.Errorf("fired pending click was not cleared: %q", panel.pendingClick)
				}
			})
		})
	}
}
