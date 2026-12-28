//go:build linux

package desktopapp

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

func TestLinuxPanelDockUsesLayerShellOnWayland(t *testing.T) {
	dock, ok := linuxPanelDock(false, true)
	if !ok {
		t.Fatal("Wayland with layer-shell must dock the panel")
	}
	if dock.Edge != core.PlaceTop || dock.Margin != core.Points(presentation.PanelScreenMargin) {
		t.Fatalf("dock = %+v, want top edge with screen margin", dock)
	}
}

func TestPanelFramesLeaveLinuxPanelFrameUnchanged(t *testing.T) {
	frame := core.WindowFrame{X: 100, Y: 200, Width: 3191, Height: 4253, Move: true}

	mainFrame, capsuleFrame := panelFrames(frame, false)
	if mainFrame != frame {
		t.Fatalf("main frame = %+v, want unchanged %+v", mainFrame, frame)
	}
	if capsuleFrame != (core.WindowFrame{}) {
		t.Fatalf("capsule frame = %+v, want zero", capsuleFrame)
	}
}

func TestLinuxPanelPlacementUsesFixedStackedSize(t *testing.T) {
	size := panelPlacementSize()
	if size.Width != panelWidth || size.Height != float64(linuxPanelHeight) {
		t.Fatalf("panelPlacementSize() = %+v, want 420x612", size)
	}

	frame := panelFixedFrame(core.WindowFrame{X: 120, Y: 90, Width: 3191, Height: 4253, Move: true})
	want := core.WindowFrame{
		X:      120,
		Y:      90,
		Width:  core.Points(panelWidth),
		Height: core.Points(linuxPanelHeight),
		Move:   true,
	}
	if frame != want {
		t.Fatalf("panelFixedFrame() = %+v, want %+v", frame, want)
	}
}

func TestLinuxPanelRememberAnchorsSavedFrameByFixedHeight(t *testing.T) {
	displays := []core.DisplayInfo{testDisplay(0, 0, 1920, 1080)}
	size := panelPlacementSize()
	saved := &storage.WindowFrame{X: 300, Y: 200, Width: 420, Height: 4253}

	frame := panelFrame("remember", size, panelFallbackHeight(), core.Point{X: 1200, Y: 700}, displays, saved)
	if frame != (core.WindowFrame{X: 300, Y: 200, Move: true}) {
		t.Fatalf("remember frame = %+v, want saved top-left (300, 200)", frame)
	}
}

func TestLinuxPanelHeightFitsStackedCapsuleAndCard(t *testing.T) {
	if panelWidth != 420 || linuxPanelHeight != 612 {
		t.Fatalf("Linux panel size = %dx%d, want 420x612 (42 capsule + 10 gap + 560 card)", panelWidth, linuxPanelHeight)
	}
}

func TestLinuxPanelDockSkipsX11AndCompositorsWithoutLayerShell(t *testing.T) {
	if _, ok := linuxPanelDock(true, true); ok {
		t.Fatal("native X11 keeps shared placement instead of docking")
	}
	if _, ok := linuxPanelDock(false, false); ok {
		t.Fatal("Wayland without layer-shell must leave the panel undocked")
	}
}
