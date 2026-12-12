//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

// TestPanelPlacementStaysForEveryShow checks that a placement keeps
// applying after it is read, so a shortcut, a tray click and a repeated
// open all place the window the same way.
func TestPanelPlacementStaysForEveryShow(t *testing.T) {
	panelPlacement.Lock()
	previous, wasSet := panelPlacement.value, panelPlacement.set
	panelPlacement.Unlock()
	t.Cleanup(func() {
		panelPlacement.Lock()
		panelPlacement.value, panelPlacement.set = previous, wasSet
		panelPlacement.Unlock()
	})
	SetPanelPlacement(presentation.PanelPlacement{Mode: "center"})
	for show := 1; show <= 3; show++ {
		placement, ok := currentPlacement()
		if !ok {
			t.Fatalf("show %d: placement missing", show)
		}
		if placement.Mode != "center" {
			t.Fatalf("show %d: mode = %q", show, placement.Mode)
		}
	}
}
