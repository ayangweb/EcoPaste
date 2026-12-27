//go:build linux

package desktopapp

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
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
