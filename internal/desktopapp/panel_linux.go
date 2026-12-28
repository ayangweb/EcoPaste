//go:build linux

package desktopapp

import (
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// The Linux panel is a single window that stacks the capsule rail and the
// main card, so its height must include both views and the gap between them.
const linuxPanelHeight = desktopui.PanelMainHeight + desktopui.PanelCapsuleHeight + desktopui.PanelCapsuleGap

func panelFallbackHeight() float64 { return float64(linuxPanelHeight) }

// panelFrames keeps the single Linux panel frame from placement unchanged:
// the window is opened at its stacked size and never uses a separate capsule.
func panelFrames(frame core.WindowFrame, _ bool) (core.WindowFrame, core.WindowFrame) {
	return frame, core.WindowFrame{}
}

// linuxPanelDock decides how the clipboard panel is anchored. Wayland
// compositors place ordinary toplevels themselves, so a panel that can use
// layer-shell docks to the top edge of the primary display. Native X11 keeps
// the shared placement rules, and a Wayland compositor without layer-shell
// (GNOME Mutter) leaves the panel undocked for the compositor to center.
func linuxPanelDock(nativeX11, dockPanels bool) (desktop.PanelDock, bool) {
	if nativeX11 || !dockPanels {
		return desktop.PanelDock{}, false
	}
	return desktop.PanelDock{Edge: core.PlaceTop, Margin: presentation.PanelScreenMargin}, true
}

func fillClipboardPanel(app *core.Scope, model desktopui.Model, handles *panelHandles) {
	view := desktopui.ClipboardPanel(model)
	options := desktop.PanelOptions{
		Width:       panelWidth,
		Height:      linuxPanelHeight,
		Transparent: true,
		NoAnimation: true,
	}
	if dock, ok := linuxPanelDock(linuxNativeX11(app), desktop.Capabilities(app).DockPanels); ok {
		options.Dock = dock
	}
	handles.main = desktop.OpenPanel(app, options, func(cx *core.Scope) core.Node {
		handles.mainScope = cx
		return view(cx)
	})
	if handles.main != nil {
		handles.main.OnPlacementError(app, func(err error) {
			slog.Error("place clipboard panel", "module", "desktopapp.panel", "error", err)
		})
	}
}

func preparePanelShow(handles *panelHandles) {
	if handles == nil {
		return
	}
	if handles.mainScope != nil && desktop.Capabilities(handles.mainScope).Level {
		desktop.SetWindowLevel(handles.mainScope, desktop.WindowLevelFloating)
	}
}
